package main_test

import (
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func get(port int) (string, error) {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/page.txt")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

func listening(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func TestServeOpensTheServersPortOnTheSenderUntilTheRunStops(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	write(t, o.checkout, "page.txt", "served from the Machine\n")
	port := freePort(t)
	server := "httpd -f -p 127.0.0.1:" + strconv.Itoa(port) + " -h ."

	cmd := o.sender.Command(o.ibx, "serve", strconv.Itoa(port), server)
	cmd.Dir = o.checkout
	done := make(chan struct{})
	var exit int
	var stderr string
	go func() {
		defer close(done)
		exit, _, stderr = run(t, cmd)
	}()

	var body string
	o.waitFor(t, "the server to answer on the Sender", 30*time.Second, func() bool {
		var err error
		body, err = get(port)
		return err == nil
	})
	if body != "served from the Machine\n" {
		t.Errorf("the Sender's port %d answered %q, want the page from the Machine", port, body)
	}

	_, runs, _ := run(t, o.sender.Command(o.ibx, "runs"))
	fields := strings.Split(strings.TrimSpace(runs), "\t")
	if len(fields) != 4 {
		t.Fatalf("ibx runs printed %q, want one Run", runs)
	}
	if stopExit, _, stopErr := run(t, o.sender.Command(o.ibx, "stop", fields[1])); stopExit != 0 {
		t.Fatalf("ibx stop exited %d\nstderr %q", stopExit, stopErr)
	}
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("ibx serve still waits after ibx stop")
	}
	if exit != 143 || !hasIBXPrefix(stderr) {
		t.Errorf("ibx serve exited %d with stderr %q, want 143 and an ibx message", exit, stderr)
	}
	if left := o.processes(t, "httpd"); left != "" {
		t.Errorf("the server still runs on the Machine:\n%s", left)
	}
	if listening(port) {
		t.Errorf("the Sender still listens on port %d after the Run stopped", port)
	}
}

func TestServeFailsBeforeTheRunWhenTheSendersPortIsTaken(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	port := taken.Addr().(*net.TCPAddr).Port

	cmd := o.sender.Command(o.ibx, "serve", strconv.Itoa(port), "touch started")
	cmd.Dir = o.checkout
	exit, _, stderr := run(t, cmd)
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, strconv.Itoa(port)) {
		t.Errorf("ibx serve on a taken port exited %d with %q, want %d and an ibx message naming the port", exit, stderr, ibxFailure)
	}
	if strings.TrimSpace(o.machine.Exec(t, "find / -name started 2>/dev/null; true")) != "" {
		t.Error("the Run started although its port could not be opened")
	}
}

func TestServeRefusesAPortThatIsNotANumber(t *testing.T) {
	t.Parallel()

	sender := harness.NewSender(t)
	exit, _, stderr := run(t, sender.Command(harness.BuildIBX(t, ""), "serve", "http", "true"))
	if exit != ibxFailure || !hasIBXPrefix(stderr) {
		t.Errorf("ibx serve http exited %d with %q, want %d and an ibx message", exit, stderr, ibxFailure)
	}
}

func TestServeOpensThePortAgainAfterADroppedConnection(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	write(t, o.checkout, "page.txt", "served from the Machine\n")
	port := freePort(t)

	cmd := o.sender.Command(o.ibx, "serve", strconv.Itoa(port), "httpd -f -p 127.0.0.1:"+strconv.Itoa(port)+" -h .")
	cmd.Dir = o.checkout
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	answers := func() bool { _, err := get(port); return err == nil }
	o.waitFor(t, "the server to answer on the Sender", 30*time.Second, answers)

	o.machine.DropConnections(t)
	o.waitFor(t, "the forward to drop", 10*time.Second, func() bool { return !answers() })
	o.waitFor(t, "the server to answer again after the dropped connection", 30*time.Second, answers)
}
