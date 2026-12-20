package app

import (
	"encoding/json"
	"os"
	"sync"
)

// buildVersion is injected by release builds:
//
//	go build -ldflags "-X github.com/irving-frias/drupal-watcher/internal/app.buildVersion=1.2.96"
//
// It takes precedence over composer.json so downloaded binaries report the
// release version even when run outside a Composer project root.
var buildVersion string

var (
	versionOnce sync.Once
	version     string
)

func PkgVersion() string {
	versionOnce.Do(func() {
		version = resolveVersion()
	})
	return version
}

func resolveVersion() string {
	if buildVersion != "" {
		return buildVersion
	}
	return versionFromComposer("composer.json")
}

func versionFromComposer(path string) string {
	composer, err := os.ReadFile(path)
	if err != nil {
		return "0.1.0"
	}
	var meta struct {
		Extra struct {
			Version string `json:"drupal-watcher-version"`
		} `json:"extra"`
	}
	if err := json.Unmarshal(composer, &meta); err != nil {
		return "0.1.0"
	}
	if meta.Extra.Version == "" {
		return "0.1.0"
	}
	return meta.Extra.Version
}
