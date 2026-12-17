package master

// Webhook endpoints (up to 5): a fixed JSON body POSTed to an address, for
// Home Assistant, Node-RED, n8n and the like. Optional extra headers and an
// HMAC signature; a self-signed certificate only when switched on.

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	notifyWebhook  = "webhook"
	maxWebhooks    = 5
	maxWebHeaders  = 5
	maxWebhookName = 32
	webhookTimeout = 10 * time.Second
)

var (
	webhookIDRe  = regexp.MustCompile(`^w_[0-9a-f]{8}$`)
	headerNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	prioNames    = []string{"", "min", "low", "default", "high", "urgent"}
)

type WebHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type webHeaderView struct {
	Name string `json:"name"`
	Set  bool   `json:"set"`
}

func targetName(t *NotifyTarget) string {
	if t.Type == notifyWebhook {
		return "webhook " + t.Name
	}
	return serviceName(t.Type)
}

func webhookFrom(old *NotifyTarget, req notifyTargetReq, need bool) (*NotifyTarget, error) {
	t := *old
	t.On, t.NoLink, t.Insecure = req.On, req.NoLink, req.Insecure
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > maxWebhookName || strings.ContainsAny(name, "\r\n\t") {
		return nil, fmt.Errorf("a webhook needs a name of at most %d characters", maxWebhookName)
	}
	t.Name = name
	u := strings.TrimSpace(req.URL)
	if u != "" {
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || len(u) > 500 {
			return nil, fmt.Errorf("webhook %s: the address starts with http:// or https://", name)
		}
	}
	t.URL = u
	if need && u == "" {
		return nil, fmt.Errorf("webhook %s: enter the address", name)
	}
	if len(req.Headers) > maxWebHeaders {
		return nil, fmt.Errorf("webhook %s: at most %d extra headers", name, maxWebHeaders)
	}
	var hs []WebHeader
	for _, h := range req.Headers {
		hn := strings.TrimSpace(h.Name)
		if hn == "" && h.Value == "" {
			continue
		}
		switch strings.ToLower(hn) {
		case "content-type", "content-length", "host", "x-coremon-signature", "transfer-encoding", "connection":
			return nil, fmt.Errorf("webhook %s: Coremon sets the %s header itself", name, hn)
		}
		if !headerNameRe.MatchString(hn) {
			return nil, fmt.Errorf("webhook %s: a header name has letters, digits and dashes", name)
		}
		v := h.Value
		if v == "" {
			for _, oh := range old.Headers {
				if strings.EqualFold(oh.Name, hn) {
					v = oh.Value
				}
			}
			if v == "" {
				return nil, fmt.Errorf("webhook %s: enter a value for the %s header", name, hn)
			}
		}
		if len(v) > 1024 || strings.ContainsAny(v, "\r\n") {
			return nil, fmt.Errorf("webhook %s: the %s header value is one line of at most 1024 characters", name, hn)
		}
		hs = append(hs, WebHeader{hn, v})
	}
	t.Headers = hs
	switch {
	case req.SecretClear:
		t.Secret = ""
	case req.Secret != "":
		if len(req.Secret) < 8 || len(req.Secret) > 128 {
			return nil, fmt.Errorf("webhook %s: the signing secret has 8 to 128 characters", name)
		}
		t.Secret = req.Secret
	}
	return &t, nil
}

type webhookDevice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}

type webhookBody struct {
	Source       string         `json:"source"`
	Kind         string         `json:"kind"`
	Event        string         `json:"event"`
	EventName    string         `json:"event_name"`
	Severity     string         `json:"severity,omitempty"`
	Priority     int            `json:"priority"`
	PriorityName string         `json:"priority_name"`
	Device       *webhookDevice `json:"device,omitempty"`
	Title        string         `json:"title"`
	Body         string         `json:"body"`
	Since        int64          `json:"since,omitempty"`
	At           int64          `json:"at"`
	Rule         string         `json:"rule,omitempty"`
	Link         string         `json:"link,omitempty"`
}

func eventTitle(key string) string {
	switch key {
	case "report":
		return "Daily report"
	case "test":
		return "Test message"
	case "outage":
		return "Delay note"
	}
	if d := notifyEventDefOf(key); d != nil {
		return d.Title
	}
	return key
}

