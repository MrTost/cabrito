package formiga

import (
	formigadb "cabrito/formiga/db"
	pb "cabrito/formiga/rpc"
	"cabrito/logstream"
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// maxExecutionHistory is how many past executions (and their logs) are kept
// per task; older ones are pruned once a task finishes, and once at startup
// to catch up on any backlog.
const maxExecutionHistory = 10

type runningExecution struct {
	taskId string
	cancel context.CancelFunc
	stream *logstream.Stream
	// done is closed once the execution finishes, so log stream subscribers
	// know to drain and disconnect instead of waiting forever.
	done chan struct{}
}

// Manager owns the task registry and every in-flight execution. It's the
// single source of truth the gRPC server and the cron scheduler both call
// into.
type Manager struct {
	db        *formigadb.Persist
	tasks     map[string]*Task
	taskOrder []string

	mu            sync.Mutex
	runningByTask map[string]string            // taskId -> executionId
	executions    map[string]*runningExecution // executionId -> state

	onScheduleChanged func()
}

func NewManager(db *formigadb.Persist, deps TaskDeps) *Manager {
	taskList := buildRegistry(deps)

	tasks := make(map[string]*Task, len(taskList))
	order := make([]string, 0, len(taskList))
	for i := range taskList {
		tasks[taskList[i].Id] = &taskList[i]
		order = append(order, taskList[i].Id)
	}

	if err := db.FailOrphanedExecutions(); err != nil {
		log.Printf("formiga: failed to clean up orphaned executions: %v", err)
	}

	for _, id := range order {
		if err := db.PruneExecutions(id, maxExecutionHistory); err != nil {
			log.Printf("formiga: failed to prune old executions for %q: %v", id, err)
		}
	}

	return &Manager{
		db:            db,
		tasks:         tasks,
		taskOrder:     order,
		runningByTask: make(map[string]string),
		executions:    make(map[string]*runningExecution),
	}
}

// Tasks returns the task registry in a stable order, for the scheduler to
// iterate.
func (m *Manager) Tasks() []*Task {
	tasks := make([]*Task, 0, len(m.taskOrder))
	for _, id := range m.taskOrder {
		tasks = append(tasks, m.tasks[id])
	}
	return tasks
}

func (m *Manager) ListTasks() (*pb.ListTasksResponse, error) {
	response := &pb.ListTasksResponse{}

	for _, task := range m.Tasks() {
		pbTask, err := m.describeTask(task)
		if err != nil {
			return nil, err
		}
		response.Tasks = append(response.Tasks, pbTask)
	}

	return response, nil
}

func (m *Manager) describeTask(task *Task) (*pb.Task, error) {
	cronExpr, enabled, err := m.resolveSchedule(task)
	if err != nil {
		return nil, err
	}

	pbTask := &pb.Task{
		TaskId:      task.Id,
		Name:        task.Name,
		Description: task.Description,
		CronExpr:    cronExpr,
		Enabled:     enabled,
	}

	last, err := m.db.GetLastExecution(task.Id)
	if err != nil {
		return nil, err
	}
	if last != nil {
		pbTask.LastExecution = toPbExecution(last)
	}

	return pbTask, nil
}

// resolveSchedule returns the effective cron expression and enabled flag for
// a task: the saved override if one exists, otherwise the task's default.
func (m *Manager) resolveSchedule(task *Task) (cronExpr string, enabled bool, err error) {
	schedule, err := m.db.GetSchedule(task.Id)
	if err != nil {
		return "", false, err
	}

	cronExpr = task.DefaultCronExpr
	enabled = true
	if schedule != nil {
		if schedule.CronExpr != "" {
			cronExpr = schedule.CronExpr
		}
		enabled = schedule.Enabled
	}

	return cronExpr, enabled, nil
}

func (m *Manager) UpdateSchedule(taskId string, cronExpr string, enabled bool) (*pb.Task, error) {
	task, ok := m.tasks[taskId]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "unknown task %q", taskId)
	}

	if _, err := cron.ParseStandard(cronExpr); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid cron expression: %v", err)
	}

	if err := m.db.UpsertSchedule(taskId, cronExpr, enabled); err != nil {
		return nil, err
	}

	if m.onScheduleChanged != nil {
		m.onScheduleChanged()
	}

	return m.describeTask(task)
}

func (m *Manager) TriggerTask(taskId string, trigger pb.TriggerSource) (*pb.Execution, error) {
	task, ok := m.tasks[taskId]
	if !ok {
		return nil, status.Errorf(codes.NotFound, "unknown task %q", taskId)
	}

	m.mu.Lock()
	if _, running := m.runningByTask[taskId]; running {
		m.mu.Unlock()
		return nil, status.Errorf(codes.FailedPrecondition, "task %q is already running", taskId)
	}

	executionId := uuid.NewString()
	ctx, cancel := context.WithCancel(context.Background())
	stream := logstream.New()

	m.runningByTask[taskId] = executionId
	m.executions[executionId] = &runningExecution{taskId: taskId, cancel: cancel, stream: stream, done: make(chan struct{})}
	m.mu.Unlock()

	triggerName := triggerToDb(trigger)

	if err := m.db.CreateExecution(executionId, taskId, triggerName); err != nil {
		m.mu.Lock()
		delete(m.runningByTask, taskId)
		delete(m.executions, executionId)
		m.mu.Unlock()
		cancel()
		return nil, err
	}

	startedAt := time.Now()
	log.Printf("formiga: starting task %q (execution %s, trigger %s)", taskId, executionId, triggerName)

	go m.run(ctx, cancel, task, executionId, stream)

	return &pb.Execution{
		ExecutionId: executionId,
		TaskId:      taskId,
		Status:      pb.ExecutionStatus_EXECUTION_STATUS_RUNNING,
		Trigger:     trigger,
		StartedAt:   timestamppb.New(startedAt),
	}, nil
}

