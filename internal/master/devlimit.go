package master

// The limit on agent devices per master, and spreading jobs that go to many
// devices at once.

import (
	"fmt"
	"sync"
	"time"
)

const maxAgentDevices = 2000

// The agent recognises this text (with HTTP 409) and stops trying.
var deviceLimitMsg = fmt.Sprintf("device limit reached: this master already has %d agent devices", maxAgentDevices)

const limitLogWindow = 15 * time.Minute

type limitLog struct {
	mu    sync.Mutex
	start time.Time
	n     int
}

// The first refusal in a window is logged in full; later ones are counted
// and logged as one line when the window is over.
func (l *limitLog) refused(now time.Time) (first bool, flushed int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.start.IsZero() && now.Sub(l.start) < limitLogWindow {
		l.n++
		return false, 0
	}
	flushed, l.start, l.n = l.n, now, 0
	return true, flushed
}

func (l *limitLog) flush(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.start.IsZero() || now.Sub(l.start) < limitLogWindow {
		return 0
	}
	n := l.n
	l.start, l.n = time.Time{}, 0
	return n
}

func (s *Server) limitRefusedLine(n int) {
	if n > 0 {
		s.audit.write("agent", "", "enroll.limit", "", fmt.Sprintf("%s refused in %d minutes: the limit of %d agent devices is reached",
			plural(n, "more registration"), int(limitLogWindow/time.Minute), maxAgentDevices))
	}
}

// Caller holds s.st.mu.
func (s *Server) deviceCounts(now int64) (registered, connected int) {
	for _, a := range s.st.st.Agents {
		registered++
		if a.Status != StatusPending && s.online(a, now) {
			connected++
		}
	}
	return
}

// 2 devices over 1 s, growing evenly to 2000 devices over 30 s.
func spreadFor(n int) time.Duration {
	if n < 2 {
		return 0
	}
	if n >= maxAgentDevices {
		return 30 * time.Second
	}
	return time.Second + time.Duration(int64(29*time.Second)*int64(n-2)/int64(maxAgentDevices-2))
}

type spreadJob struct {
	a *Agent
	j *Job
}

// Enqueues jobs for many devices, handed out spread over spreadFor(n) so the
// results do not all come back at the same moment. Caller holds s.st.mu.
func (s *Server) enqueueSpread(list []spreadJob) []*Job {
	n := len(list)
	total := spreadFor(n)
	start := time.Now()
	out := make([]*Job, 0, n)
	for i, x := range list {
		var at time.Duration
		if n > 1 {
			at = total * time.Duration(i) / time.Duration(n-1)
		}
		out = append(out, s.enqueueAt(x.a, x.j, start.Add(at)))
	}
	return out
}

// Caller holds s.st.mu.
func (s *Server) enqueueAt(a *Agent, j *Job, at time.Time) *Job {
	d := time.Until(at)
	if d <= 0 {
		return s.enqueue(a, j)
	}
	j.NotBefore = at.UnixMilli()
	s.enqueue(a, j)
	id := a.ID
	time.AfterFunc(d, func() {
		s.st.mu.Lock()
		s.wake(id)
		s.st.mu.Unlock()
	})
	return j
}

// Jobs requested one device at a time but in quick succession (the UI
// updating the agents of a group, the scheduler) are spread the same way.
type burst struct {
	mu          sync.Mutex
	start, last time.Time
	n           int
}

func (b *burst) at(now time.Time) time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.n == 0 || now.Sub(b.last) > 2*time.Second {
		b.start, b.n = now, 0
	}
	b.last = now
	b.n++
	if b.n == 1 {
		return now
	}
	return b.start.Add(spreadFor(b.n))
}
