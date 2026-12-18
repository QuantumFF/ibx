package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/runlog"
)

const logUsage = "usage: ibx log [--json] [--checkout DIR] [--since WHEN] [--until WHEN] [-n COUNT]; WHEN is a duration ago such as 2h, a date such as 2026-12-18, or a time such as 2026-12-18T14:00"

func showLog(args []string) error {
	flags := flag.NewFlagSet("log", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	checkout := flags.String("checkout", "", "")
	since := flags.String("since", "", "")
	until := flags.String("until", "", "")
	limit := flags.Int("n", 20, "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 || *limit < 0 {
		return errors.New(logUsage)
	}
	now := time.Now()
	filter := runlog.Filter{Limit: *limit}
	var err error
	if filter.Since, err = parseWhen(*since, now); err != nil {
		return err
	}
	if filter.Until, err = parseWhen(*until, now); err != nil {
		return err
	}
	if *checkout != "" {
		if filter.Checkout, err = checkoutRoot(*checkout); err != nil {
			return err
		}
	}
	entries, err := runlog.Read(resolveDirs().State, filter)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(os.Stdout, entries)
	}
	return printTable(os.Stdout, entries)
}

func parseWhen(text string, now time.Time) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(text); err == nil {
		return now.Add(-d), nil
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a time; %s", text, logUsage)
}

func checkoutRoot(dir string) (string, error) {
	c, err := project.Find(dir)
	if err == nil {
		return c.Root, nil
	}
	if !errors.Is(err, project.ErrNotACheckout) && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return filepath.Abs(dir)
}

func printJSON(w io.Writer, entries []runlog.Entry) error {
	enc := json.NewEncoder(w)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return nil
}

func printTable(w io.Writer, entries []runlog.Entry) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "START\tTOOK\tEXIT\tWHERE\tAGENT\tCOMMAND")
	for _, e := range entries {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			e.Start.Local().Format("2006-01-02 15:04:05"),
			e.Duration().Round(100*time.Millisecond),
			exitText(e),
			where(e),
			orDash(e.Agent),
			oneLine(e.Command))
		if e.Reason != "" {
			_, _ = fmt.Fprintf(tw, "\t\t\t\t\twhy: %s\n", e.Reason)
		}
		if e.Error != "" {
			_, _ = fmt.Fprintf(tw, "\t\t\t\t\tibx: %s\n", oneLine(e.Error))
		}
	}
	return tw.Flush()
}

func exitText(e runlog.Entry) string {
	if e.ExitCode == nil {
		return "-"
	}
	return strconv.Itoa(*e.ExitCode)
}

func where(e runlog.Entry) string {
	if e.Kind == runlog.KindLocal {
		return "here"
	}
	return orDash(e.Machine)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
