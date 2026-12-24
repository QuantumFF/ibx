package machine

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/settings"
)

func Env(d dirs.Dirs, name string, text *string, programs []string) (helper.RunEnv, error) {
	m, err := inPool(d, name)
	if err != nil {
		return helper.RunEnv{}, err
	}
	path, err := helper.Install(m, d.Helpers)
	if err == nil {
		var env helper.RunEnv
		env, err = helper.Helper{Machine: m, Path: path, State: d.Machine}.Env(text, programs)
		if err == nil {
			return env, nil
		}
	}
	var unreachable *remote.UnreachableError
	if errors.As(err, &unreachable) {
		return helper.RunEnv{}, fmt.Errorf("the Machine %s is offline, and its Run Environment lives on it, so ibx can't read or change it until it is back: %w", name, err)
	}
	return helper.RunEnv{}, err
}

func HeavyPrograms(d dirs.Dirs, wd string) []string {
	var checkouts []project.Checkout
	if c, err := project.Find(wd); err == nil {
		checkouts = append(checkouts, c)
	}
	if projects, err := known.Projects(d.State); err == nil {
		for _, p := range projects {
			checkouts = append(checkouts, p.Checkouts...)
		}
	}
	var programs []string
	for _, c := range checkouts {
		loaded, err := settings.Load(c, d.Config)
		if err != nil {
			continue
		}
		programs = append(programs, loaded.Settings.HeavyPrograms()...)
	}
	slices.Sort(programs)
	return slices.Compact(programs)
}

func MissingWarning(name string, missing []string) string {
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("a Run on %s can't find %s, which a Project's heavy commands start; `ibx machine env %[1]s` shows the Run Environment there, and `ibx machine env set %[1]s < FILE` saves one that puts them on the PATH", name, strings.Join(missing, ", "))
}