func (m *Manager) run(ctx context.Context, cancel context.CancelFunc, task *Task, executionId string, stream *logstream.Stream) {
	defer cancel()

	taskLogger := log.New(stream, "", log.LstdFlags)

	err := m.execute(ctx, task, taskLogger)

	dbStatus := "succeeded"
	errMessage := ""
	switch {
	case ctx.Err() != nil:
		dbStatus = "stopped"
	case err != nil:
		dbStatus = "failed"
		errMessage = err.Error()
	}

	if dbErr := m.db.FinishExecution(executionId, dbStatus, errMessage); dbErr != nil {
		log.Printf("formiga: failed to persist execution result for %s: %v", executionId, dbErr)
	}

	for _, line := range stream.History() {
		if appendErr := m.db.AppendLog(executionId, line); appendErr != nil {
			log.Printf("formiga: failed to persist log line for %s: %v", executionId, appendErr)
		}
	}

	if pruneErr := m.db.PruneExecutions(task.Id, maxExecutionHistory); pruneErr != nil {
		log.Printf("formiga: failed to prune old executions for %q: %v", task.Id, pruneErr)
	}

	log.Printf("formiga: task %q finished (execution %s, status %s)", task.Id, executionId, dbStatus)

	m.mu.Lock()
	if exec, ok := m.executions[executionId]; ok {
		close(exec.done)
	}
	delete(m.runningByTask, task.Id)
	delete(m.executions, executionId)
	m.mu.Unlock()
}

func (m *Manager) execute(ctx context.Context, task *Task, taskLogger *log.Logger) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	return task.Run(ctx, taskLogger)
}

func (m *Manager) StopTask(taskId string) (*pb.StopTaskResponse, error) {
	m.mu.Lock()
	executionId, ok := m.runningByTask[taskId]
	var exec *runningExecution
	if ok {
		exec = m.executions[executionId]
	}
	m.mu.Unlock()

	if !ok || exec == nil {
		return &pb.StopTaskResponse{Stopped: false}, nil
	}

	log.Printf("formiga: stop requested for task %q (execution %s)", taskId, executionId)
	exec.cancel()

	return &pb.StopTaskResponse{Stopped: true}, nil
}

func (m *Manager) ListExecutions(taskId string, limit int32) (*pb.ListExecutionsResponse, error) {
	if limit <= 0 {
		limit = 20
	}

	executions, err := m.db.ListExecutions(taskId, int(limit))
	if err != nil {
		return nil, err
	}

	response := &pb.ListExecutionsResponse{}
	for i := range executions {
		response.Executions = append(response.Executions, toPbExecution(&executions[i]))
	}

	return response, nil
}

// StreamExecutionLog returns the log lines for an execution, plus a live
// channel of further lines and a done channel when the execution is still
// running. Both channels are nil once the execution has finished.
func (m *Manager) StreamExecutionLog(executionId string) (history []string, live <-chan string, done <-chan struct{}, cancel func(), err error) {
	m.mu.Lock()
	exec, running := m.executions[executionId]
	m.mu.Unlock()

	if running {
		h, ch, c := exec.stream.Subscribe()
		return h, ch, exec.done, c, nil
	}

	lines, err := m.db.ListExecutionLogs(executionId)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	return lines, nil, nil, func() {}, nil
}

func toPbExecution(e *formigadb.Execution) *pb.Execution {
	pbExec := &pb.Execution{
		ExecutionId: e.ExecutionId,
		TaskId:      e.TaskId,
		Status:      statusToPb(e.Status),
		Trigger:     triggerToPb(e.Trigger),
		StartedAt:   timestamppb.New(e.StartedAt),
		Error:       e.Error,
	}

	if e.FinishedAt != nil {
		pbExec.FinishedAt = timestamppb.New(*e.FinishedAt)
	}

	return pbExec
}

func statusToPb(s string) pb.ExecutionStatus {
	switch strings.ToLower(s) {
	case "running":
		return pb.ExecutionStatus_EXECUTION_STATUS_RUNNING
	case "succeeded":
		return pb.ExecutionStatus_EXECUTION_STATUS_SUCCEEDED
	case "failed":
		return pb.ExecutionStatus_EXECUTION_STATUS_FAILED
	case "stopped":
		return pb.ExecutionStatus_EXECUTION_STATUS_STOPPED
	default:
		return pb.ExecutionStatus_EXECUTION_STATUS_UNSPECIFIED
	}
}

func triggerToPb(t string) pb.TriggerSource {
	switch strings.ToLower(t) {
	case "cron":
		return pb.TriggerSource_TRIGGER_SOURCE_CRON
	case "manual":
		return pb.TriggerSource_TRIGGER_SOURCE_MANUAL
	default:
		return pb.TriggerSource_TRIGGER_SOURCE_UNSPECIFIED
	}
}

func triggerToDb(t pb.TriggerSource) string {
	if t == pb.TriggerSource_TRIGGER_SOURCE_CRON {
		return "cron"
	}
	return "manual"
}
