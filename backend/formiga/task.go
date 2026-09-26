package formiga

import (
	"context"
	"log"
	"time"
)

// Task is a unit of work formiga can schedule or trigger manually. Run
// should check ctx and return promptly when it's cancelled (Stop).
type Task struct {
	Id          string
	Name        string
	Description string
	// DefaultCronExpr is used until a schedule override is saved for this task.
	DefaultCronExpr string
	Run             func(ctx context.Context, log *log.Logger) error
}

// registry lists every task formiga knows about. This is a dummy skeleton:
// real tasks (e.g. moving the aranha scrapers here) come later.
var registry = []Task{
	{
		Id:              "sample-task",
		Name:            "Sample Task",
		Description:     "Placeholder task that demonstrates scheduling, manual triggering, stopping, and per-execution logs.",
		DefaultCronExpr: "0 * * * *",
		Run:             runSampleTask,
	},
}

func runSampleTask(ctx context.Context, log *log.Logger) error {
	for i := 1; i <= 5; i++ {
		select {
		case <-ctx.Done():
			log.Println("Stop requested, exiting early")
			return ctx.Err()
		case <-time.After(time.Second):
			log.Printf("Sample task step %d/5", i)
		}
	}

	log.Println("Sample task finished")
	return nil
}
