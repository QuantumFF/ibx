package jsonfile

import (
	"encoding/json"
	"fmt"
	"slices"
)

func (o Object) hooks() (Object, error) {
	var hooks Object
	if raw, ok := o.Get("hooks"); ok {
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return nil, fmt.Errorf("hooks isn't an object: %w", err)
		}
	}
	return hooks, nil
}

func (o Object) HookGroups(event string) ([]json.RawMessage, error) {
	hooks, err := o.hooks()
	if err != nil {
		return nil, err
	}
	var groups []json.RawMessage
	if raw, ok := hooks.Get(event); ok {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, fmt.Errorf("hooks.%s isn't a list: %w", event, err)
		}
	}
	return groups, nil
}

func (o *Object) SetHookGroups(event string, groups []json.RawMessage) error {
	hooks, err := o.hooks()
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		hooks.Delete(event)
	} else {
		hooks.Set(event, Array(groups))
	}
	if len(hooks) == 0 {
		o.Delete("hooks")
		return nil
	}
	raw, err := hooks.Raw()
	if err != nil {
		return err
	}
	o.Set("hooks", raw)
	return nil
}

func Handlers(group json.RawMessage) (Object, []json.RawMessage, bool) {
	var g Object
	if json.Unmarshal(group, &g) != nil {
		return nil, nil, false
	}
	raw, ok := g.Get("hooks")
	var handlers []json.RawMessage
	if !ok || json.Unmarshal(raw, &handlers) != nil {
		return nil, nil, false
	}
	return g, handlers, true
}

func WithoutHandlers(groups []json.RawMessage, drop func(json.RawMessage) bool) ([]json.RawMessage, error) {
	kept := make([]json.RawMessage, 0, len(groups))
	for _, raw := range groups {
		g, handlers, ok := Handlers(raw)
		if !ok {
			kept = append(kept, raw)
			continue
		}
		others := slices.DeleteFunc(slices.Clone(handlers), drop)
		switch {
		case len(others) == len(handlers):
			kept = append(kept, raw)
		case len(others) > 0:
			g.Set("hooks", Array(others))
			changed, err := g.Raw()
			if err != nil {
				return nil, err
			}
			kept = append(kept, changed)
		}
	}
	return kept, nil
}
