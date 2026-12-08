package main

import (
	"runtime/debug"
	"testing"
)

func TestBuildVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	for _, c := range []struct {
		stamped string
		read    func() (*debug.BuildInfo, bool)
		want    string
	}{
		{"v0.1.0", info("v0.0.9"), "v0.1.0"}, // goreleaser's -X wins
		{"dev", info("v0.1.0"), "v0.1.0"},    // go install …@v0.1.0
		{"dev", info("(devel)"), "dev"},      // go build in a checkout
		{"dev", info(""), "dev"},
		{"dev", none, "dev"},
	} {
		if got := buildVersion(c.stamped, c.read); got != c.want {
			t.Errorf("buildVersion(%q) = %q, want %q", c.stamped, got, c.want)
		}
	}
}
