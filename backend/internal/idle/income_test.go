package idle

import "testing"

func TestClockBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		offset, coins, remainder, elapsed int64
	}{
		{"zero", 0, 0, 0, 0}, {"one", 1, 0, 120, 1}, {"first coin", 30, 1, 0, 30}, {"90 minutes", 5400, 180, 0, 5400},
		{"before cap", 35999, 1199, 3480, 35999}, {"cap", 36000, 1200, 0, 36000}, {"cap plus one", 36001, 1200, 0, 36000},
		{"rollback", -500, 0, 0, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			c := Cursor{At: 1000, Rate: 120}.Advance(1000+tc.offset, 36000)
			if c.Whole != tc.coins || c.Remainder != tc.remainder || c.Used != tc.elapsed || c.At != max(1000, 1000+tc.offset) {
				t.Fatal(c)
			}
		})
	}
}
func TestSplitCarryAndSaturation(t *testing.T) {
	c := Cursor{Rate: 120}.Raise(900, 132, 36000).Advance(3600, 36000)
	if c.Whole != 129 {
		t.Fatal(c)
	}
	c, n := Cursor{Rate: 120}.Advance(1, 36000).Collect()
	c = c.Advance(30, 36000)
	if n != 0 || c.Whole != 1 || c.Remainder != 0 {
		t.Fatal(c, n)
	}
	c = Cursor{Rate: 120}.Raise(36001, 252, 36000).Raise(36002, 132, 36000).Advance(40000, 36000)
	if c.Rate != 252 || c.Whole != 1200 || c.Used != 36000 {
		t.Fatal(c)
	}
	c, n = c.Collect()
	c = c.Advance(40000+3600, 36000)
	if n != 1200 || c.Whole != 252 || c.Used != 3600 {
		t.Fatal(c, n)
	}
}
