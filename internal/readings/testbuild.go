//go:build ibxtestreadings

package readings

const overridable = true

func ForMachine(stateDir string) Source {
	return NewOverride(NewSystem(), stateDir)
}