func webhookPayload(m notifyMsg) ([]byte, error) {
	kind := m.Kind
	if kind == "" {
		kind = map[bool]string{true: "test", false: "note"}[m.Event == "test"]
	}
	p := webhookBody{Source: "coremon", Kind: kind, Event: m.Event, EventName: eventTitle(m.Event), Severity: strings.ToLower(sevName(m.Sev)),
		Priority: m.Prio, Title: m.Title, Body: m.Body, Since: m.Since, At: m.At, Rule: m.Rule, Link: m.Click}
	if m.Prio >= 1 && m.Prio < len(prioNames) {
		p.PriorityName = prioNames[m.Prio]
	}
	if m.Dev != "" {
		p.Device = &webhookDevice{ID: m.Dev, Name: m.DevName, Group: m.Group}
	}
	if p.At == 0 {
		p.At = time.Now().Unix()
	}
	return json.Marshal(p)
}

func webhookSign(secret string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

func webhookSend(t *NotifyTarget, m notifyMsg) (bool, error) {
	if t.URL == "" {
		return true, errors.New("no address set")
	}
	body, err := webhookPayload(m)
	if err != nil {
		return true, err
	}
	req, err := http.NewRequest(http.MethodPost, t.URL, bytes.NewReader(body))
	if err != nil {
		return true, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Coremon")
	for _, h := range t.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	if t.Secret != "" {
		req.Header.Set("X-Coremon-Signature", webhookSign(t.Secret, body))
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if t.Insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // only when the user switched it on
	}
	cl := &http.Client{Timeout: webhookTimeout, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer tr.CloseIdleConnections()
	resp, err := cl.Do(req)
	if err != nil {
		return false, cleanNetErr(err)
	}
	defer resp.Body.Close()
	snip, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	if resp.StatusCode/100 == 2 {
		return false, nil
	}
	msg := resp.Status
	if s := strings.TrimSpace(string(snip)); s != "" && resp.StatusCode/100 != 3 {
		msg += ": " + strings.Join(strings.Fields(s), " ")
	}
	if resp.StatusCode/100 == 3 {
		msg += " (it redirects: use the final address)"
	}
	retry := resp.StatusCode/100 == 5 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout
	return !retry, errors.New("the webhook answered " + msg)
}

func (s *Server) handleWebhookAdd(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	n := &s.st.st.Notify
	cnt := 0
	for _, t := range n.Targets {
		if t.Type == notifyWebhook {
			cnt++
		}
	}
	if cnt >= maxWebhooks {
		s.st.mu.Unlock()
		http.Error(w, fmt.Sprintf("at most %d webhooks", maxWebhooks), http.StatusBadRequest)
		return
	}
	t := &NotifyTarget{ID: "w_" + randHex(4), Type: notifyWebhook, Name: fmt.Sprintf("Webhook %d", cnt+1)}
	n.Targets = append(n.Targets, t)
	n.normalize()
	s.st.markDirty()
	s.st.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "notify.changed", "notifications", t.Name+" added")
	writeJSON(w, map[string]any{"ok": true, "id": t.ID})
}

func (s *Server) handleWebhookDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &req, 1<<10) {
		return
	}
	s.st.mu.Lock()
	n := &s.st.st.Notify
	t := n.target(req.ID)
	if t == nil || t.Type != notifyWebhook {
		s.st.mu.Unlock()
		http.Error(w, "unknown webhook", http.StatusNotFound)
		return
	}
	var keep []*NotifyTarget
	for _, x := range n.Targets {
		if x.ID != req.ID {
			keep = append(keep, x)
		}
	}
	for _, rl := range n.Rules {
		if len(rl.Send) == 1 && rl.Send[0].Target == req.ID {
			s.st.mu.Unlock()
			http.Error(w, "rule "+rl.Name+" sends only to this webhook: give it another endpoint or delete the rule first", http.StatusConflict)
			return
		}
	}
	n.Targets = keep
	var rules []string
	for _, rl := range n.Rules {
		var sends []RuleSend
		for _, sd := range rl.Send {
			if sd.Target != req.ID {
				sends = append(sends, sd)
			}
		}
		if len(sends) != len(rl.Send) {
			rules = append(rules, rl.Name)
			rl.Send = sends
		}
	}
	n.normalize()
	s.st.markDirty()
	s.st.mu.Unlock()
	s.ntf.mu.Lock()
	s.ntf.dropTarget(req.ID)
	s.ntf.mu.Unlock()
	detail := "webhook " + t.Name + " deleted"
	if len(rules) > 0 {
		detail += " (removed from " + strings.Join(rules, ", ") + ")"
	}
	s.audit.write(actor(r), clientIP(r), "notify.changed", "notifications", detail)
	writeJSON(w, map[string]any{"ok": true})
}
