package damage

import (
	"fmt"
	"testing"
)

func BenchmarkArithmetic(b *testing.B) {
	for _, n := range []int{0, 2, 8, 128} {
		b.Run(fmt.Sprintf("factors-%d", n), func(b *testing.B) {
			mods := make([]Modifier, n)
			for i := range mods {
				mods[i].FactorBPS = 9999
			}
			b.Run("stage", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					_ = stageProduct(mods)
				}
			})
			f := stageProduct(mods)
			var scratch arithmeticScratch
			b.Run("cached-hit", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					_ = scratch.potential(1234, 13131, 29, f, ratio(1, 1))
				}
			})
		})
	}
}

func BenchmarkResolveBatch(b *testing.B) {
	for _, n := range []int{10, 64, 256} {
		b.Run(fmt.Sprintf("hits-%d", n), func(b *testing.B) {
			a, d := fighter(Attacker, 1), fighter(Defender, 1)
			in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}, Groups: []Group{{"ward", Incoming, Replace, 1}, {"weak", Outgoing, Replace, 1}},
				Modifiers: []Modifier{mod(d, d, "ward", "ward", 5000, 50, 1, 1), mod(d, a, "weak", "weak", 5000, 50, 1, 2)}, Shields: []Shield{guard(d, d, "guard", 100, 50, 1, 10, 1)}}
			s := snapshot(b, in)
			hits := make([]DamageIntent, n)
			for i := range hits {
				hits[i] = hit(a, d, 10000, 8, uint32(i+1))
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = resolve(b, s, hits, nil)
			}
		})
	}
}
