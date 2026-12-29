package devicesync

import (
	"runtime/debug"
	"testing"
	"time"
)

func TestCompanionBuildOrdering(t *testing.T) {
	current := CompanionBuildInfo(&debug.BuildInfo{
		Path: "ohara/src/cmd/companion",
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc"},
			{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
		},
	})
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	for _, tc := range []struct {
		name   string
		remote CompanionBuild
		want   bool
	}{
		{"newer", CompanionBuild{"def", later}, true},
		{"rebuilt", CompanionBuild{"abc", later}, false},
		{"older", CompanionBuild{"def", now.Add(-time.Hour)}, false},
		{"same time", CompanionBuild{"def", now}, false},
		{"missing revision", CompanionBuild{"", later}, false},
		{"missing time", CompanionBuild{"def", time.Time{}}, false},
		{"legacy server", CompanionBuild{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.remote.NewerThan(current); got != tc.want {
				t.Fatalf("NewerThan = %v, want %v", got, tc.want)
			}
			if tc.remote.NewerThan(CompanionBuildInfo(nil)) {
				t.Fatal("unknown local build should suppress updates")
			}
		})
	}
}
