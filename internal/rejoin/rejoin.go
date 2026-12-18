package rejoin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const keptFor = 24 * time.Hour

type Request struct {
	Checkout string
	Dir      string
	Command  string
}

type Record struct {
	Run     string `json:"run"`
	Machine string `json:"machine"`
	Files   string `json:"files"`
}

func folder(state string) string {
	return filepath.Join(state, "rejoin")
}

func (r Request) file(state string) string {
	sum := sha256.Sum256([]byte(r.Checkout + "\x00" + r.Dir + "\x00" + r.Command))
	return filepath.Join(folder(state), hex.EncodeToString(sum[:16])+".json")
}

func Find(state string, r Request) (Record, bool, error) {
	data, err := os.ReadFile(r.file(state))
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, false, nil
	}
	return rec, true, nil
}

func Remember(state string, r Request, rec Record) error {
	if err := os.MkdirAll(folder(state), 0o700); err != nil {
		return err
	}
	forgetOld(state)
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	file := r.file(state)
	partial := file + "." + rec.Run + ".partial"
	if err := os.WriteFile(partial, data, 0o600); err != nil {
		return err
	}
	return os.Rename(partial, file)
}

func Forget(state string, r Request, run string) error {
	rec, found, err := Find(state, r)
	if err != nil || !found || rec.Run != run {
		return err
	}
	if err := os.Remove(r.file(state)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func forgetOld(state string) {
	entries, err := os.ReadDir(folder(state))
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && time.Since(info.ModTime()) > keptFor {
			_ = os.Remove(filepath.Join(folder(state), e.Name()))
		}
	}
}

func ForgetMachine(state, machine string) error {
	files, err := filepath.Glob(filepath.Join(folder(state), "*.json"))
	if err != nil {
		return err
	}
	var problems []error
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var rec Record
		if json.Unmarshal(data, &rec) != nil || rec.Machine != machine {
			continue
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}
