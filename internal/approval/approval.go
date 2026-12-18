package approval

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Request struct {
	ID      string
	Summary string
	Detail  string
	Grant   func() error
}

type Source func() ([]Request, error)

var ErrNotWaiting = errors.New("nothing waits for approval under that name; list what waits with: ibx approvals")

func Waiting(sources ...Source) ([]Request, error) {
	var all []Request
	for _, source := range sources {
		requests, err := source()
		if err != nil {
			return nil, err
		}
		all = append(all, requests...)
	}
	return all, nil
}

func Find(requests []Request, id string) (Request, error) {
	for _, r := range requests {
		if r.ID == id {
			return r, nil
		}
	}
	return Request{}, fmt.Errorf("%s: %w", id, ErrNotWaiting)
}

func List(w io.Writer, requests []Request) error {
	if len(requests) == 0 {
		_, err := fmt.Fprintln(w, "Nothing waits for approval.")
		return err
	}
	var b strings.Builder
	b.WriteString("Waiting for approval:\n")
	for _, r := range requests {
		fmt.Fprintf(&b, "  %s  %s\n", r.ID, r.Summary)
	}
	b.WriteString("A person approves one in an interactive terminal with: ibx approve NAME\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func Ask(r Request, in io.Reader, out io.Writer) (approved bool, err error) {
	if _, err := fmt.Fprintf(out, "%s\n\n%s\nApprove? [y/N] ", r.Summary, r.Detail); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		if err := r.Grant(); err != nil {
			return false, err
		}
		_, err = fmt.Fprintln(out, "Approved.")
		return true, err
	}
	_, err = fmt.Fprintln(out, "Not approved; it still waits.")
	return false, err
}
