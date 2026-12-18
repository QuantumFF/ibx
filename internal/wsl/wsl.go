package wsl

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const Notice = "WSL support is experimental: ibx may ask for secrets on every Run, and Availability Rules may not see the load or battery of Windows itself"

const shownMarker = "wsl-notice-shown"

func Detected(getenv func(string) string, osRelease string) bool {
	return getenv("WSL_DISTRO_NAME") != "" || strings.Contains(strings.ToLower(osRelease), "microsoft")
}

func FirstTime(stateDir string) bool {
	marker := filepath.Join(stateDir, shownMarker)
	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err := os.MkdirAll(stateDir, 0o700); err == nil {
		_ = os.WriteFile(marker, nil, 0o600)
	}
	return true
}
