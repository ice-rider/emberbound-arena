package battle

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Random is the deterministic, non-cryptographic SplitMix64 game stream.
// Never use it to create a secret or to select the server-side input seed.
type Random struct{ state uint64 }

func parseSeed(text string) (Random, error) {
	if len(text) != 16 || strings.ToLower(text) != text {
		return Random{}, errors.New("battle: expected a 16-digit lowercase hex seed")
	}
	value, err := strconv.ParseUint(text, 16, 64)
	if err != nil {
		return Random{}, fmt.Errorf("battle: invalid seed: %w", err)
	}
	return Random{state: value}, nil
}

// Next advances once; arithmetic wraps modulo 2^64 as defined for Go uint64.
func (r *Random) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
