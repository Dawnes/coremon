package master

import (
	"fmt"
	"testing"
)

func TestJobsPaging(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.st.st.Jobs = nil
	for i := 0; i < 7; i++ {
		s.st.st.Jobs = append(s.st.st.Jobs, &Job{ID: fmt.Sprint("j", i), AgentID: "a", Actor: "u", Created: int64(100 + i), Status: JobSuccess})
	}
	ids := func(l []*Job) string {
		out := ""
		for _, j := range l {
			out += j.ID + " "
		}
		return out
	}
	p1, more := s.jobsPage("", "", false, "", 0, 3)
	if ids(p1) != "j6 j5 j4 " || !more {
		t.Fatalf("page 1: %s %v", ids(p1), more)
	}
	p2, more := s.jobsPage("", "", false, "j4", 104, 3)
	if ids(p2) != "j3 j2 j1 " || !more {
		t.Fatalf("page 2: %s %v", ids(p2), more)
	}
	s.st.st.Jobs = s.st.st.Jobs[2:]
	p3, more := s.jobsPage("", "", false, "j1", 101, 3)
	if ids(p3) != "" || more {
		t.Fatalf("page 3: %s %v", ids(p3), more)
	}
}
