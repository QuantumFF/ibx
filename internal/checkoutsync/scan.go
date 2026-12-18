package checkoutsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type Kind string

const (
	KindFile       Kind = "f"
	KindExecutable Kind = "x"
	KindLink       Kind = "l"
)

type Stat struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
	Kind  Kind   `json:"kind"`
}

type ScanRequest struct {
	Root  string `json:"root"`
	Known []Stat `json:"known"`
	Since int64  `json:"since"`
}

type ScanResult struct {
	Started int64    `json:"started"`
	Changed []Stat   `json:"changed"`
	Missing []string `json:"missing"`
}

func ServeScan(in io.Reader, out io.Writer) error {
	var req ScanRequest
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("the helper could not read the scan request: %w", err)
	}
	result, err := scan(req)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func scan(req ScanRequest) (ScanResult, error) {
	result := ScanResult{Started: time.Now().UnixNano()}
	if info, err := os.Stat(req.Root); err != nil || !info.IsDir() {
		return result, fmt.Errorf("the Mirror %s is gone, so ibx can't tell which files the Run changed", req.Root)
	}
	known := make(map[string]Stat, len(req.Known))
	for _, s := range req.Known {
		known[s.Path] = s
	}
	seen := make(map[string]bool, len(req.Known))
	err := filepath.WalkDir(req.Root, func(file string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && (isDependencyFolder(d.Name()) || IsConflictCopy(d.Name())) {
			return filepath.SkipDir
		}
		if d.IsDir() || IsConflictCopy(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		kind, ok := kindOf(info)
		if !ok {
			return nil
		}
		rel, err := filepath.Rel(req.Root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		now := Stat{Path: rel, Size: info.Size(), MTime: info.ModTime().UnixNano(), Kind: kind}
		if before, ok := known[rel]; ok {
			seen[rel] = true
			if before != now {
				result.Changed = append(result.Changed, now)
			}
			return nil
		}
		if sys, ok := info.Sys().(*syscall.Stat_t); !ok || sys.Ctim.Nano() >= req.Since {
			result.Changed = append(result.Changed, now)
		}
		return nil
	})
	if err != nil {
		return result, fmt.Errorf("the helper could not read the Mirror %s: %w", req.Root, err)
	}
	for _, s := range req.Known {
		if !seen[s.Path] {
			result.Missing = append(result.Missing, s.Path)
		}
	}
	return result, nil
}

func kindOf(info fs.FileInfo) (Kind, bool) {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return KindLink, true
	case !info.Mode().IsRegular():
		return "", false
	case info.Mode()&0o111 != 0:
		return KindExecutable, true
	}
	return KindFile, true
}
