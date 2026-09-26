package formiga

import (
	pb "cabrito/rpc/formiga"
	"log"
	"sync"

	"github.com/robfig/cron/v3"
)

// Scheduler keeps a robfig/cron instance in sync with each task's saved
// schedule, and fires TriggerTask when a cron entry runs.
type Scheduler struct {
	manager *Manager
	cron    *cron.Cron

	mu      sync.Mutex
	entries map[string]cron.EntryID // taskId -> entry
}

func NewScheduler(manager *Manager) *Scheduler {
	scheduler := &Scheduler{
		manager: manager,
		cron:    cron.New(),
		entries: make(map[string]cron.EntryID),
	}

	manager.onScheduleChanged = scheduler.reload

	return scheduler
}

func (s *Scheduler) Start() {
	s.reload()
	s.cron.Start()
}

// reload re-derives every cron entry from the current schedules. It's cheap
// enough to run wholesale on every schedule change given the tiny task count.
func (s *Scheduler) reload() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, task := range s.manager.Tasks() {
		if entryId, exists := s.entries[task.Id]; exists {
			s.cron.Remove(entryId)
			delete(s.entries, task.Id)
		}

		cronExpr, enabled, err := s.manager.resolveSchedule(task)
		if err != nil {
			log.Printf("formiga: could not resolve schedule for %q: %v", task.Id, err)
			continue
		}
		if !enabled {
			continue
		}

		taskId := task.Id
		entryId, err := s.cron.AddFunc(cronExpr, func() {
			if _, err := s.manager.TriggerTask(taskId, pb.TriggerSource_TRIGGER_SOURCE_CRON); err != nil {
				log.Printf("formiga: scheduled run of %q skipped: %v", taskId, err)
			}
		})
		if err != nil {
			log.Printf("formiga: invalid cron expression %q for task %q: %v", cronExpr, task.Id, err)
			continue
		}

		s.entries[task.Id] = entryId
	}
}
