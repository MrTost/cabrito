// Package logstream keeps the most recent server log lines in memory and fans
// new ones out to live subscribers, so the admin UI can tail the log.
package logstream

import (
	"strings"
	"sync"
)

const historySize = 500

// Subscribers that fall this far behind drop lines rather than block logging.
const subscriberBuffer = 256

type Stream struct {
	mu          sync.Mutex
	history     []string
	next        int
	full        bool
	subscribers map[chan string]struct{}
	partial     strings.Builder
}

var Default = New()

func New() *Stream {
	return &Stream{
		history:     make([]string, historySize),
		subscribers: make(map[chan string]struct{}),
	}
}

// Write implements io.Writer so the stream can be attached to the log package.
func (s *Stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.partial.Write(p)
	text := s.partial.String()

	lastNewline := strings.LastIndexByte(text, '\n')
	if lastNewline < 0 {
		return len(p), nil
	}

	s.partial.Reset()
	s.partial.WriteString(text[lastNewline+1:])

	for _, line := range strings.Split(text[:lastNewline], "\n") {
		s.publish(line)
	}

	return len(p), nil
}

func (s *Stream) publish(line string) {
	s.history[s.next] = line
	s.next = (s.next + 1) % historySize
	if s.next == 0 {
		s.full = true
	}

	for ch := range s.subscribers {
		select {
		case ch <- line:
		default:
		}
	}
}

// Subscribe returns the buffered history plus a channel of new lines. Call the
// returned cancel function when done.
func (s *Stream) Subscribe() ([]string, <-chan string, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	history := s.snapshot()

	ch := make(chan string, subscriberBuffer)
	s.subscribers[ch] = struct{}{}

	cancel := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subscribers, ch)
	}

	return history, ch, cancel
}

// History returns a copy of the buffered lines without subscribing to new ones.
func (s *Stream) History() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.snapshot()
}

func (s *Stream) snapshot() []string {
	var history []string
	if s.full {
		history = append(history, s.history[s.next:]...)
	}
	history = append(history, s.history[:s.next]...)
	return history
}
