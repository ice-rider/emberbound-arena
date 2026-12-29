package effects

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

const rootPath = "../../../../../"

func file(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(rootPath + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	var x T
	if err := json.Unmarshal(file(t, "contracts/battle/v3/examples/"+name), &x); err != nil {
		t.Fatal(err)
	}
	return x
}
func pinnedRoster(t *testing.T) map[string]School {
	t.Helper()
	out := make(map[string]School)
	for _, name := range []string{"content/catalog/v1/roster.json", "content/acquisition/v1/pool.json", "content/catalog/wave2/v1/extension.json"} {
		var doc struct {
			Heroes, Recruits []struct {
				HeroID string
				School School
			}
		}
		if err := json.Unmarshal(file(t, name), &doc); err != nil {
			t.Fatal(err)
		}
		for _, h := range append(doc.Heroes, doc.Recruits...) {
			out[h.HeroID] = h.School
		}
	}
	if len(out) != 20 {
		t.Fatalf("unexpected roster size %d", len(out))
	}
	return out
}
func loadExample(t *testing.T) *Catalog {
	t.Helper()
	c, err := LoadCatalog(file(t, "contracts/battle/v3/examples/catalog.json"), pinnedRoster(t))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestAcceptedCatalogAndNegativeFixtures(t *testing.T) {
	raw := file(t, "contracts/battle/v3/examples/catalog.json")
	roster := pinnedRoster(t)
	if _, err := LoadCatalog(raw, roster); err != nil {
		t.Fatal(err)
	}
	type invalid struct {
		Case, Path string
		Value      any
	}
	for _, v := range fixture[[]invalid](t, "invalid-cases.json") {
		t.Run(v.Case, func(t *testing.T) {
			var obj any
			if err := json.Unmarshal(raw, &obj); err != nil {
				t.Fatal(err)
			}
			current := obj
			parts := strings.Split(strings.TrimPrefix(v.Path, "/"), "/")
			for i, p := range parts {
				last := i == len(parts)-1
				switch node := current.(type) {
				case map[string]any:
					if last {
						node[p] = v.Value
					} else {
						current = node[p]
					}
				case []any:
					n, err := strconv.Atoi(p)
					if err != nil {
						t.Fatal(err)
					}
					if last {
						node[n] = v.Value
					} else {
						current = node[n]
					}
				default:
					t.Fatal("invalid mutation path")
				}
			}
			b, err := json.Marshal(obj)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = LoadCatalog(b, roster); err == nil {
				t.Fatal("invalid catalogue accepted")
			}
		})
	}
	for _, bad := range []string{
		"{\"catalogVersion\":\"effects.v1\"," + string(raw[1:]),
		strings.Replace(string(raw), "\"factorBps\": 5000", "\"factorBps\": 5e3", 1),
		strings.Replace(string(raw), " \"dispellable\": true", " \"dispellable\": null", 1),
		string(raw) + "{}",
	} {
		if bad == string(raw) {
			t.Fatal("bad fixture mutation failed")
		}
		if _, err := LoadCatalog([]byte(bad), roster); err == nil {
			t.Fatal("malformed closed JSON accepted")
		}
	}
}
func TestGraphCycleAndDepthFailClosed(t *testing.T) {
	r := map[string]School{"hero": Kiln}
	var defs []Definition
	var bs []Binding
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("effect-%d", i)
		origin := "basic"
		if i > 0 {
			origin = fmt.Sprintf("effect-%d", i-1)
		}
		defs = append(defs, Definition{ID: id, Op: Damage, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000})
		bs = append(bs, Binding{ID: fmt.Sprintf("binding-%d", i), Owner: "hero", When: HPLoss, ListenTo: origin, Effect: id})
	}
	if _, err := compile(nil, defs[:4], bs[:4], r); err != nil {
		t.Fatal(err)
	}
	if _, err := compile(nil, defs, bs, r); err == nil || !strings.Contains(err.Error(), "deep") {
		t.Fatalf("deep graph accepted: %v", err)
	}
	bs[0].ListenTo = defs[3].ID
	if _, err := compile(nil, defs[:4], bs[:4], r); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle accepted: %v", err)
	}
}
