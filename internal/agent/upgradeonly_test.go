package agent

import (
	"testing"

	"coremon/internal/proto"
)

// The agent itself refuses any version that is not higher than its own.
func TestUpgradeOnly(t *testing.T) {
	for _, c := range []struct {
		cur, offered string
		ok           bool
	}{
		{"0.3.30", "0.3.31", true},
		{"0.3.30", "0.3.100", true},
		{"0.3.30", "0.4.0", true},
		{"0.3.30", "0.3.30", false},
		{"0.3.30", "0.3.29", false},
		{"0.3.30", "0.3.4", false},
		{"0.3.30", "0.2.99", false},
	} {
		err := upgradeOnly(c.cur, &proto.Artifact{Kind: "core", Version: c.offered})
		if (err == nil) != c.ok {
			t.Errorf("%s → %s: %v", c.cur, c.offered, err)
		}
	}
	if upgradeOnly("0.3.30", nil) == nil {
		t.Error("missing artifact accepted")
	}
}
