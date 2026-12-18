//go:build !ibxtestreadings

package readings

func ForMachine(string) Source {
	return NewSystem()
}
