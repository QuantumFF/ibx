//go:build ibxtestreadings

package readings

func ForMachine(stateDir string) Source {
	return NewOverride(NewSystem(), stateDir)
}
