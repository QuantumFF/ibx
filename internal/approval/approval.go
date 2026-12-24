package approval

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/terminal"
)

type Request struct {
	ID      string
	Summary string
	Title   string
	File    string
	Detail  string
	Grant   func() error
	Also    []Choice
	After   func(*terminal.Prompt) error
	Machine string
}

type Choice struct {
	Answer string
	Means  string
	Grant  func() error
}

type Source func() ([]Request, error)

var ErrNoSuchAnswer = errors.New("that is not one of the answers this approval offers")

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
	b.WriteString("A person approves one with `ibx approve NAME` in an interactive terminal, or on the Approvals page of `ibx dashboard`.\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func (r Request) Choices() []Choice {
	return append([]Choice{{Answer: "y", Means: "yes", Grant: r.Grant}}, r.Also...)
}

func Give(r Request, answer string) error {
	for _, c := range r.Choices() {
		if c.Answer == answer {
			return c.Grant()
		}
	}
	return fmt.Errorf("%q: %w", answer, ErrNoSuchAnswer)
}

func Ask(r Request, in io.Reader, out io.Writer) (approved bool, err error) {
	p := terminal.NewPrompt(in, out)
	choices := r.Choices()
	question := "\nApprove? [y/N] "
	if len(r.Also) > 0 {
		var b strings.Builder
		answers := make([]string, len(choices))
		b.WriteString("\n")
		for i, c := range choices {
			answers[i] = c.Answer
			fmt.Fprintf(&b, "  %s  %s\n", c.Answer, c.Means)
		}
		fmt.Fprintf(&b, "  N  no, it still waits\nApprove? [%s/N] ", strings.Join(answers, "/"))
		question = b.String()
	}
	answer, err := p.Line(fmt.Sprintf("%s\n\n%s%s", r.Summary, r.Detail, question))
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer == "yes" {
		answer = "y"
	}
	if !slices.ContainsFunc(choices, func(c Choice) bool { return c.Answer == answer }) {
		return false, p.Say("Not approved; it still waits.")
	}
	if err := Give(r, answer); err != nil {
		return false, err
	}
	if err := p.Say("Approved."); err != nil {
		return true, err
	}
	if r.After != nil {
		return true, r.After(p)
	}
	return true, nil
}
