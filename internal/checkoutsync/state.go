package checkoutsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type MirrorState struct {
	Synced  bool
	Changed int
}

func StateOf(t Target) (MirrorState, error) {
	file := t.basePath()
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return MirrorState{}, nil
	}
	if err != nil {
		return MirrorState{}, err
	}
	var b base
	if err := json.Unmarshal(data, &b); err != nil {
		return MirrorState{}, fmt.Errorf("reading %s: %w", file, err)
	}
	list, err := listCheckout(t.Checkout.Root, t.Withheld)
	if err != nil {
		return MirrorState{}, err
	}
	state := MirrorState{Synced: true}
	listed := make(map[string]bool, len(list))
	for _, p := range list {
		if !t.WithheldAllowed && t.Withheld.Withholds(p) {
			continue
		}
		listed[p] = true
		cached, known := b.Files[p]
		v, _, err := senderVersion(filepath.Join(t.Checkout.Root, p), cached)
		if err != nil {
			return MirrorState{}, err
		}
		if !known || v != cached.Version {
			state.Changed++
		}
	}
	for p := range b.Files {
		if !listed[p] {
			state.Changed++
		}
	}
	return state, nil
}
