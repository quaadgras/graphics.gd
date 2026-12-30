//go:build !generate

package gd

import "math"

// WordOfBool returns b as the argument of [CallSetter].
func WordOfBool(b bool) (word uint64) {
	if b {
		word = 1
	}
	return word
}

// WordOfFloat returns f as the argument of [CallSetter].
func WordOfFloat(f float64) uint64 { return math.Float64bits(f) }
