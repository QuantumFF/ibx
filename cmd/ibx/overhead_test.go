package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const (
	benchFolders      = 60
	benchFilesEach    = 50
	benchCommits      = 20
	benchDependencies = 20000
)

func BenchmarkOverhead(b *testing.B) {
	ibx := harness.BuildIBX(b, "")
	m := harness.StartMachines(b, 1)[0]
	sender := harness.NewSender(b, m)
	if out, err := sender.Command(ibx, "machine", "add", m.Name).CombinedOutput(); err != nil {
		b.Fatalf("ibx machine add: %v\n%s", err, out)
	}
	checkout := benchCheckout(b, sender)
	send := func(command string) time.Duration {
		b.Helper()
		cmd := sender.Command(ibx, "run", command)
		cmd.Dir = checkout
		start := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("ibx run %q: %v\n%s", command, err, out)
		}
		return time.Since(start)
	}
	send(fmt.Sprintf("mkdir -p node_modules && cd node_modules && seq %d | xargs touch", benchDependencies))
	send("true")

	ssh := func() time.Duration {
		start := time.Now()
		if out, err := sender.Command("ssh", m.Name, "true").CombinedOutput(); err != nil {
			b.Fatalf("ssh: %v\n%s", err, out)
		}
		return time.Since(start)
	}

	cases := []struct {
		name   string
		change func(i int)
	}{
		{"unchanged", func(int) {}},
		{"one-file-changed", func(i int) { benchWrite(b, checkout, "dir0/file0.txt", fmt.Sprintf("edit %d\n", i)) }},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			before := len(readLog(b, sender, ibx, "-n", "0"))
			var total, sshTotal time.Duration
			i := 0
			for b.Loop() {
				c.change(i)
				i++
				total += send("true")
				sshTotal += ssh()
			}
			entries := readLog(b, sender, ibx, "-n", "0")[before:]
			var sum timing
			for _, e := range entries {
				if e.Timing == nil {
					b.Fatalf("a Run logged no timing: %+v", e)
				}
				sum.Connect += e.Timing.Connect
				sum.Push += e.Timing.Push
				sum.Command += e.Timing.Command
				sum.Return += e.Timing.Return
			}
			n := float64(len(entries))
			b.ReportMetric(float64(total.Microseconds())/1000/n, "total-ms/run")
			b.ReportMetric(sum.Connect/n, "connect-ms/run")
			b.ReportMetric(sum.Push/n, "push-ms/run")
			b.ReportMetric(sum.Command/n, "command-ms/run")
			b.ReportMetric(sum.Return/n, "return-ms/run")
			b.ReportMetric((sum.Push+sum.Return)/n, "sync-ms/run")
			b.ReportMetric(float64(sshTotal.Microseconds())/1000/n, "plain-ssh-ms")
		})
	}
}

func benchCheckout(b *testing.B, sender *harness.Sender) string {
	b.Helper()
	checkout := sender.NewCheckout(b, map[string]string{".gitignore": "node_modules/\n"})
	for c := range benchCommits {
		for f := range benchFolders * benchFilesEach / benchCommits {
			n := c*benchFolders*benchFilesEach/benchCommits + f
			benchWrite(b, checkout, fmt.Sprintf("dir%d/file%d.txt", n%benchFolders, n), fmt.Sprintf("file %d, commit %d\n", n, c))
		}
		sender.Git(b, checkout, "add", "--all")
		sender.Git(b, checkout, "commit", "--quiet", "--message", fmt.Sprintf("commit %d", c))
	}
	for i := range benchDependencies {
		benchWrite(b, checkout, fmt.Sprintf("node_modules/pkg%d/file%d.js", i%500, i), "x\n")
	}
	return checkout
}

func benchWrite(b *testing.B, dir, name, content string) {
	b.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.Fatal(err)
	}
}
