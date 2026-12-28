package progression

import (
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
)

func TestScaleFromBaseOnce(t *testing.T) {
	base := battle.Stats{HP: 1050, Attack: 100, Defense: 25, Resistance: 50, IntervalTicks: 14, RangeBands: 2}
	for _, tc := range []struct{ l, h, a, d, r int }{{1, 1050, 100, 25, 50}, {2, 1145, 107, 27, 53}, {10, 1901, 159, 39, 77}} {
		got, e := Scale(base, tc.l)
		if e != nil || got.HP != tc.h || got.Attack != tc.a || got.Defense != tc.d || got.Resistance != tc.r || got.IntervalTicks != 14 || got.RangeBands != 2 {
			t.Fatalf("level %d: %+v %v", tc.l, got, e)
		}
	}
	for _, bad := range []int{0, 11} {
		if _, e := Scale(base, bad); e == nil {
			t.Fatal(bad)
		}
	}
}
