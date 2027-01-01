package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const managedSettingsFile = "/etc/claude-code/managed-settings.json"

func sandboxIsOn(cwd string, getenv func(string) string) bool {
	files := []string{managedSettingsFile, SettingsFile(getenv)}
	for _, folder := range []string{getenv("CLAUDE_PROJECT_DIR"), cwd} {
		if folder != "" {
			files = append(files,
				filepath.Join(folder, ".claude", "settings.json"),
				filepath.Join(folder, ".claude", "settings.local.json"))
		}
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var s approvalSettings
		_ = json.Unmarshal(raw, &s)
		if s.Sandbox.Enabled {
			return true
		}
	}
	return false
}
