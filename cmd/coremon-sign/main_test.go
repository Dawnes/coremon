package main

import "testing"

func TestAssetName(t *testing.T) {
	for _, c := range [][4]string{
		{"agent", "0.3.40", "linux-amd64", "coremon-agent-0.3.40-linux-amd64"},
		{"master", "0.3.196", "linux-arm64", "coremon-master-0.3.196-linux-arm64"},
		{"receiver", "0.1.0", "windows-amd64", "coremon-receiver-0.1.0-windows-amd64.exe"},
	} {
		if got := AssetName(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%s: %s", c[0], got)
		}
	}
}
