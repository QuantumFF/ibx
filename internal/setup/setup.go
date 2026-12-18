package setup

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/sudo"
)

type Script struct {
	Shared string
	Text   string
	Mark   helper.SetupMark
}

func (s Script) Name() string {
	if s.Shared != "" {
		return fmt.Sprintf("the shared Setup Script %q", s.Shared)
	}
	return "the Project's Setup Script"
}

const sudoPrelude = `ibx_sudo_password_%[1]s=
{ IFS= read -r ibx_sudo_password_%[1]s <&3; } 2>/dev/null
exec 3<&-
ibx_sudo_%[1]s() { { local -; set +x; } 2>/dev/null; IBX_SUDO_PASSWORD="$ibx_sudo_password_%[1]s" command sudo -k -A "$@"; }
ibx_sudo_last_%[1]s() { { local -; set +x; } 2>/dev/null; ibx_sudo_%[1]s "$@"; local status=$?; unset ibx_sudo_password_%[1]s; return "$status"; }
`

func (s Script) Sudo() ([]string, error) {
	commands, err := sudo.Commands(s.Text)
	if err != nil {
		return nil, fmt.Errorf("ibx can't read it as Bash, so it can't tell which sudo commands need approval: %w; %s", err, s.HowToFix())
	}
	return commands, nil
}

func (s Script) Command(usesSudo bool) (string, error) {
	prelude, text := "set -e\n", s.Text
	if usesSudo {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return "", err
		}
		name := hex.EncodeToString(token)
		rewritten, err := sudo.Rewrite(s.Text, "ibx_sudo_"+name, "ibx_sudo_last_"+name, "ibx_sudo_password_"+name)
		if err != nil {
			return "", err
		}
		prelude, text = fmt.Sprintf(sudoPrelude, name)+prelude, rewritten
	}
	if s.Shared != "" {
		prelude += "cd\n"
	}
	return prelude + text, nil
}

func (s Script) HowToFix() string {
	if s.Shared != "" {
		return fmt.Sprintf("save a fixed one with `ibx setup share %s < script.sh`", s.Shared)
	}
	return "save a fixed one with `ibx project save`"
}

func SharedFile(configDir, name string) string {
	return filepath.Join(configDir, "setup", name+".sh")
}

func SaveShared(configDir, name string, content []byte) error {
	if !settings.SharedScriptName.MatchString(name) {
		return fmt.Errorf("%q is not a shared Setup Script name; use letters, digits, - and _", name)
	}
	path := SharedFile(configDir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

func Scripts(c project.Checkout, s settings.Setup, configDir, mirror string) ([]Script, error) {
	var scripts []Script
	for _, name := range s.Shared {
		text, err := os.ReadFile(SharedFile(configDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("the Project uses the shared Setup Script %q, and %s doesn't exist; save it with `ibx setup share %s < script.sh`", name, SharedFile(configDir, name), name)
		}
		if err != nil {
			return nil, err
		}
		scripts = append(scripts, Script{Shared: name, Text: string(text), Mark: helper.SetupMark{Key: "shared-" + name, Digest: digest(string(text))}})
	}
	if strings.TrimSpace(s.Script) == "" {
		return scripts, nil
	}
	parts := []string{s.Script}
	for _, name := range s.ReplayOn {
		content, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(name)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			parts = append(parts, name, "missing")
		case err != nil:
			return nil, err
		default:
			parts = append(parts, name, digest(string(content)))
		}
	}
	return append(scripts, Script{Text: s.Script, Mark: helper.SetupMark{Key: mirrors.SetupKey(mirror), Digest: digest(strings.Join(parts, "\x00"))}}), nil
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
