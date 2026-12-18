//go:build !ibxtestreadings

package readings

const overridable = false

func ForMachine(string) Source {
	return NewSystem()
}
