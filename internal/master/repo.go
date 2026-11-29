package master

// Local release store: release/core/<version>/<os>-<arch>/coremon-agent (+ .sig).

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"coremon/internal/proto"
	"coremon/internal/release"
	"coremon/internal/sign"
)

// Local release store, filled from the version index:
//
//	release/core/<version>/<os>-<arch>/coremon-agent        (+ .sig)
//	release/master/<version>/<os>-<arch>/coremon-master     (+ .sig)
//
// and test builds, put there by hand (signed with the same release key, so
// verified the same way) and never removed by the index sync:
//
//	testbuilds/core/<version>/<os>-<arch>/coremon-agent     (+ .sig)
//	testbuilds/master/<version>/<os>-<arch>/coremon-master  (+ .sig)

type artifactEntry struct {
	proto.Artifact
	Path  string `json:"-"`
	Size  int64  `json:"size"`
	Error string `json:"error,omitempty"`
	Test  bool   `json:"test,omitempty"` // a test build
}

type repo struct {
	mu      sync.RWMutex
	dir     string
	testDir string
	// testStamp: the test build folders as last seen (rescanTests).
	testStamp string
	pub       ed25519.PublicKey
	core      map[string]map[string]*artifactEntry
	masters   map[string]map[string]*artifactEntry
	errors    []string
}

var segRe = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)

func binName(kind string) string {
	if kind == "master" {
		return "coremon-master"
	}
	return "coremon-agent"
}

func (r *repo) scan() {
	core := map[string]map[string]*artifactEntry{}
	masters := map[string]map[string]*artifactEntry{}
	var errs []string

	add := func(kind, version, plat, file string, test bool) {
		pm := release.PlatRe.FindStringSubmatch(plat)
		if pm == nil || !segRe.MatchString(version) {
			return
		}
		m := core
		if kind == "master" {
			m = masters
		}
		if test && m[version][plat] != nil {
			return // the same version from the index wins
		}
		st, err := os.Stat(file)
		if err != nil || !st.Mode().IsRegular() {
			return
		}
		e := &artifactEntry{Path: file, Size: st.Size(), Test: test}
		e.Kind, e.Name, e.Version, e.OS, e.Arch = kind, binName(kind), version, pm[1], pm[2]
		sum, err := sign.FileSHA256(file)
		if err != nil {
			e.Error = err.Error()
		}
		e.SHA256 = sum
		sig, err := os.ReadFile(file + ".sig")
		if err != nil {
			e.Error = "missing signature"
		} else {
			e.Signature = strings.TrimSpace(string(sig))
			if r.pub == nil {
				e.Error = "master has no signing public key"
			} else if !sign.Verify(r.pub, sign.Message(kind, e.Name, version, e.OS, e.Arch, sum), e.Signature) {
				e.Error = "signature does not verify"
			}
		}
		if e.Error != "" {
			what := kind
			if test {
				what += " test build"
			}
			errs = append(errs, fmt.Sprintf("%s %s %s: %s", what, version, plat, e.Error))
			return
		}
		if kind != "master" {
			e.URL = fmt.Sprintf("/dl/core/%s/%s-%s", version, e.OS, e.Arch)
		}
		if m[version] == nil {
			m[version] = map[string]*artifactEntry{}
		}
		m[version][plat] = e
	}
	for _, d := range []struct {
		dir  string
		test bool
	}{{r.dir, false}, {r.testDir, true}} {
		if d.dir == "" {
			continue
		}
		for _, kind := range []string{"core", "master"} {
			files, _ := filepath.Glob(filepath.Join(d.dir, kind, "*", "*", binName(kind)))
			for _, f := range files {
				plat := filepath.Base(filepath.Dir(f))
				ver := filepath.Base(filepath.Dir(filepath.Dir(f)))
				add(kind, ver, plat, f, d.test)
			}
		}
	}
	r.mu.Lock()
	r.core, r.masters, r.errors = core, masters, errs
	r.mu.Unlock()
}

func latest[T any](m map[string]T) string {
	var vs []string
	for v := range m {
		vs = append(vs, v)
	}
	if len(vs) == 0 {
		return ""
	}
	sort.Slice(vs, func(i, j int) bool { return versionLess(vs[i], vs[j]) })
	return vs[len(vs)-1]
}

func (r *repo) masterLatest() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return latest(r.masters)
}

func (r *repo) coreLatest() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return latest(r.core)
}

func (r *repo) coreVersions() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return keysSorted(r.core)
}

func (r *repo) find(kind, version, goos, goarch string) *artifactEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	plat := goos + "-" + goarch
	if kind == "master" {
		return r.masters[version][plat]
	}
	return r.core[version][plat]
}

func (r *repo) path(kind, version, plat string) string {
	return filepath.Join(r.dir, kind, version, plat, binName(kind))
}

type repoVersion struct {
	Version   string   `json:"version"`
	Platforms []string `json:"platforms"`
	Test      bool     `json:"test,omitempty"` // a test build
}

// rescanTests scans again when test builds were added or removed since the
// last look (a new version folder changes the folder times); cheap enough
// for every visit of the Updates page.
func (r *repo) rescanTests() {
	if r.testDir == "" {
		return
	}
	var b strings.Builder
	for _, kind := range []string{"core", "master"} {
		dirs, _ := filepath.Glob(filepath.Join(r.testDir, kind, "*"))
		for _, d := range append([]string{filepath.Join(r.testDir, kind)}, dirs...) {
			if st, err := os.Stat(d); err == nil {
				fmt.Fprintf(&b, "%s %d;", d, st.ModTime().UnixNano())
			}
		}
	}
	r.mu.Lock()
	same := b.String() == r.testStamp
	r.testStamp = b.String()
	r.mu.Unlock()
	if !same {
		r.scan()
	}
}

// testMaster: the newest master test build for the platform, or nil.
func (r *repo) testMaster(plat string) *artifactEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var best *artifactEntry
	for v, ps := range r.masters {
		if e := ps[plat]; e != nil && e.Test && (best == nil || versionLess(best.Version, v)) {
			best = e
		}
	}
	return best
}

type repoSummary struct {
	CoreLatest   string        `json:"core_latest"`
	Core         []repoVersion `json:"core"`
	MasterLatest string        `json:"master_latest"`
	Errors       []string      `json:"errors"`
	SigningKey   string        `json:"signing_key"`
}

func keysSorted[T any](m map[string]T) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return versionLess(out[j], out[i]) })
	return out
}

func (r *repo) summary() repoSummary {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s := repoSummary{CoreLatest: latest(r.core), Core: []repoVersion{}, Errors: r.errors, MasterLatest: latest(r.masters)}
	for _, v := range keysSorted(r.core) {
		rv := repoVersion{Version: v, Platforms: keysSorted(r.core[v])}
		for _, e := range r.core[v] {
			rv.Test = rv.Test || e.Test
		}
		s.Core = append(s.Core, rv)
	}
	if s.Errors == nil {
		s.Errors = []string{}
	}
	if r.pub != nil {
		s.SigningKey = base64.StdEncoding.EncodeToString(r.pub)
	}
	return s
}

func versionLess(a, b string) bool { return release.VersionLess(a, b) }
