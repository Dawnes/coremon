package master

// Activity > Jobs also shows when a switch is asked which device is on a port
// that just came up. These jobs are done by the master itself.

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

const (
	jobLookup  = "switch.lookup"
	maxLookups = 200
)

type lookup struct {
	job   *Job
	ports []string
	found map[string]string
	read  bool // the switch answered at least once
}

// newLookup needs st.mu, like the rest here.
func (s *Server) newLookup(d *LocalDevice, ups []connEntry) *lookup {
	l := &lookup{found: map[string]string{}}
	for _, e := range ups {
		if !slices.Contains(l.ports, e.Port) {
			l.ports = append(l.ports, e.Port)
		}
	}
	params, _ := json.Marshal(map[string]any{"name": d.Name, "ports": l.ports})
	// The feature keeps two switches from being shown as one batch.
	l.job = &Job{ID: "j_" + randHex(8), AgentID: d.ID, Type: jobLookup, Feature: d.ID, Params: params, Actor: "scheduler",
		Status: JobQueued, Created: time.Now().Unix(), Timeout: 600}
	s.st.addJob(l.job)
	return l
}

func (l *lookup) note(named []connEntry) {
	l.read = true
	for _, e := range named {
		switch {
		case e.DevName != "":
			l.found[e.Port] = e.DevName
		case e.MAC != "":
			l.found[e.Port] = e.MAC
		default:
			l.found[e.Port] = "several devices"
		}
	}
}

func (l *lookup) result() string {
	var out []string
	for _, p := range l.ports {
		t := l.found[p]
		if t == "" {
			t = "nothing found"
		}
		if len(l.ports) > 1 {
			t = "port " + p + ": " + t
		}
		out = append(out, t)
	}
	return strings.Join(out, ", ")
}

func (s *Server) lookupState(l *lookup, status string) {
	j, now := l.job, time.Now().Unix()
	j.Status = status
	switch status {
	case JobRunning:
		j.Started = now
	case JobSuccess:
		j.Finished, j.Result = now, l.result()
	case JobFailed:
		j.Finished, j.Error = now, "no answer from the switch"
	case JobCancelled:
		j.Finished = now
	}
	s.st.markJobs()
}
