package routing

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"

	"github.com/QuantumFF/ibx/internal/settings"
)

type Record struct {
	Command  string `json:"command"`
	Expected Action `json:"expected"`
}

type Pair struct {
	Expected Action
	Got      Action
}

type Tally struct {
	Records int
	Agreed  int
	Pairs   map[Pair]int
}

func Replay(r io.Reader, s settings.Settings, disagreed func(Record, Decision)) (Tally, error) {
	records, err := readRecording(r)
	if err != nil {
		return Tally{}, err
	}
	t := Tally{Pairs: map[Pair]int{}}
	for _, rec := range records {
		d := Decide(rec.Command, s, Place{})
		t.Records++
		t.Pairs[Pair{Expected: rec.Expected, Got: d.Action}]++
		if d.Action == rec.Expected {
			t.Agreed++
		} else if disagreed != nil {
			disagreed(rec, d)
		}
	}
	return t, nil
}

func (t *Tally) Add(other Tally) {
	if t.Pairs == nil {
		t.Pairs = map[Pair]int{}
	}
	t.Records += other.Records
	t.Agreed += other.Agreed
	for p, n := range other.Pairs {
		t.Pairs[p] += n
	}
}

type recordedLine struct {
	Command  *string `json:"command"`
	Expected Action  `json:"expected"`

	Type    string `json:"type"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Attachment struct {
		Type      string `json:"type"`
		ToolUseID string `json:"toolUseID"`
		Content   any    `json:"content"`
	} `json:"attachment"`
}

type toolUse struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		Command string `json:"command"`
	} `json:"input"`
}

const (
	bashVersionSent    = "through `ibx`"
	bashVersionAdvised = "This whole command ran on this machine"
)

func readRecording(r io.Reader) ([]Record, error) {
	var records []Record
	var uses []toolUse
	hookSaid := map[string]Action{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		var line recordedLine
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		switch {
		case line.Command != nil:
			records = append(records, Record{Command: *line.Command, Expected: line.Expected})
		case line.Type == "assistant":
			var blocks []toolUse
			if json.Unmarshal(line.Message.Content, &blocks) == nil {
				for _, b := range blocks {
					if b.Type == "tool_use" && b.Name == "Bash" {
						uses = append(uses, b)
					}
				}
			}
		case line.Type == "attachment" && line.Attachment.Type == "hook_additional_context":
			text, _ := json.Marshal(line.Attachment.Content)
			switch {
			case strings.Contains(string(text), bashVersionSent):
				hookSaid[line.Attachment.ToolUseID] = Send
			case strings.Contains(string(text), bashVersionAdvised):
				hookSaid[line.Attachment.ToolUseID] = KeepLocalWithAdvice
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(hookSaid) == 0 {
		return records, nil
	}
	for _, u := range uses {
		expected, ok := hookSaid[u.ID]
		if !ok {
			expected = KeepLocal
		}
		records = append(records, Record{Command: u.Input.Command, Expected: expected})
	}
	return records, nil
}
