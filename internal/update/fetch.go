package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	repository = "QuantumFF/ibx"
	edgeBuild  = "https://github.com/" + repository + "/releases/download/edge/"
	sumsFile   = "SHA256SUMS"
	bundleFile = "ibx.sigstore.json"
	signer     = repository + "/.github/workflows/ci.yml"
)

func fetch(folder, name string) (string, error) {
	path := filepath.Join(folder, name)
	out, err := exec.Command("curl", "--fail", "--silent", "--show-error", "--location", "--proto", "=https",
		"--connect-timeout", "15", "--max-time", "600", "--output", path, edgeBuild+name).CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("ibx downloads updates with curl, and there is no curl on PATH")
	}
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return path, nil
}

func fetchSums(folder string) (map[string]string, error) {
	path, err := fetch(folder, sumsFile)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if fields := strings.Fields(line); len(fields) == 2 {
			sums[fields[1]] = fields[0]
		}
	}
	return sums, nil
}

func fetchBuild(folder, name, want string) error {
	path, err := fetch(folder, name)
	if err != nil {
		return err
	}
	sum, err := sumOf(path)
	if err != nil {
		return err
	}
	if sum != want {
		return fmt.Errorf("%s doesn't match its checksum. A newer build may be going up right now, so try again in a minute", name)
	}
	return os.Chmod(path, 0o755)
}

func checkProvenance(folder string, files []file) (signed bool, err error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return false, nil
	}
	bundle, err := fetch(folder, bundleFile)
	if err != nil {
		return false, err
	}
	for _, f := range files {
		out, err := exec.Command(gh, "attestation", "verify", filepath.Join(folder, f.name), "--bundle", bundle, "--repo", repository,
			"--signer-workflow", signer, "--source-ref", "refs/heads/main", "--deny-self-hosted-runners").CombinedOutput()
		if err != nil {
			return false, fmt.Errorf("gh couldn't confirm that %s was built from ibx's main branch: %w: %s", f.name, err, strings.TrimSpace(string(out)))
		}
	}
	return true, nil
}
