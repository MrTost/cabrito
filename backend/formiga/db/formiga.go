// Package db persists formiga's task schedules and execution history. It's
// used only by the formiga process, never by cabrito directly.
package db

import (
	"context"
	_ "embed"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Persist struct {
	pool *pgxpool.Pool
}

func Create(pool *pgxpool.Pool) *Persist {
	return &Persist{pool: pool}
}

type Schedule struct {
	CronExpr string
	Enabled  bool
}

type Execution struct {
	ExecutionId string
	TaskId      string
	Status      string
	Trigger     string
	StartedAt   time.Time
	FinishedAt  *time.Time
	Error       string
}

//go:embed sql/getSchedule.sql
var sqlGetSchedule string

// GetSchedule returns nil, nil when the task has never had its schedule
// overridden, so the caller can fall back to the task's default cron.
func (db *Persist) GetSchedule(taskId string) (*Schedule, error) {
	ctx := context.Background()

	var schedule Schedule
	err := db.pool.QueryRow(ctx, sqlGetSchedule, taskId).Scan(&schedule.CronExpr, &schedule.Enabled)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &schedule, nil
}

//go:embed sql/upsertSchedule.sql
var sqlUpsertSchedule string

func (db *Persist) UpsertSchedule(taskId string, cronExpr string, enabled bool) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlUpsertSchedule, taskId, cronExpr, enabled)
	return err
}

//go:embed sql/createExecution.sql
var sqlCreateExecution string

func (db *Persist) CreateExecution(executionId string, taskId string, trigger string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlCreateExecution, executionId, taskId, trigger)
	return err
}

//go:embed sql/finishExecution.sql
var sqlFinishExecution string

func (db *Persist) FinishExecution(executionId string, status string, errMessage string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlFinishExecution, executionId, status, nullIfEmpty(errMessage))
	return err
}

//go:embed sql/appendLog.sql
var sqlAppendLog string

func (db *Persist) AppendLog(executionId string, line string) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlAppendLog, executionId, line)
	return err
}

//go:embed sql/getExecution.sql
var sqlGetExecution string

func (db *Persist) GetExecution(executionId string) (*Execution, error) {
	ctx := context.Background()

	return scanExecution(db.pool.QueryRow(ctx, sqlGetExecution, executionId))
}

//go:embed sql/getLastExecution.sql
var sqlGetLastExecution string

// GetLastExecution returns nil, nil when the task has never run.
func (db *Persist) GetLastExecution(taskId string) (*Execution, error) {
	ctx := context.Background()

	execution, err := scanExecution(db.pool.QueryRow(ctx, sqlGetLastExecution, taskId))
	if err == pgx.ErrNoRows {
		return nil, nil
	}

	return execution, err
}

//go:embed sql/listExecutions.sql
var sqlListExecutions string

func (db *Persist) ListExecutions(taskId string, limit int) ([]Execution, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListExecutions, taskId, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var executions []Execution
	for rows.Next() {
		execution, err := scanExecution(rows)
		if err != nil {
			return nil, err
		}
		executions = append(executions, *execution)
	}

	return executions, rows.Err()
}

//go:embed sql/listExecutionLogs.sql
var sqlListExecutionLogs string

func (db *Persist) ListExecutionLogs(executionId string) ([]string, error) {
	ctx := context.Background()

	rows, err := db.pool.Query(ctx, sqlListExecutionLogs, executionId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}

	return lines, rows.Err()
}

//go:embed sql/failOrphanedExecutions.sql
var sqlFailOrphanedExecutions string

// FailOrphanedExecutions marks executions left "running" by a previous
// process that crashed or was killed, so they don't block re-triggering
// their task forever. Call once at startup.
func (db *Persist) FailOrphanedExecutions() error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlFailOrphanedExecutions)
	return err
}

//go:embed sql/pruneExecutions.sql
var sqlPruneExecutions string

// PruneExecutions deletes all but the most recent `keep` executions for a
// task, oldest first. Their log lines go with them via ON DELETE CASCADE.
func (db *Persist) PruneExecutions(taskId string, keep int) error {
	ctx := context.Background()

	_, err := db.pool.Exec(ctx, sqlPruneExecutions, taskId, keep)
	return err
}

type row interface {
	Scan(dest ...any) error
}

func scanExecution(r row) (*Execution, error) {
	var execution Execution

	err := r.Scan(
		&execution.ExecutionId,
		&execution.TaskId,
		&execution.Status,
		&execution.Trigger,
		&execution.StartedAt,
		&execution.FinishedAt,
		&execution.Error,
	)
	if err != nil {
		return nil, err
	}

	return &execution, nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
