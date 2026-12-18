package checkoutsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/remote"
)

const probeWorkers = 8

type ProbeRequest struct {
	Mirror string   `json:"mirror"`
	Uses   []string `json:"uses"`
	Git    string   `json:"git"`
	Files  []string `json:"files"`
}

type ProbeResult struct {
	Git     string   `json:"git"`
	Missing []string `json:"missing"`
}

func ServeProbe(stateDir string, in io.Reader, out io.Writer) error {
	var req ProbeRequest
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("the helper could not read the probe request: %w", err)
	}
	release, err := mirrors.NewStore(stateDir, readings.ForMachine(stateDir)).Hold(req.Mirror, req.Uses...)
	if err != nil {
		return err
	}
	defer release()
	git, err := gitFingerprint(req.Git)
	if err != nil {
		return err
	}
	result := ProbeResult{Git: git}
	result.Missing = missing(req.Mirror, req.Files)
	return json.NewEncoder(out).Encode(result)
}

func missing(root string, files []string) []string {
	gone := make([]bool, len(files))
	var wg sync.WaitGroup
	for w := range probeWorkers {
		wg.Go(func() {
			for i := w; i < len(files); i += probeWorkers {
				_, err := os.Lstat(filepath.Join(root, files[i]))
				gone[i] = err != nil
			}
		})
	}
	wg.Wait()
	var out []string
	for i, p := range files {
		if gone[i] {
			out = append(out, p)
		}
	}
	return out
}

func probeMirror(t Target, files []string) (ProbeResult, error) {
	body, err := json.Marshal(ProbeRequest{Mirror: t.Mirror, Uses: t.Uses(), Git: path.Join(t.Mirrors, t.Checkout.CommonDir), Files: files})
	if err != nil {
		return ProbeResult{}, err
	}
	answer, err := t.Machine.Run("exec "+remote.Quote(t.Helper)+" helper probe", strings.NewReader(string(body)))
	if err != nil {
		return ProbeResult{}, fmt.Errorf("comparing the Mirror on %s with %s: %w", t.Machine.Name, t.Checkout.Root, err)
	}
	var result ProbeResult
	if err := json.Unmarshal([]byte(answer), &result); err != nil {
		return ProbeResult{}, fmt.Errorf("the helper on %s answered the probe with %q: %w", t.Machine.Name, answer, err)
	}
	return result, nil
}

func gitFingerprint(root string) (string, error) {
	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	var lines []string
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isGitScratch(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && isGitObject(rel) {
			lines = append(lines, "o\x00"+rel+"\n")
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		line, err := fingerprintLine(file, rel, info)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		lines = append(lines, line)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("reading the git folder %s: %w", root, err)
	}
	slices.Sort(lines)
	sum := sha256.New()
	for _, line := range lines {
		sum.Write([]byte(line))
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func fingerprintLine(file, rel string, info fs.FileInfo) (string, error) {
	switch {
	case info.IsDir():
		return "d\x00" + rel + "\x00\n", nil
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(file)
		return "l\x00" + rel + "\x00" + target + "\n", err
	}
	var nanos int64
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		nanos = sys.Mtim.Nano()
	}
	return "f\x00" + rel + "\x00" + strconv.FormatUint(uint64(info.Mode()), 8) + " " + strconv.FormatInt(info.Size(), 10) + " " + strconv.FormatInt(nanos, 10) + "\n", nil
}

func isGitObject(rel string) bool {
	folder, name := path.Split(rel)
	switch {
	case folder == "objects/pack/":
		return strings.HasPrefix(name, "pack-")
	case len(folder) == len("objects/00/") && strings.HasPrefix(folder, "objects/"):
		return isHex(folder[len("objects/"):len("objects/00")]) && isHex(name)
	}
	return false
}

func isHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return s != ""
}

func isGitScratch(rel string, dir bool) bool {
	name := path.Base(rel)
	switch {
	case strings.HasPrefix(name, "tmp_obj_"), strings.HasSuffix(name, ".lock"):
		return true
	case dir && path.Dir(rel) == "objects":
		return strings.HasPrefix(name, "incoming-") || strings.HasPrefix(name, "tmp_objdir-")
	case path.Dir(rel) == "objects/pack":
		return strings.HasPrefix(name, "tmp_") || strings.HasPrefix(name, ".tmp-")
	}
	return false
}
