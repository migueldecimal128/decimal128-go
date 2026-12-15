// pow(x, y) = e^(y ln x) in fixed point, decimal128-c-libbid's method: ln x in 256-bit
// fixed point, times y, then e^u to 34 digits with an error below 2^-42 of a unit in
// the last place. That error decides the rounding of nearly every result. Ported from
// decimal128-c (core/src/D128PowFixedPoint.c), which ported it from decimal128-c-libbid
// 7180e91 (src/bid128_transcendental.c, d128bid_pow, from "|u| = |y ln x|" to
// expFixed).

package decimal128

import (
	"math"
	"math/bits"
)

// d128_powFixedPoint returns x^y for a finite x > 0 other than 1 and a finite nonzero
// y that is not an integer, with ok true, when the fixed-point value decides the
// rounding: then the result is correctly rounded. ok is false, with no result and no
// flags, when it does not: an exact result (which takes the preferred exponent), one
// within the error of half way between two decimal128 values, a result near or beyond
// the ends of the range, or |y ln x| below 10^-36. The caller computes those another
// way.
func d128_powFixedPoint(x, y d128, rounding round, ctxnull *context) (d128, bool) {
	cx, cy := d128_u128(x), d128_u128(y)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	yc := unsignedInt128{lo: uint64(cy.dw0), hi: uint64(cy.dw1)}
	q, yq := d128_qExp(x), d128_qExp(y)
	yneg := d128_signFlag(y)

	// |u| = |y ln x|. ln x is from 10^-34 to 14300 in size.
	ysci := yq + digitLen_u128(yc.lo, yc.hi) - 1
	var m [4]uint64
	shift := 192
	var lneg bool
	var unit unsignedInt128
	if q <= 0 && q >= -34 {
		unit = powerOfTen128(-q)
	}
	var d unsignedInt128
	if isBelow128(unit, c) {
		d = subtractUnsigned128(c, unit)
	} else {
		d = subtractUnsigned128(unit, c)
	}
	if isZeroUnsigned128(d) {
		return d128{}, false // x = 1
	}
	if isBelow128(d, unsignedInt128{lo: unit.lo>>16 | unit.hi<<48, hi: unit.hi >> 16}) {
		lneg = isBelow128(c, unit)
		shift = lnNear1(d, q, lneg, &m)
	} else {
		e := bitLengthUnsigned128(c) - 1
		// The fraction bits of c / 2^e, c's bits below its leading one, at the top of
		// v[1 ... 2].
		var v fixedPoint192
		if k := uint(128 - e); k < 128 { // k from 1 to 127
			if k >= 64 {
				v[2] = c.lo << (k - 64)
			} else {
				v[1] = c.lo << k
				v[2] = c.hi<<k | c.lo>>(64-k)
			}
		}
		addMultiple(&m, &const_FIXED_LN10, 2, q)
		addMultiple(&m, &const_FIXED_LN2, 0, e)
		lnCore(&v, &m)
		lneg = int64(m[3]) < 0
		if lneg {
			wordsNegate(m[:])
		}
	}
	neg := lneg != yneg
	size := 0.0
	if ysci > -50 && ysci < 50 {
		l := math.Ldexp(float64(m[3])*0x1p64+float64(m[2]), 128-shift)
		size = l * doubleOfUnsigned128(yc) * const_POWERS_OF_TEN_DOUBLE[yq+83]
	} else if ysci >= 50 {
		size = 1e9
	}
	// Beyond the range, or so close to 1 that the result is 1 nudged: the caller's.
	if size > 14300 || size < 1e-36 {
		return d128{}, false
	}

	// u with 256 fraction bits. The error of ln x is below 2^-189, or 2^-172 of it as ln
	// x is at least 2^-17, and u is below 2^14, so e^u is off by less than 2^-45 of a
	// unit in the last place.
	var p [7]uint64
	var w [11]uint64
	var o [5]uint64
	ycw := [2]uint64{yc.lo, yc.hi}
	p[0] = 0 // 64 more fraction bits
	wordsMultiply(p[1:], m[:], ycw[:])
	shift += 64
	if yq >= 0 {
		var t [4]uint64
		t[0], t[1], t[2], t[3] = pow10_4(yq)
		wordsMultiply(w[:], p[:], t[:])
	} else {
		j := (15 - yq) >> 4
		tens := [1]uint64{p10lo(16*j + yq)}
		wordsMultiply(w[:], p[:], tens[:])
		// The lowest word is 0, and the highest too: m yc < 2^240 2^113, and 10^15 more
		// fits.
		var s [7]uint64
		copy(s[:], w[1:8])
		shift -= 64
		wordsMultiply(w[:], s[:], const_FIXED_P10[j][:])
		shift += int(const_FIXED_P10_SHIFT[j])
	}
	wordsShiftRight(o[:], w[:], shift-256)

	z, aboveHalf, e10, ok := expFixed(&o, neg, 0, false, 42)
	if !ok {
		return d128{}, false
	}
	// The fraction after z is neither 0 nor a half (expFixed), so the residue is one of
	// the two.
	residue := const_RESIDUE_LT_HALF
	if aboveHalf {
		residue = const_RESIDUE_GT_HALF
	}
	coeff := fromLoHi_128_64x64(int64(z.lo), int64(z.hi))
	return finalize_128_ctxnull(false, e10, coeff, residue, rounding, ctxnull), true
}

// doubleOfUnsigned128 returns a as a float64, correctly rounded as C's (double)
// conversion of an unsigned __int128: the top 64 bits with a sticky bit for the rest
// round as the whole does, as they keep more than 53 + 2 bits.
func doubleOfUnsigned128(a unsignedInt128) float64 {
	if a.hi == 0 {
		return float64(a.lo)
	}
	s := uint(64 - bits.LeadingZeros64(a.hi)) // 1 to 64: the bits below the top 64
	top, rest := a.hi, a.lo
	if s != 64 {
		top = a.hi<<(64-s) | a.lo>>s
		rest = a.lo << (64 - s)
	}
	if rest != 0 {
		top |= 1
	}
	return math.Ldexp(float64(top), int(s))
}
