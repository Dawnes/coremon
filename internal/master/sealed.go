package master

// The sealed agent API: requests and replies are encrypted and signed.

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"coremon/internal/proto"
	"coremon/internal/seal"
)

const maxSealedBody = 12 << 20

type sealedMsg struct {
	Op   string          `json:"op"`
	Body json.RawMessage `json:"body"`
}

type nonceCache struct {
	mu   sync.Mutex
	seen map[string]int64
}

func (c *nonceCache) fresh(nonce string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().Unix()
	if c.seen == nil {
		c.seen = map[string]int64{}
	}
	if len(c.seen) > 100000 || now%60 == 0 {
		for k, exp := range c.seen {
			if exp < now {
				delete(c.seen, k)
			}
		}
	}
	if _, dup := c.seen[nonce]; dup {
		return false
	}
	c.seen[nonce] = now + int64(2*seal.MaxSkew/time.Second)
	return true
}

func (s *Server) handleSealed(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxSealedBody {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	// Limited before reading: the sender is not known yet.
	release := s.intake.admit(w, r)
	if release == nil {
		return
	}
	defer release()
	var env seal.Request
	if !readJSON(w, r, &env, maxSealedBody) {
		return
	}
	var msg sealedMsg
	opened, err := seal.OpenRequest(&env, s.payloadKeys(), func(agentID string, plain []byte) (ed25519.PublicKey, error) {
		if err := json.Unmarshal(plain, &msg); err != nil {
			return nil, errors.New("bad request")
		}
		if agentID == "" {
			if msg.Op != "enroll" {
				return nil, errors.New("bad request")
			}
			var e struct {
				AgentKey string `json:"agent_key"`
			}
			json.Unmarshal(msg.Body, &e)
			return seal.ParseAgentKey(e.AgentKey)
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		a := s.st.st.Agents[agentID]
		if a == nil || a.AgentKey == "" {
			// Same answer as a bad signature, so agent IDs cannot be probed.
			return nil, seal.ErrBadSig
		}
		return seal.ParseAgentKey(a.AgentKey)
	})
	if err != nil {
		switch {
		case errors.Is(err, seal.ErrUnknownKey):
			http.Error(w, "unknown master key", http.StatusMisdirectedRequest)
		case errors.Is(err, seal.ErrStale):
			http.Error(w, "request timestamp out of range (check the clock)", http.StatusBadRequest)
		default:
			var ae *apiError
			if errors.As(err, &ae) {
				http.Error(w, ae.msg, ae.code)
			} else {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			}
		}
		return
	}

	key := env.Agent
	if key == "" {
		key = "enroll:" + clientIP(r)
	}
	if !s.agentRate.allow(key, time.Now()) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	if !s.nonces.fresh(env.Nonce) {
		http.Error(w, "replayed request", http.StatusUnauthorized)
		return
	}
	ip := clientIP(r)
	old := onOldPort(r) // TRANSITION-8444
	if env.Agent != "" {
		s.st.mu.Lock()
		if a := s.st.st.Agents[env.Agent]; a != nil {
			a.OldPort = old
		}
		s.st.mu.Unlock()
	}
	var reply any = struct{}{}
	switch msg.Op {
	case "hello": // TRANSITION-8444: an agent trying the new port
		if env.Agent == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	case "enroll":
		var req proto.EnrollRequest
		var extra struct {
			AgentKey string `json:"agent_key"`
		}
		json.Unmarshal(msg.Body, &req)
		json.Unmarshal(msg.Body, &extra)
		resp, err := s.enrollCore(req, ip, extra.AgentKey)
		if err != nil {
			writeAPIError(w, err)
			return
		}
		reply = resp
	case "poll":
		var req proto.PollRequest
		if len(msg.Body) > maxPollBody || json.Unmarshal(msg.Body, &req) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		release()
		resp, err := s.pollCore(context.WithValue(r.Context(), connKeyCtx{}, env.Key), env.Agent, req)
		if err != nil {
			if r.Context().Err() == nil {
				writeAPIError(w, err)
			}
			return
		}
		if old {
			resp.AgentPort = s.outsidePortNum() // TRANSITION-8444
		}
		reply = resp
	case "output":
		var req proto.OutputBatch
		if json.Unmarshal(msg.Body, &req) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.outputCore(env.Agent, req)
	case "result":
		var res proto.Result
		if json.Unmarshal(msg.Body, &res) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.resultCore(env.Agent, res, ip)
	case "probe":
		var rep proto.ProbeReport
		if len(msg.Body) > maxPollBody || json.Unmarshal(msg.Body, &rep) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.probeReport(env.Agent, &rep)
	default:
		http.Error(w, "unknown operation", http.StatusBadRequest)
		return
	}
	plain, _ := json.Marshal(reply)
	rep, err := opened.SealReply(plain)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, rep)
}

func (s *Server) handlePublicCore(w http.ResponseWriter, r *http.Request) {
	goos, arch, ok := strings.Cut(r.PathValue("plat"), "-")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.serveArtifact(w, r, s.repo.find("core", r.PathValue("version"), goos, arch))
}

var _ = io.EOF
