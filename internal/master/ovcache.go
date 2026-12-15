package master

// The device overview (Cards, List, Map, Dashboard) is the same for every
// user, so it is built at most once per ovMaxAge and every browser gets that
// copy, compressed when it accepts gzip. A browser that already has the
// copy gets "not modified". Any change made in the website drops the copy,
// so it shows at once; what agents report shows within ovMaxAge.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

const ovMaxAge = 2 * time.Second

type ovEntry struct {
	body, gz []byte
	tag      string
}

type ovCache struct {
	mu   sync.Mutex // one build at a time; others wait for it
	at   time.Time
	core []byte              // the shared part, a JSON object
	vars map[string]*ovEntry // per master_update value (admins see a pending master update)
	off  bool                // tests that change the state directly: build every time
}

func (c *ovCache) drop() {
	c.mu.Lock()
	c.core = nil
	c.mu.Unlock()
}

func (c *ovCache) get(upd []byte, build func() []byte) *ovEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.core == nil || c.off || time.Since(c.at) >= ovMaxAge {
		c.core, c.at, c.vars = build(), time.Now(), map[string]*ovEntry{}
	}
	if e := c.vars[string(upd)]; e != nil {
		return e
	}
	body := make([]byte, 0, len(c.core)+len(upd)+20)
	body = append(body, `{"master_update":`...)
	body = append(body, upd...)
	if len(c.core) > 2 {
		body = append(body, ',')
	}
	body = append(body, c.core[1:]...)
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestSpeed)
	zw.Write(body)
	zw.Close()
	sum := sha256.Sum256(body)
	e := &ovEntry{body: body, gz: gz.Bytes(), tag: `W/"` + hex.EncodeToString(sum[:12]) + `"`}
	c.vars[string(upd)] = e
	return e
}

func (c *ovCache) serve(w http.ResponseWriter, r *http.Request, upd []byte, build func() []byte) {
	e := c.get(upd, build)
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("Vary", "Accept-Encoding")
	h.Set("ETag", e.tag)
	if strings.Contains(r.Header.Get("If-None-Match"), e.tag[2:]) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		w.Write(e.gz)
		return
	}
	w.Write(e.body)
}
