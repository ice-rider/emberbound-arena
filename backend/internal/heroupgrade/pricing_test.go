package heroupgrade

import (
	"encoding/json"
	"os"
	"testing"
)

func TestPricingMatchesVersionedContent(t *testing.T) {
	b, e := os.ReadFile("../../../content/progression/v1/progression.json")
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		ProgressionVersion      string
		StartingLevel, MaxLevel int
		StepCost                struct{ First, Increment int64 }
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	if v.ProgressionVersion != Version || v.StartingLevel != 1 || v.MaxLevel != Cap {
		t.Fatalf("versioned definition and runtime disagree: %+v", v)
	}
	for level := v.StartingLevel; level < v.MaxLevel; level++ {
		if got, want := price(level), v.StepCost.First+int64(level-1)*v.StepCost.Increment; got != want {
			t.Fatalf("L%d price %d, want %d", level, got, want)
		}
	}
}
