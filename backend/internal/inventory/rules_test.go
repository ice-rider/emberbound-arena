package inventory

import (
	"os"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	f, e := os.Open("../../../content/equipment/v1/equipment.json")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = f.Close() }()
	r, e := Parse(f)
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range []struct {
		id, slot, role string
		rank           int
		ok             bool
	}{{"cadence-reed", "grip", "finisher", 0, true}, {"ballast-loop", "grip", "mender", 0, false}, {"braced-loop", "grip", "row-warden", 0, true}, {"tide-lining", "grip", "piercer", 0, false}, {"silt-imprint", "seal", "battery", 0, false}, {"silt-imprint", "seal", "rear-mender", 1, true}, {"split-imprint", "seal", "line-breaker", 1, false}, {"split-imprint", "seal", "line-breaker", 2, true}, {"cadence-reed", "grip", "unknown", 2, false}} {
		if r.Compatible(c.id, c.slot, c.role, c.rank) != c.ok {
			t.Fatal(c)
		}
	}
	if _, e = Parse(strings.NewReader("{}")); e == nil {
		t.Fatal("unreviewed rules accepted")
	}
}
