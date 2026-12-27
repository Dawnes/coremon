package master

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSNMPCopy(t *testing.T) {
	s, _, c, _ := healthHost(t)
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"pub-secret": testSwitch()}}))
	const a, b, p = "l_00000000000000c1", "l_00000000000000c2", "l_00000000000000c3"
	s.st.st.Locals = map[string]*LocalDevice{}
	for id, name := range map[string]string{a: "sw-a", b: "sw-b", p: "sw-pub"} {
		s.st.st.Locals[id] = &LocalDevice{ID: id, Name: name, Checks: Checks{Address: "192.0.2.2"}, wiring: wiring{IsSwitch: true}}
	}
	first := snmpCfg{Version: "3", User: "reader", Auth: "SHA-256", AuthPass: "first-secret", Priv: "AES-256", PrivPass: "second-secret"}
	s.st.st.SNMP = map[string]*snmpCfg{a: &first, p: {Version: "2c", Community: "pub-secret"}}
	do := func(id, body string, want int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		code, out := c.do(method, "/api/ui/locals/"+id+"/snmp", body)
		if code != want {
			t.Fatalf("%s: %d %s", body, code, out)
		}
		if strings.Contains(out, "-secret") {
			t.Errorf("a secret in the answer: %s", out)
		}
		return out
	}
	if v := do(b, "", 200); !strings.Contains(v, `"from":[{"id":"`+a+`","name":"sw-a","version":"3","user":"reader","auth":"SHA-256","priv":"AES-256"},{"id":"`+p+`","name":"sw-pub","version":"2c"}]`) {
		t.Errorf("to copy from: %s", v)
	}
	if v := do(a, "", 200); strings.Contains(v, `"name":"sw-a"`) {
		t.Errorf("offers itself: %s", v)
	}
	const v3 = `{"version":"3","user":"reader","auth":"SHA-256","priv":"AES-256","from":"` + a + `"`
	do(b, v3+`}`, 200)
	if got := s.st.st.SNMP[b]; *got != first || got == &first {
		t.Errorf("copied: %+v", got)
	}
	do(b, v3+`,"priv_pass":"typed-by-hand"}`, 200)
	if got := s.st.st.SNMP[b]; got.AuthPass != "first-secret" || got.PrivPass != "typed-by-hand" {
		t.Errorf("a typed password: %+v", got)
	}
	do(b, strings.Replace(v3, "reader", "other", 1)+`}`, 400)
	do(b, `{"version":"2c","from":"`+a+`"}`, 400)
	do(b, `{"version":"2c","from":"l_00000000000000c9"}`, 409)
	if out := do(b, `{"version":"2c","from":"`+p+`","test":true}`, 200); !strings.Contains(out, `"ports":8`) || s.st.st.SNMP[b].Version != "3" {
		t.Errorf("test: %s", out)
	}
	do(b, v3+`,"auth_pass":"typed-by-hand","priv_pass":"typed-by-hand"}`, 200)
	if *s.st.st.SNMP[a] != first {
		t.Error("changed the source")
	}
	log, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "audit.jsonl"))
	if n := strings.Count(string(log), "SHA-256 and AES-256, copied from sw-a"); n != 2 || strings.Contains(string(log), "-secret") {
		t.Errorf("audit log, %d copies: %s", n, log)
	}
}
