package apps

import (
	"slices"
	"testing"
)

func TestAnacron(t *testing.T) {
	d := defs[slices.IndexFunc(defs, func(d def) bool { return d.name == "Anacron" })]
	if !d.re.MatchString("anacron") || d.re.MatchString("cron") || d.re.MatchString("cronie-anacron") {
		t.Error("Debian package")
	}
	for _, fam := range []string{famEL, famSUSE} {
		if f, _ := d.forFamily(fam); !f.re.MatchString("cronie-anacron") || f.re.MatchString("cronie") {
			t.Errorf("%s package", fam)
		}
	}
	sys := &System{Active: map[string]bool{}, Enabled: map[string]bool{"anacron.timer": true}}
	var a App
	d.service(&a, "", sys)
	if a.Running != "" {
		t.Errorf("a state without a timer: %+v", a)
	}
	parseListUnits("anacron.timer loaded active waiting Trigger anacron every hour\n", sys.Active)
	d.service(&a, "", sys)
	if a.Running != "running" || a.Boot != "enabled" {
		t.Errorf("timer: %+v", a)
	}
	sys.Active["anacron.timer"] = false
	if d.service(&a, "", sys); a.Running != "stopped" {
		t.Errorf("stopped timer: %+v", a)
	}
}
