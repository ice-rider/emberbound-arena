package damage

import (
	"math"
	"math/big"
)

const (
	Basis             int64 = 10000
	MaxFactorBPS      int64 = 20000
	MaxCoefficientBPS int64 = 100000
	MaxStat           int64 = 1000000
	MaxHit            int64 = 160000000
	MaxGroups               = 32
	MaxStacks               = 4
	MaxFactors              = MaxGroups * MaxStacks
)

// fraction holds a positive denominator and nonnegative numerator. Large
// operands are private and immutable once published in a snapshot; arithmetic
// uses separate mutable scratch. Ordinary authored ratios remain uint64.
type fraction struct {
	n, d   uint64
	bn, bd *big.Int
}

func ratio(n, d uint64) fraction { return fraction{n: n, d: d} }

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// multiplySmall cross-cancels before checking each product; never returns a
// rounded or partially clipped factor. A false result requires exact fallback.
func multiplySmall(n, d, a, b uint64) (uint64, uint64, bool) {
	g := gcd(a, b)
	a, b = a/g, b/g
	g = gcd(n, b)
	n, b = n/g, b/g
	g = gcd(a, d)
	a, d = a/g, d/g
	if a != 0 && n > math.MaxUint64/a || d > math.MaxUint64/b {
		return 0, 0, false
	}
	return n * a, d * b, true
}

// stageProduct receives at most 128 validated factors; each factor <=20,000.
// Raw numerator <=1,829 bits, denominator <=1,701 bits. The eventual
// damage numerator/denominator across BOTH stages fit 1,866/1,728 bits.
// Cap only after the complete product, not after each multiplication.
func stageProduct(mods []Modifier) fraction {
	n, d := uint64(1), uint64(1)
	for i, m := range mods {
		if m.FactorBPS == 0 {
			return ratio(0, 1)
		}
		if nn, dd, ok := multiplySmall(n, d, uint64(m.FactorBPS), uint64(Basis)); ok {
			n, d = nn, dd
			continue
		}
		return largeStageProduct(n, d, mods[i:])
	}
	if n/d >= 4 {
		return ratio(4, 1)
	}
	return ratio(n, d)
}

// Separate the uncommon path so its potentially escaping big.Int values
// never allocate on the empty/ordinary small-product path.
func largeStageProduct(n, d uint64, mods []Modifier) fraction {
	var bn, bd, limb big.Int
	bn.SetUint64(n)
	bd.SetUint64(d)
	for _, m := range mods {
		if m.FactorBPS == 0 {
			return ratio(0, 1)
		}
		bn.Mul(&bn, limb.SetUint64(uint64(m.FactorBPS)))
		bd.Mul(&bd, limb.SetUint64(uint64(Basis)))
	}
	limb.Lsh(&bd, 2)
	if bn.Cmp(&limb) >= 0 {
		return ratio(4, 1)
	}
	// Once per large stage, not once per modifier.
	limb.GCD(nil, nil, &bn, &bd)
	bn.Quo(&bn, &limb)
	bd.Quo(&bd, &limb)
	if bn.IsUint64() && bd.IsUint64() {
		return ratio(bn.Uint64(), bd.Uint64())
	}
	return fraction{bn: &bn, bd: &bd}
}

func (f fraction) zero() bool { return f.bn == nil && f.n == 0 }

type arithmeticScratch struct {
	n, d, tmp, q big.Int
}

func (s *arithmeticScratch) multiply(f fraction) {
	if f.bn == nil {
		s.n.Mul(&s.n, s.tmp.SetUint64(f.n))
		s.d.Mul(&s.d, s.tmp.SetUint64(f.d))
		return
	}
	s.n.Mul(&s.n, f.bn)
	s.d.Mul(&s.d, f.bd)
}

func (s *arithmeticScratch) potential(attack, coefficient, mitigation int64, outgoing, incoming fraction) int64 {
	if outgoing.zero() || incoming.zero() {
		return 0
	}
	n, d := uint64(attack*coefficient), uint64(100*(100+mitigation))
	if outgoing.bn == nil && incoming.bn == nil {
		g := gcd(n, d)
		n, d = n/g, d/g
		if nn, dd, ok := multiplySmall(n, d, outgoing.n, outgoing.d); ok {
			if nn, dd, ok := multiplySmall(nn, dd, incoming.n, incoming.d); ok {
				return int64(nn / dd)
			}
		}
	}
	s.n.SetUint64(n)
	s.d.SetUint64(d)
	s.multiply(outgoing)
	s.multiply(incoming)
	// Sole rounding point. Bound is proven by stat/coeff and stage caps.
	return s.q.Quo(&s.n, &s.d).Int64()
}
