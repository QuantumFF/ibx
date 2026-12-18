package machine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/pool"
)

const (
	FromSSHConfig = "SSH config"
	FromTailscale = "Tailscale"
)

const (
	tailscaleTimeout = 5 * time.Second
	maxIncludeDepth  = 16
)

var tailscaleSystems = []string{"linux", "windows"}

type Suggestion struct {
	Name    string
	From    []string
	Offline bool
}

type Suggestions struct {
	Machines []Suggestion
	Notes    []string
}

func Suggest(d dirs.Dirs) (Suggestions, error) {
	p, err := pool.Load(d.Config)
	if err != nil {
		return Suggestions{}, err
	}
	var s Suggestions
	found := map[string]*Suggestion{}
	add := func(name, from string, offline bool) {
		if pool.CheckName(name) != nil || slices.ContainsFunc(p.Machines, func(m pool.Machine) bool { return m.Name == name }) {
			return
		}
		if m, ok := found[name]; ok {
			if !slices.Contains(m.From, from) {
				m.From = append(m.From, from)
			}
			m.Offline = m.Offline || offline
			return
		}
		found[name] = &Suggestion{Name: name, From: []string{from}, Offline: offline}
	}
	if home, err := os.UserHomeDir(); err == nil {
		sshDir := filepath.Join(home, ".ssh")
		for _, host := range sshConfigHosts(sshDir, filepath.Join(sshDir, "config"), 0) {
			add(host, FromSSHConfig, false)
		}
	}
	peers, note := tailscalePeers()
	if note != "" {
		s.Notes = append(s.Notes, note)
	}
	for _, peer := range peers {
		add(peer.name, FromTailscale, !peer.online)
	}
	for _, m := range found {
		s.Machines = append(s.Machines, *m)
	}
	slices.SortFunc(s.Machines, func(a, b Suggestion) int { return strings.Compare(a.Name, b.Name) })
	return s, nil
}

func (s Suggestions) Describe() string {
	var b strings.Builder
	if len(s.Machines) == 0 {
		b.WriteString("ibx found no Machines to suggest in ~/.ssh/config or Tailscale.\n")
	} else {
		b.WriteString("Machines you could add:\n")
		for _, m := range s.Machines {
			from := strings.Join(m.From, ", ")
			if m.Offline {
				from += ", offline"
			}
			fmt.Fprintf(&b, "  %s  %s\n", m.Name, from)
		}
	}
	for _, n := range s.Notes {
		fmt.Fprintf(&b, "Note: %s\n", n)
	}
	b.WriteString("Add one by its SSH name with `ibx machine add NAME`.\n")
	return b.String()
}

func sshConfigHosts(sshDir, file string, depth int) []string {
	data, err := os.ReadFile(file)
	if err != nil || depth > maxIncludeDepth {
		return nil
	}
	var hosts []string
	for line := range strings.Lines(string(data)) {
		keyword, args := sshConfigLine(line)
		switch keyword {
		case "host":
			for _, h := range args {
				if !strings.ContainsAny(h, "*?!") {
					hosts = append(hosts, h)
				}
			}
		case "include":
			for _, pattern := range args {
				if !filepath.IsAbs(pattern) {
					pattern = filepath.Join(sshDir, pattern)
				}
				matches, _ := filepath.Glob(pattern)
				for _, m := range matches {
					hosts = append(hosts, sshConfigHosts(sshDir, m, depth+1)...)
				}
			}
		}
	}
	return hosts
}

func sshConfigLine(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	keyword := strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), " \t")
	var args []string
	for _, f := range strings.Fields(rest) {
		args = append(args, strings.Trim(f, `"`))
	}
	return keyword, args
}

type tailscalePeer struct {
	name   string
	online bool
}

func tailscalePeers() ([]tailscalePeer, string) {
	program, err := exec.LookPath("tailscale")
	if err != nil {
		return nil, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), tailscaleTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, program, "status", "--json")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		reason := strings.TrimSpace(stderr.String())
		if reason == "" || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = err.Error()
		}
		return nil, "Tailscale is installed, but `tailscale status --json` failed, so its Machines aren't listed: " + reason
	}
	var status struct {
		Peer map[string]struct {
			HostName string
			DNSName  string
			OS       string
			Online   bool
		}
	}
	if err := json.Unmarshal(out, &status); err != nil {
		return nil, "`tailscale status --json` printed something ibx can't read, so Tailscale's Machines aren't listed: " + err.Error()
	}
	var peers []tailscalePeer
	for _, p := range status.Peer {
		if !slices.Contains(tailscaleSystems, strings.ToLower(p.OS)) {
			continue
		}
		name, _, _ := strings.Cut(p.DNSName, ".")
		if name == "" {
			name = p.HostName
		}
		peers = append(peers, tailscalePeer{name: strings.ToLower(name), online: p.Online})
	}
	return peers, ""
}
