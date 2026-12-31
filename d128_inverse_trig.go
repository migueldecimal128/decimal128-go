// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// IEEE 754-2019 Section 9.2 asin, acos, atan and atan2 in radians, and asinPi, acosPi,
// atanPi and atan2Pi in half-revolutions, correctly rounded in every rounding direction.
// Table 9.1's domains (asin, acos, asinPi, acosPi of |x| > 1 are invalid) and 9.2.1's
// special values; the exact results take the preferred exponent 0 (9.2.2). Only zeros and
// the half-revolution forms at their rational points are exact: asinPi(+-1) = +-1/2,
// acosPi(0) = 1/2, acosPi(-1) = 1, acosPi(1) = acos(1) = +0, atanPi(+-1) = +-1/4,
// atanPi(+-inf) = +-1/2, atan2Pi(y, x) at |y| = |x| (+-1/4, +-3/4), and 9.2.1's constants
// of atan2Pi. atan2(y, x) and atan2Pi(y, x) take y first.
//
// Ported from decimal128-c (core/src/D128InverseTrig.c), after decimal128-c-libbid 648b420
// (src/bid128_trig.c, arc, atan, atan2) for the special values and the tiny arguments,
// with the half-revolution forms added: the angle of a point, in fixed point
// (fixed_point_trig.go) or, when its error bound does not decide the rounding, in the
// base-2 float kernel (base2_float_kernel.go). Tiny arguments: asin x = x + x^3/6 +
// ... is x nudged away from zero, atan x = x - x^3/3 + ... toward it; a tiny y/x makes
// atan2 a nudge of y/x, of pi or of pi/2.

package decimal128

import "math/bits"

// arcExact (C's arcExact in D128InverseTrig.c) returns v times 10^q, an exact result: 1/4,
// 1/2, 3/4 or 1 (25, -2; 5, -1; 75, -2; 1, 0).
func arcExact(neg bool, v int64, q int, ctxnull *context) d128 {
	if neg {
		v = -v
	}
	return d128_fromInt64QExp_ctxnull(v, q, ctxnull)
}

// arcConstant (C's arcConstant) returns a constant c 10^q given by its first 34 digits and
// whether the rest is above a half: nudged (by less than a tenth of a unit) by a term too
// small to cross a half, rounded.
func arcConstant(neg bool, c unsignedInt128, q int, aboveHalf bool, rounding round, ctxnull *context) d128 {
	if aboveHalf {
		return fixedNudge(neg, addUnsigned128(c, unsignedInt128{lo: 1}), q, false, rounding, ctxnull)
	}
	return fixedNudge(neg, c, q, true, rounding, ctxnull)
}

// arcHalfPi (C's arcHalfPi).
func arcHalfPi(neg bool, rounding round, ctxnull *context) d128 {
	return arcConstant(neg, const_TRIG_DEC_PI_OVER_2_C, -33, const_TRIG_DEC_PI_OVER_2_ABOVE_HALF, rounding, ctxnull)
}

// arcFullPi (C's arcFullPi).
func arcFullPi(neg bool, rounding round, ctxnull *context) d128 {
	return arcConstant(neg, const_TRIG_DEC_PI_C, -33, const_TRIG_DEC_PI_ABOVE_HALF, rounding, ctxnull)
}

// times10 returns a * 10 + d, below 2^128.
func times10(a unsignedInt128, d uint64) unsignedInt128 {
	hi, lo := bits.Mul64(a.lo, 10)
	hi += a.hi * 10
	var c uint64
	lo, c = bits.Add64(lo, d, 0)
	return unsignedInt128{lo: lo, hi: hi + c}
}

// arcQuotient (C's arcQuotient) returns y/x = yc 10^yq / (xc 10^xq) as z 10^e, z of 36 digits
// (35 if it is 10^35 less 1), and whether the quotient is exact (no remainder). Long
// division, digit by digit.
func arcQuotient(yc unsignedInt128, yq int, xc unsignedInt128, xq int) (z unsignedInt128, e int, exact bool) {
	var digits [34]uint64
	ny := 0
	for t := yc; !isZeroUnsigned128(t); ny++ {
		var r uint64
		t, r = divPow10_q128r64_128(t, 1)
		digits[ny] = r
	}
	var r unsignedInt128
	limit := powerOfTen128(35)
	e = yq - xq
	for i := ny - 1; ; i-- {
		var d uint64
		if i >= 0 {
			d = digits[i]
		} else if !isBelow128(z, limit) {
			break
		} else {
			e--
		}
		r = times10(r, d) // below 10 xc, under 2^117
		var qd uint64
		for !isBelow128(r, xc) {
			r = subtractUnsigned128(r, xc)
			qd++
		}
		z = times10(z, qd)
	}
	return z, e, isZeroUnsigned128(r)
}

