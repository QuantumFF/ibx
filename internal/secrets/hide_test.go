package secrets_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/replace"
	"github.com/QuantumFF/ibx/internal/secrets"
)

func TestExactValuesAreHiddenWhereverTheWritesSplitThem(t *testing.T) {
	values := map[string]string{"DB_URL": "postgres://u:pw@db/app", "PW": "pw@db", "TOKEN": "tok-123"}
	input := "connect postgres://u:pw@db/app now\ntoken tok-123tok-123 and pw@db alone; tok-12 stays\n"
	want := "connect [hidden Project Secret DB_URL] now\ntoken [hidden Project Secret TOKEN][hidden Project Secret TOKEN] and [hidden Project Secret PW] alone; tok-12 stays\n"
	for _, size := range []int{1, 2, 5, 13, len(input)} {
		var out strings.Builder
		w := replace.NewWriter(&out, secrets.Hiding(values)...)
		for rest := input; rest != ""; {
			n := min(size, len(rest))
			if _, err := w.Write([]byte(rest[:n])); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("in writes of %d bytes the output is\n%q\nwant\n%q", size, out.String(), want)
		}
	}
}

func TestOutputWaitsOnlyForWhatMayBeASecret(t *testing.T) {
	var out strings.Builder
	w := replace.NewWriter(&out, secrets.Hiding(map[string]string{"TOKEN": "tok-123"})...)
	if _, err := w.Write([]byte("progress 10%\nusing to")); err != nil {
		t.Fatal(err)
	}
	if want := "progress 10%\nusing "; out.String() != want {
		t.Errorf("before the rest arrives the output is %q, want %q", out.String(), want)
	}
}

func TestAShorterSecretInsideAnUnfinishedLongerOneIsHiddenAtTheEnd(t *testing.T) {
	values := map[string]string{"LONG": "abc-and-more", "SHORT": "bc"}
	if got, want := secrets.Hide("xabc", values), "xa[hidden Project Secret SHORT]"; got != want {
		t.Errorf("Hide gave %q, want %q", got, want)
	}
}
