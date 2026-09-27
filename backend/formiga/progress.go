package formiga

import (
	"log"
	"time"
)

// progressLogInterval is how often a long-running loop reports how far it's
// gotten — frequent enough that watching an execution's live log confirms
// it's still working, without flooding the log on every single item.
const progressLogInterval = 5 * time.Second

// progressTicker throttles progress lines to at most one per
// progressLogInterval, regardless of how often tick is called.
type progressTicker struct {
	last time.Time
}

func newProgressTicker() *progressTicker {
	return &progressTicker{last: time.Now()}
}

// tick logs the line built by fn if enough time has passed since the last
// one; fn is only called when a line will actually be logged.
func (p *progressTicker) tick(logger *log.Logger, fn func() string) {
	if time.Since(p.last) < progressLogInterval {
		return
	}
	p.last = time.Now()
	logger.Println(fn())
}
