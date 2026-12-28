package ledger

import (
	"errors"
	"math"
	"testing"
)

func TestNextBalanceBoundaries(t *testing.T) {
	for _, tc := range []struct {
		balance, delta, want int64
		err                  error
	}{
		{0, 1, 1, nil}, {1, -1, 0, nil}, {0, -1, 0, ErrInsufficient}, {math.MaxInt64, 1, 0, ErrOverflow},
		{math.MaxInt64, math.MinInt64, 0, ErrInsufficient}, {math.MaxInt64, -math.MaxInt64, 0, nil},
		{0, 0, 0, ErrInvalid}, {-1, 2, 0, ErrInvalid},
	} {
		got, err := NextBalance(tc.balance, tc.delta)
		if !errors.Is(err, tc.err) || got != tc.want {
			t.Errorf("%d + %d = %d, %v; want %d, %v", tc.balance, tc.delta, got, err, tc.want, tc.err)
		}
	}
}
