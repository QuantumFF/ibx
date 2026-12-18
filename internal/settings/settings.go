package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/QuantumFF/ibx/internal/project"
)

const ProjectFileName = "ibx.toml"

type Settings struct {
	Returned  []string           `toml:"returned"`
	Withheld  []string           `toml:"withheld"`
	OS        string             `toml:"os"`
	Arch      string             `toml:"arch"`
	Memory    Memory             `toml:"memory"`
	WaitLimit WaitLimit          `toml:"wait_limit"`
	Commands  map[string]Command `toml:"commands"`
	Setup     Setup              `toml:"setup"`
}

type Setup struct {
	Script   string   `toml:"script"`
	ReplayOn []string `toml:"replay_on"`
	Shared   []string `toml:"shared"`
}

type Command struct {
	Heavy      bool     `toml:"heavy"`
	Short      bool     `toml:"short"`
	Repeatable bool     `toml:"repeatable"`
	Withheld   []string `toml:"withheld"`
	Secrets    []string `toml:"secrets"`
}

type Source string

const (
	FromProject  Source = "project"
	FromPersonal Source = "personal"
)

type File struct {
	Source Source
	Path   string
	Found  bool
}

type Value struct {
	Key    string
	Value  string
	Source Source
}

type Loaded struct {
	Settings Settings
	Files    []File
	Values   []Value
}

func PersonalFile(configDir string, c project.Checkout) string {
	return filepath.Join(configDir, "projects", c.ProjectID+".toml")
}

func Load(c project.Checkout, configDir string) (Loaded, error) {
	files := []File{
		{Source: FromProject, Path: ProjectFile(c)},
		{Source: FromPersonal, Path: PersonalFile(configDir, c)},
	}
	merged := map[string]any{}
	sources := map[string]Source{}
	for i := range files {
		layer, found, err := read(files[i].Path)
		if err != nil {
			return Loaded{}, fmt.Errorf("%s: %w", files[i].Path, err)
		}
		files[i].Found = found
		merge(merged, layer, files[i].Source, nil, sources)
	}

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(merged); err != nil {
		return Loaded{}, err
	}
	var s Settings
	if _, err := toml.Decode(buf.String(), &s); err != nil {
		return Loaded{}, err
	}
	values, err := flatten(merged, nil, sources)
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{Settings: s, Files: files, Values: values}, nil
}

func read(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var s Settings
	if err := decodeLayer(data, &s); err != nil {
		return nil, true, err
	}
	layer := map[string]any{}
	if _, err := toml.Decode(string(data), &layer); err != nil {
		return nil, true, tidy(err)
	}
	return layer, true, nil
}

func decodeLayer(data []byte, s *Settings) error {
	md, err := toml.Decode(string(data), s)
	if err != nil {
		return tidy(err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("unknown setting %s", unknown[0])
	}
	return s.validate()
}

func tidy(err error) error {
	var parse toml.ParseError
	if errors.As(err, &parse) {
		return fmt.Errorf("line %d: %s", parse.Position.Line, parse.Message)
	}
	return errors.New(strings.TrimPrefix(err.Error(), "toml: "))
}

func merge(into, from map[string]any, source Source, prefix toml.Key, sources map[string]Source) {
	for name, value := range from {
		key := append(slices.Clone(prefix), name)
		table, isTable := value.(map[string]any)
		existing, hasTable := into[name].(map[string]any)
		switch {
		case isTable && hasTable:
			merge(existing, table, source, key, sources)
		case isTable:
			fresh := map[string]any{}
			into[name] = fresh
			merge(fresh, table, source, key, sources)
		default:
			into[name] = value
			sources[key.String()] = source
		}
	}
}

func flatten(m map[string]any, prefix toml.Key, sources map[string]Source) ([]Value, error) {
	var values []Value
	for _, name := range slices.Sorted(maps.Keys(m)) {
		key := append(slices.Clone(prefix), name)
		if table, ok := m[name].(map[string]any); ok {
			nested, err := flatten(table, key, sources)
			if err != nil {
				return nil, err
			}
			values = append(values, nested...)
			continue
		}
		var buf bytes.Buffer
		if err := toml.NewEncoder(&buf).Encode(map[string]any{"v": m[name]}); err != nil {
			return nil, err
		}
		text := strings.TrimSuffix(strings.TrimPrefix(buf.String(), "v = "), "\n")
		values = append(values, Value{Key: key.String(), Value: text, Source: sources[key.String()]})
	}
	return values, nil
}

func Parse(data []byte) (Settings, error) {
	var s Settings
	err := decodeLayer(data, &s)
	return s, err
}
