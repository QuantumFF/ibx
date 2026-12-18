package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/settings"
)

const SudoIssue = "https://github.com/QuantumFF/ibx/issues/38"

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

func (s Script) Command() string {
	if s.Shared != "" {
		return "set -e\ncd\n" + s.Text
	}
	return "set -e\n" + s.Text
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

func Scripts(c project.Checkout, s settings.Setup, configDir string) ([]Script, error) {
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
	key := "project-" + digest(c.ProjectID)[:16]
	return append(scripts, Script{Text: s.Script, Mark: helper.SetupMark{Key: key, Digest: digest(strings.Join(parts, "\x00"))}}), nil
}

func sudo(text string) (string, bool) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		return "", false
	}
	var found *syntax.CallExpr
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if ok && found == nil && len(call.Args) > 0 && call.Args[0].Lit() == "sudo" {
			found = call
		}
		return found == nil
	})
	if found == nil {
		return "", false
	}
	line := strings.Split(text, "\n")[found.Pos().Line()-1]
	return strings.TrimSpace(line), true
}

func CheckSudo(s Script) error {
	if line, found := sudo(s.Text); found {
		return fmt.Errorf("%s has a sudo command, `%s`, and ibx can't run sudo commands yet. Install into the home folder instead; approving sudo commands comes later (%s)", s.Name(), line, SudoIssue)
	}
	return nil
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
