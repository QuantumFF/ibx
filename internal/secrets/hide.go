package secrets

import (
	"maps"
	"slices"

	"github.com/QuantumFF/ibx/internal/replace"
)

func Hiding(values map[string]string) []replace.Pair {
	var pairs []replace.Pair
	for _, name := range slices.Sorted(maps.Keys(values)) {
		pairs = append(pairs, replace.Pair{Old: values[name], New: Hidden(name)})
	}
	return pairs
}

func Hidden(name string) string {
	return "[hidden Project Secret " + name + "]"
}

func Hide(text string, values map[string]string) string {
	return replace.String(text, Hiding(values)...)
}
