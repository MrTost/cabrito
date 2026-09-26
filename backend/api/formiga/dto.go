package formiga

import (
	pb "cabrito/formiga/rpc"
	"strings"
	"time"
)

type TaskDto struct {
	TaskId        string        `json:"taskId"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	CronExpr      string        `json:"cronExpr"`
	Enabled       bool          `json:"enabled"`
	LastExecution *ExecutionDto `json:"lastExecution,omitempty"`
}

type ExecutionDto struct {
	ExecutionId string     `json:"executionId"`
	TaskId      string     `json:"taskId"`
	Status      string     `json:"status"`
	Trigger     string     `json:"trigger"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	Error       string     `json:"error,omitempty"`
}

func taskToDto(task *pb.Task) TaskDto {
	dto := TaskDto{
		TaskId:      task.GetTaskId(),
		Name:        task.GetName(),
		Description: task.GetDescription(),
		CronExpr:    task.GetCronExpr(),
		Enabled:     task.GetEnabled(),
	}

	if task.GetLastExecution() != nil {
		execution := executionToDto(task.GetLastExecution())
		dto.LastExecution = &execution
	}

	return dto
}

func executionToDto(execution *pb.Execution) ExecutionDto {
	dto := ExecutionDto{
		ExecutionId: execution.GetExecutionId(),
		TaskId:      execution.GetTaskId(),
		Status:      enumSuffix(execution.GetStatus().String(), "EXECUTION_STATUS_"),
		Trigger:     enumSuffix(execution.GetTrigger().String(), "TRIGGER_SOURCE_"),
		StartedAt:   execution.GetStartedAt().AsTime(),
		Error:       execution.GetError(),
	}

	if execution.GetFinishedAt() != nil {
		finishedAt := execution.GetFinishedAt().AsTime()
		dto.FinishedAt = &finishedAt
	}

	return dto
}

// enumSuffix turns a generated enum's String() (e.g. "EXECUTION_STATUS_RUNNING")
// into the lowercase tail the UI wants ("running").
func enumSuffix(value string, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(value, prefix))
}
