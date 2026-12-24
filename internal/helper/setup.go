package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/QuantumFF/ibx/internal/mirrors"
)

type SetupMark struct {
	Key    string `json:"key"`
	Digest string `json:"digest"`
}

type SetupStatus string

const (
	SetupRunning SetupStatus = "running"
	SetupDone    SetupStatus = "done"
	SetupFailed  SetupStatus = "failed"
)

type SetupRecord struct {
	Digest   string      `json:"digest"`
	Status   SetupStatus `json:"status"`
	Run      string      `json:"run"`
	ExitCode int         `json:"exit_code"`
}

type RetryResult struct {
	Cleared int `json:"cleared"`
}

var setupKey = regexp.MustCompile(`^[a-z]+-[A-Za-z0-9_-]{1,80}$`)

func setupFile(state, key string) (string, error) {
	if !setupKey.MatchString(key) {
		return "", fmt.Errorf("%q is not a Setup Script key", key)
	}
	return filepath.Join(state, mirrors.SetupRecordsDir, key+".json"), nil
}

func readSetup(state, key string) (SetupRecord, bool, error) {
	var rec SetupRecord
	path, err := setupFile(state, key)
	if err != nil {
		return rec, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, false, fmt.Errorf("%s: %w", path, err)
	}
	return rec, true, nil
}

func writeSetup(state, key string, rec SetupRecord) error {
	path, err := setupFile(state, key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+key+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func removeSetup(state, key string) error {
	path, err := setupFile(state, key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func setupRecords(state string, keys []string) (map[string]SetupRecord, error) {
	records := map[string]SetupRecord{}
	for _, key := range keys {
		rec, found, err := readSetup(state, key)
		if err != nil {
			return nil, err
		}
		if found {
			records[key] = rec
		}
	}
	return records, nil
}

func joinSetup(req Request) (runDir, *Result, error) {
	rec, found, err := readSetup(req.State, req.Setup.Key)
	if err != nil || !found || rec.Digest != req.Setup.Digest {
		return "", nil, err
	}
	switch rec.Status {
	case SetupDone:
		return "", &Result{Run: rec.Run}, nil
	case SetupRunning:
		other, err := findRun(req.State, rec.Run, 0)
		if err == nil && other.exists() && (other.finished() || other.supervised()) {
			return other, nil, nil
		}
	}
	return "", nil, nil
}

func endSetup(req Request, ending Ending, exitCode int) error {
	rec, found, err := readSetup(req.State, req.Setup.Key)
	if err != nil || !found || rec.Run != req.Run {
		return err
	}
	switch {
	case ending == Finished && exitCode == 0:
		rec.Status = SetupDone
	case ending == Finished:
		rec.Status, rec.ExitCode = SetupFailed, exitCode
	default:
		return removeSetup(req.State, req.Setup.Key)
	}
	return writeSetup(req.State, req.Setup.Key, rec)
}

func retrySetups(state string, keys []string) (RetryResult, error) {
	var result RetryResult
	for _, key := range keys {
		rec, found, err := readSetup(state, key)
		if err != nil {
			return result, err
		}
		if found && rec.Status == SetupFailed {
			if err := removeSetup(state, key); err != nil {
				return result, err
			}
			result.Cleared++
		}
	}
	return result, nil
}