// arcQuotientRounded (C's arcQuotientRounded) returns z 10^e, a little more (when !exact: z
// is y/x cut short) or a little less (exact: z less 1 and above a half), rounded.
func arcQuotientRounded(neg bool, z unsignedInt128, e int, exact bool, rounding round, ctxnull *context) d128 {
	residue := const_RESIDUE_LT_HALF
	if exact {
		z = subtractUnsigned128(z, unsignedInt128{lo: 1})
		residue = const_RESIDUE_GT_HALF
	}
	coeff := fromLoHi_128_64x64(int64(z.lo), int64(z.hi))
	return finalize_128_ctxnull(neg, e, coeff, residue, rounding, ctxnull)
}

// inverseTrigImpl (C's inverseTrigImpl) returns the angle of the point ((-1)^left xc 10^xq, yc 10^yq), both
// nonzero and finite, with the sign neg, in radians or, if pi, in half-revolutions; not an
// exact result.
func inverseTrigImpl(pi, neg, left bool, yc unsignedInt128, yq int, xc unsignedInt128, xq int, rounding round, ctxnull *context) d128 {
	ny, nx := digitLen_u128(yc.lo, yc.hi), digitLen_u128(xc.lo, xc.hi)
	delta := (yq + ny) - (xq + nx) // y/x in (10^(delta - 1), 10^(delta + 1))
	if delta >= 40 {               // pi/2 less (or, left, more) x/y, below 10^-39
		if pi {
			return fixedNudge(neg, unsignedInt128{lo: 5}, -1, left, rounding, ctxnull)
		}
		return arcHalfPi(neg, rounding, ctxnull)
	}
	if delta <= -40 { // y/x below 10^-39
		if left { // pi less it
			if pi {
				return fixedNudge(neg, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull)
			}
			return arcFullPi(neg, rounding, ctxnull)
		}
		if !pi { // y/x less a relative 10^-78 at most: 36 digits leave it on the same side of each half
			z, e, exact := arcQuotient(yc, yq, xc, xq)
			return arcQuotientRounded(neg, z, e, exact, rounding, ctxnull)
		}
		// (y/x)/pi, its series' second term below 10^-78 of the first: y/x moved to 10^-40,
		// and the power of ten after
		q := -40 - ny + nx
		e10 := (yq - xq) - q
		if r, ok := fixedPointAngle(true, neg, false, yc, xc, q, e10, rounding, ctxnull); ok {
			return r
		}
		return base2FloatAngle(const_ARC_FUNCTION_ATAN2, true, neg, false, yc, yq, xc, xq, rounding, ctxnull)
	}
	if r, ok := fixedPointAngle(pi, neg, left, yc, xc, yq-xq, 0, rounding, ctxnull); ok {
		return r
	}
	if !pi && !left && delta <= -3 {
		if r, ok := fixedPointArcNearZero(false, neg, yc, xc, yq-xq, rounding, ctxnull); ok {
			return r
		}
	}
	if !pi && !left && delta <= -19 {
		// A y/x below 10^-18 that is exact in 36 digits leaves atan(y/x) = y/x (1 - (y/x)^2/3
		// + ...) too near it for the fixed-point bound; it is y/x nudged down.
		if z, e, exact := arcQuotient(yc, yq, xc, xq); exact {
			return arcQuotientRounded(neg, z, e, true, rounding, ctxnull)
		}
	}
	return base2FloatAngle(const_ARC_FUNCTION_ATAN2, pi, neg, left, yc, yq, xc, xq, rounding, ctxnull)
}

