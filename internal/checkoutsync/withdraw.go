package checkoutsync

import (
	"fmt"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/remote"
)

func Withdraw(store permission.Store, state, helpers, projectID, machine string) ([]Removed, error) {
	if err := store.Withdraw(projectID, machine); err != nil {
		return nil, err
	}
	m := remote.Machine{Name: machine}
	path, err := helper.Install(m, helpers)
	if err != nil {
		return nil, fmt.Errorf("withdrew the permission, but the copied Withheld Files stay on %s until it can be reached: %w", machine, err)
	}
	removed, err := RemoveWithheld(state, m, path, projectID)
	if err != nil {
		return removed, fmt.Errorf("withdrew the permission, but some copied Withheld Files may stay on %s: %w", machine, err)
	}
	return removed, nil
}
