package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/settings"
)

func routeCommand() error {
	var req routing.Request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("ibx route reads one JSON object with command and cwd: %w", err)
	}
	if req.Dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		req.Dir = wd
	}
	decision, err := routing.Route(req, resolveDirs())
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(decision)
}

func routingCommand(args []string) error {
	d := resolveDirs()
	switch {
	case len(args) == 1 && (args[0] == "on" || args[0] == "off"):
		if err := routing.SetOn(d.Config, args[0] == "on"); err != nil {
			return err
		}
		fmt.Printf("Turned Routing %s for every Project.\n", args[0])
		return nil
	case len(args) == 1 && args[0] == "status":
		on, err := routing.On(d.Config)
		if err != nil {
			return err
		}
		state := "off"
		if on {
			state = "on"
		}
		fmt.Printf("Routing is %s\n", state)
		return nil
	case len(args) >= 2 && args[0] == "replay":
		return replay(args[1:])
	}
	return errors.New("usage: ibx routing on|off|status | ibx routing replay [--settings FILE] [--show] RECORDING")
}

func replay(args []string) error {
	var settingsFile string
	var show bool
	var paths []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--settings" && i+1 < len(args):
			settingsFile = args[i+1]
			i++
		case args[i] == "--show":
			show = true
		default:
			paths = append(paths, args[i])
		}
	}
	if len(paths) == 0 {
		return errors.New("ibx routing replay needs a recording file or folder")
	}
	s, err := replaySettings(settingsFile)
	if err != nil {
		return err
	}
	var disagreed func(routing.Record, routing.Decision)
	if show {
		disagreed = func(r routing.Record, d routing.Decision) {
			why := ""
			if d.Reason != "" {
				why = " (" + d.Reason + ")"
			}
			fmt.Printf("expected %s, got %s%s: %s\n", r.Expected, d.Action, why, r.Command)
		}
	}
	var total routing.Tally
	for _, p := range paths {
		err := filepath.WalkDir(p, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || (path != p && !strings.HasSuffix(path, ".jsonl")) {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			t, err := routing.Replay(f, s, disagreed)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			total.Add(t)
			return nil
		})
		if err != nil {
			return err
		}
	}
	printTally(total)
	return nil
}

func replaySettings(file string) (settings.Settings, error) {
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return settings.Settings{}, err
		}
		s, err := settings.Parse(data)
		if err != nil {
			return s, fmt.Errorf("%s: %w", file, err)
		}
		return s, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return settings.Settings{}, err
	}
	c, err := project.Find(wd)
	if err != nil {
		return settings.Settings{}, err
	}
	loaded, err := settings.Load(c, resolveDirs().Config)
	return loaded.Settings, err
}

func printTally(t routing.Tally) {
	fmt.Printf("records %d\n", t.Records)
	if t.Records == 0 {
		return
	}
	fmt.Printf("agreed %d (%.1f%%)\n", t.Agreed, 100*float64(t.Agreed)/float64(t.Records))
	pairs := make([]routing.Pair, 0, len(t.Pairs))
	for p := range t.Pairs {
		pairs = append(pairs, p)
	}
	slices.SortFunc(pairs, func(a, b routing.Pair) int {
		return strings.Compare(string(a.Expected)+" "+string(a.Got), string(b.Expected)+" "+string(b.Got))
	})
	fmt.Printf("\n%-9s %-9s %s\n", "expected", "got", "records")
	for _, p := range pairs {
		fmt.Printf("%-9s %-9s %d\n", p.Expected, p.Got, t.Pairs[p])
	}
}