// arcTangent (C's arcTangent) returns atan or atanPi of x.
func arcTangent(pi bool, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := arcTangent(pi, x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNaN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	neg := d128_signFlag(x)
	if d128_isInfinite(x) { // 9.2.1
		if pi {
			return arcExact(neg, 5, -1, ctxnull)
		}
		return arcHalfPi(neg, rounding, ctxnull)
	}
	if d128_isZero(x) {
		return d128_zero(neg, 0)
	}
	cx := d128_u128(x)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	q, n := d128_qExp(x), digitLen_u128(uint64(cx.dw0), uint64(cx.dw1))
	if pi && q+n == 1 && q <= 0 && c == powerOfTen128(n-1) {
		return arcExact(neg, 25, -2, ctxnull) // atanPi(+-1)
	}
	if !pi && q+n <= -20 { // x - x^3/3
		return fixedNudge(neg, c, q, false, rounding, ctxnull)
	}
	return inverseTrigImpl(pi, neg, false, c, q, unsignedInt128{lo: 1}, 0, rounding, ctxnull)
}

// arcSineCosine (C's arcSineCosine) returns asin, acos or their half-revolution forms of x.
func arcSineCosine(acos, pi bool, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := arcSineCosine(acos, pi, x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNaN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	if d128_isInfinite(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
	}
	neg := d128_signFlag(x)
	if d128_isZero(x) {
		if !acos {
			return d128_zero(neg, 0)
		}
		if pi {
			return arcExact(false, 5, -1, ctxnull)
		}
		return arcHalfPi(false, rounding, ctxnull)
	}
	cx := d128_u128(x)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	q, n := d128_qExp(x), digitLen_u128(uint64(cx.dw0), uint64(cx.dw1))
	sci := q + n
	if sci >= 1 { // |x| at least 1
		if sci > 1 || q > 0 || isBelow128(powerOfTen128(n-1), c) {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
		}
		if !acos { // +-1
			if pi {
				return arcExact(neg, 5, -1, ctxnull)
			}
			return arcHalfPi(neg, rounding, ctxnull)
		}
		if !neg {
			return d128_zero(false, 0) // 9.2.1
		}
		if pi {
			return arcExact(false, 1, 0, ctxnull)
		}
		return arcFullPi(false, rounding, ctxnull)
	}
	if acos {
		if sci <= -36 { // pi/2 less x, x below a thousandth of a unit of pi/2's last digit
			if pi {
				return fixedNudge(false, unsignedInt128{lo: 5}, -1, neg, rounding, ctxnull)
			}
			return arcHalfPi(false, rounding, ctxnull)
		}
	} else if !pi && sci <= -20 {
		return fixedNudge(neg, c, q, true, rounding, ctxnull) // x + x^3/6
	} else if pi && sci <= -40 { // x / pi: as atanPi, the terms in x^3 below 10^-78 of it
		qs := -40 - n
		e10 := q - qs
		if r, ok := fixedPointAngle(true, neg, false, c, unsignedInt128{lo: 1}, qs, e10, rounding, ctxnull); ok {
			return r
		}
		return base2FloatAngle(const_ARC_FUNCTION_ASIN, true, neg, false, c, q, unsignedInt128{}, 0, rounding, ctxnull)
	}
	if r, ok := fixedPointArcSinCos(acos, pi, neg, c, q, rounding, ctxnull); ok {
		return r
	}
	if !acos && !pi && sci <= -3 {
		if r, ok := fixedPointArcNearZero(true, neg, c, unsignedInt128{lo: 1}, q, rounding, ctxnull); ok {
			return r
		}
	}
	if acos {
		return base2FloatAngle(const_ARC_FUNCTION_ACOS, pi, false, neg, unsignedInt128{}, 0, c, q, rounding, ctxnull)
	}
	return base2FloatAngle(const_ARC_FUNCTION_ASIN, pi, neg, false, c, q, unsignedInt128{}, 0, rounding, ctxnull)
}

// scaleTen (C's scaleTen) returns c 10^k, below 10^34.
func scaleTen(c unsignedInt128, k int) unsignedInt128 {
	for ; k > 0; k -= 19 {
		t := p10lo(min(k, 19))
		hi, lo := bits.Mul64(c.lo, t)
		c = unsignedInt128{lo: lo, hi: hi + c.hi*t}
	}
	return c
}

// arcTangent2 (C's arcTangent2) returns atan2 or atan2Pi of (y, x).
func arcTangent2(pi bool, y, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := arcTangent2(pi, y, x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNaN(y) || d128_isNaN(x) {
		return ctxNanOperand2_ctxnull(ctxnull, y, x)
	}
	neg, left := d128_signFlag(y), d128_signFlag(x)
	yinf, xinf := d128_isInfinite(y), d128_isInfinite(x)
	yzero, xzero := !yinf && d128_isZero(y), !xinf && d128_isZero(x)
	// 9.2.1's special cases: constants, inexact unless 0 in radians, exact in
	// half-revolutions
	if yzero {
		if !left {
			return d128_zero(neg, 0)
		}
		if pi {
			return arcExact(neg, 1, 0, ctxnull)
		}
		return arcFullPi(neg, rounding, ctxnull)
	}
	if yinf {
		if xinf {
			if pi {
				if left {
					return arcExact(neg, 75, -2, ctxnull)
				}
				return arcExact(neg, 25, -2, ctxnull)
			}
			if left {
				return arcConstant(neg, const_TRIG_DEC_3PI_OVER_4_C, -33, const_TRIG_DEC_3PI_OVER_4_ABOVE_HALF, rounding, ctxnull)
			}
			return arcConstant(neg, const_TRIG_DEC_PI_OVER_4_C, -34, const_TRIG_DEC_PI_OVER_4_ABOVE_HALF, rounding, ctxnull)
		}
		if pi {
			return arcExact(neg, 5, -1, ctxnull)
		}
		return arcHalfPi(neg, rounding, ctxnull)
	}
	if xinf {
		if !left {
			return d128_zero(neg, 0)
		}
		if pi {
			return arcExact(neg, 1, 0, ctxnull)
		}
		return arcFullPi(neg, rounding, ctxnull)
	}
	if xzero {
		if pi {
			return arcExact(neg, 5, -1, ctxnull)
		}
		return arcHalfPi(neg, rounding, ctxnull)
	}
	cy, cx := d128_u128(y), d128_u128(x)
	yc := unsignedInt128{lo: uint64(cy.dw0), hi: uint64(cy.dw1)}
	xc := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	yq, xq := d128_qExp(y), d128_qExp(x)
	if pi { // |y| = |x|: +-1/4 or +-3/4
		ny, nx := digitLen_u128(yc.lo, yc.hi), digitLen_u128(xc.lo, xc.hi)
		if yq+ny == xq+nx {
			// aligned: the one with the larger exponent times 10^(the difference), below 10^34
			k := yq - xq
			a, b := yc, xc
			if k > 0 {
				a = scaleTen(yc, k)
			}
			if k < 0 {
				b = scaleTen(xc, -k)
			}
			if a == b {
				if left {
					return arcExact(neg, 75, -2, ctxnull)
				}
				return arcExact(neg, 25, -2, ctxnull)
			}
		}
	}
	return inverseTrigImpl(pi, neg, left, yc, yq, xc, xq, rounding, ctxnull)
}

func d128_asin_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcSineCosine(false, false, x, rounding, ctxnull)
}
func d128_asin_tte(x d128) d128 {
	return arcSineCosine(false, false, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_asin_rnd(x d128, rnd round) d128 { return arcSineCosine(false, false, x, rnd, nil) }
func d128_asin_ctx(x d128, ctx *context) d128 {
	return arcSineCosine(false, false, x, ctx.round, ctx)
}

func d128_acos_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcSineCosine(true, false, x, rounding, ctxnull)
}
func d128_acos_tte(x d128) d128 {
	return arcSineCosine(true, false, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_acos_rnd(x d128, rnd round) d128 { return arcSineCosine(true, false, x, rnd, nil) }
func d128_acos_ctx(x d128, ctx *context) d128 {
	return arcSineCosine(true, false, x, ctx.round, ctx)
}

func d128_atan_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcTangent(false, x, rounding, ctxnull)
}
func d128_atan_tte(x d128) d128            { return arcTangent(false, x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_atan_rnd(x d128, rnd round) d128 { return arcTangent(false, x, rnd, nil) }
func d128_atan_ctx(x d128, ctx *context) d128 {
	return arcTangent(false, x, ctx.round, ctx)
}

func d128_asinPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcSineCosine(false, true, x, rounding, ctxnull)
}
func d128_asinPi_tte(x d128) d128 {
	return arcSineCosine(false, true, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_asinPi_rnd(x d128, rnd round) d128 { return arcSineCosine(false, true, x, rnd, nil) }
func d128_asinPi_ctx(x d128, ctx *context) d128 {
	return arcSineCosine(false, true, x, ctx.round, ctx)
}

func d128_acosPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcSineCosine(true, true, x, rounding, ctxnull)
}
func d128_acosPi_tte(x d128) d128 {
	return arcSineCosine(true, true, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_acosPi_rnd(x d128, rnd round) d128 { return arcSineCosine(true, true, x, rnd, nil) }
func d128_acosPi_ctx(x d128, ctx *context) d128 {
	return arcSineCosine(true, true, x, ctx.round, ctx)
}

func d128_atanPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return arcTangent(true, x, rounding, ctxnull)
}
func d128_atanPi_tte(x d128) d128            { return arcTangent(true, x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_atanPi_rnd(x d128, rnd round) d128 { return arcTangent(true, x, rnd, nil) }
func d128_atanPi_ctx(x d128, ctx *context) d128 {
	return arcTangent(true, x, ctx.round, ctx)
}

func d128_atan2_rnd_ctxnull(y, x d128, rounding round, ctxnull *context) d128 {
	return arcTangent2(false, y, x, rounding, ctxnull)
}
func d128_atan2_tte(y, x d128) d128 {
	return arcTangent2(false, y, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_atan2_rnd(y, x d128, rnd round) d128 { return arcTangent2(false, y, x, rnd, nil) }
func d128_atan2_ctx(y, x d128, ctx *context) d128 {
	return arcTangent2(false, y, x, ctx.round, ctx)
}

func d128_atan2Pi_rnd_ctxnull(y, x d128, rounding round, ctxnull *context) d128 {
	return arcTangent2(true, y, x, rounding, ctxnull)
}
func d128_atan2Pi_tte(y, x d128) d128 {
	return arcTangent2(true, y, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_atan2Pi_rnd(y, x d128, rnd round) d128 { return arcTangent2(true, y, x, rnd, nil) }
func d128_atan2Pi_ctx(y, x d128, ctx *context) d128 {
	return arcTangent2(true, y, x, ctx.round, ctx)
}
