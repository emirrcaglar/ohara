package devicesync

import (
	"runtime/debug"
	"time"
)

type CompanionUpdate struct {
	SHA256      string         `json:"sha256"`
	Size        int64          `json:"size"`
	DownloadURL string         `json:"downloadUrl"`
	Build       CompanionBuild `json:"build"`
}

type CompanionBuild struct {
	Revision   string    `json:"revision"`
	CommitTime time.Time `json:"commitTime"`
}

// Use the executable's source revision, independent of deployment or file timestamps.
func CompanionBuildInfo(info *debug.BuildInfo) CompanionBuild {
	var build CompanionBuild
	if info == nil || info.Path != "ohara/src/cmd/companion" {
		return build
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			build.Revision = setting.Value
		case "vcs.time":
			build.CommitTime, _ = time.Parse(time.RFC3339, setting.Value)
		}
	}
	return build
}

func (b CompanionBuild) NewerThan(current CompanionBuild) bool {
	return current.Revision != "" && b.Revision != "" && b.Revision != current.Revision &&
		!current.CommitTime.IsZero() && !b.CommitTime.IsZero() && b.CommitTime.After(current.CommitTime)
}
