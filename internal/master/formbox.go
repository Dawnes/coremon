package master

import (
	"encoding/json"
	"net/http"
	"time"

	"coremon/internal/formbox"
)

func (s *Server) handleFormKey(w http.ResponseWriter, r *http.Request) {
	pub, ticket := s.forms.Ticket(time.Now())
	writeJSON(w, map[string][]byte{"k": pub, "t": ticket})
}

// readForm reads a form with an account password. Only encrypted forms are accepted.
func (s *Server) readForm(w http.ResponseWriter, r *http.Request, v any) bool {
	var req struct {
		D []byte `json:"d"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	err := json.NewDecoder(r.Body).Decode(&req)
	if err == nil {
		var plain []byte
		if plain, err = s.forms.Open(req.D, time.Now()); err == nil {
			err = json.Unmarshal(plain, v)
		}
	}
	if err != nil {
		http.Error(w, "reload the page and try again", http.StatusBadRequest)
		return false
	}
	return true
}

func newForms() *formbox.Box {
	b, err := formbox.New()
	if err != nil {
		panic(err) // no random numbers: nothing can work
	}
	return b
}
