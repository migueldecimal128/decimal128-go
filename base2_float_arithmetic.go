// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// Base2Float256, Base2Float384 and Base2Float768: radix-2 floating point whose significand
// is 4, 6 or 12 64-bit words (bn); the number is the significand width in bits. A value is
// (-1)^neg * 0.w * 2^e, with the top bit of w set, or zero, with w all 0; e is an int with no
// fixed range, and there are no subnormals, infinities or NaNs. Not an IEEE 754 format.
// The operations: add, multiply, divide, square root and times a power of ten, each right to a
// few last bits. Used at 6 and 12 words (Base2Float384 and Base2Float768) by the base-2 float
// kernel (base2_float_kernel.go) and at 4 (Base2Float256) by the fixed-point trig and hyperbolic
// functions (fixed_point_trig.go, fixed_point_hyperbolic.go). Ported from decimal128-c
// (core/src/Base2FloatBody.h), which ported it from decimal128-c-libbid 648b420
// (src/bid_wide_impl.h).
//
// In Go: C includes the body once for each width BASE2_FLOAT_BIT_COUNT and names its
// functions name_base2Float<bits>; here each function takes the word count bn (4, 6 or 12)
// as its first parameter, and a base2Float keeps room for 12 words, of which it uses the low bn.

package decimal128

import (
	"math"
	"math/bits"
)

// base2Float (C's Base2Float) is (-1)^neg * 0.w[0:bn] * 2^e.
type base2Float struct {
	w   [12]uint64
	e   int
	neg bool
}

// base2FloatIsZero (C's isZero).
func base2FloatIsZero(bn int, a *base2Float) bool { return a.w[bn-1] == 0 }

// base2FloatNorm (C's norm) normalizes w, at least bn + 1 words, times 2^e. A Go shift by 64
// gives 0, so a shift of 0 needs no case of its own.
func base2FloatNorm(bn int, w []uint64, e int, neg bool) base2Float {
	var r base2Float
	n := len(w)
	top := n - 1
	for top >= 0 && w[top] == 0 {
		top--
	}
	if top < 0 {
		return r
	}
	sh := uint(bits.LeadingZeros64(w[top]))
	i := 0
	for ; i < bn && top-i-1 >= 0; i++ {
		r.w[bn-1-i] = (w[top-i] << sh) | (w[top-i-1] >> (64 - sh))
	}
	if i < bn {
		r.w[bn-1-i] = w[top-i] << sh // the last word; any below it are 0
	}
	r.e = e - 64*(n-1-top) - int(sh)
	r.neg = neg
	return r
}

// base2FloatOf (C's of).
func base2FloatOf(bn int, v int64) base2Float {
	var w [13]uint64
	if v < 0 {
		w[bn] = uint64(0) - uint64(v)
	} else {
		w[bn] = uint64(v)
	}
	return base2FloatNorm(bn, w[:bn+1], 64, v < 0)
}

// base2FloatOf128 (C's of128).
func base2FloatOf128(bn int, c unsignedInt128) base2Float {
	var w [13]uint64
	w[bn] = c.hi
	w[bn-1] = c.lo
	return base2FloatNorm(bn, w[:bn+1], 128, false)
}

// base2FloatLoad (C's load) takes the top bn of 12 words.
func base2FloatLoad(bn int, c *[12]uint64, e int) base2Float {
	r := base2Float{e: e}
	for i := 0; i < bn; i++ {
		r.w[i] = c[12-bn+i]
	}
	return r
}

// base2FloatMul (C's mul).
func base2FloatMul(bn int, a, b base2Float) base2Float {
	var p [24]uint64
	mul_u64Array(p[:2*bn], a.w[:bn], b.w[:bn])
	return base2FloatNorm(bn, p[:2*bn], a.e+b.e, a.neg != b.neg)
}

// base2FloatSqr (C's sqr) returns a^2, the same as base2FloatMul(bn, a, a): the exact square,
// normalized.
func base2FloatSqr(bn int, a base2Float) base2Float {
	var p [24]uint64
	sqr_u64Array(p[:2*bn], a.w[:bn])
	return base2FloatNorm(bn, p[:2*bn], 2*a.e, false)
}

// base2FloatMulw (C's mulw) returns a * m.
func base2FloatMulw(bn int, a base2Float, m uint64) base2Float {
	var p [13]uint64
	mw := [1]uint64{m}
	mul_u64Array(p[:bn+1], mw[:], a.w[:bn])
	return base2FloatNorm(bn, p[:bn+1], a.e+64, a.neg)
}

// base2FloatDivw (C's divw) returns a / d. A d below 2^32 takes two machine divisions a word
// (divideBySmallWord), where bits.Div64 is many steps: the same quotient.
func base2FloatDivw(bn int, a base2Float, d uint64) base2Float {
	var q [14]uint64
	var r uint64
	if d>>32 == 0 {
		for i := bn + 1; i >= 2; i-- {
			q[i], r = divideBySmallWord(r, a.w[i-2], d)
		}
		q[1], r = divideBySmallWord(r, 0, d)
		q[0], _ = divideBySmallWord(r, 0, d)
		return base2FloatNorm(bn, q[:bn+2], a.e, a.neg)
	}
	for i := bn + 1; i >= 0; i-- {
		var lo uint64
		if i >= 2 {
			lo = a.w[i-2]
		}
		q[i], r = bits.Div64(r, lo, d)
	}
	return base2FloatNorm(bn, q[:bn+2], a.e, a.neg)
}

// base2FloatDivPow10w (C's divPow10w) returns a / 10^k, k from 0 to 19: base2FloatDivw by 10^k with
// reciprocal multiplies, no divide.
func base2FloatDivPow10w(bn int, a base2Float, k int) base2Float {
	var q [14]uint64
	copy(q[2:bn+2], a.w[:bn])
	wordsDivPow10(q[:bn+2], k, 0)
	return base2FloatNorm(bn, q[:bn+2], a.e, a.neg)
}

// base2FloatNegate (C's negate).
func base2FloatNegate(a base2Float) base2Float {
	a.neg = !a.neg
	return a
}

// base2FloatScale (C's scale) returns a * 2^n.
func base2FloatScale(a base2Float, n int) base2Float {
	a.e += n
	return a
}

// base2FloatAdd (C's add).
func base2FloatAdd(bn int, a, b base2Float) base2Float {
	if base2FloatIsZero(bn, &a) {
		return b
	}
	if base2FloatIsZero(bn, &b) {
		return a
	}
	if a.e < b.e {
		a, b = b, a
	}
	if a.e-b.e > 64*(bn+1) {
		return a
	}
	var x, y, z [14]uint64
	var c uint64
	for i := 0; i < bn; i++ {
		x[i+1] = a.w[i]
		y[i+1] = b.w[i]
	}
	shr_u64Array(z[:bn+2], y[:bn+2], a.e-b.e)
	if a.neg == b.neg {
		for i := 0; i < bn+2; i++ {
			x[i], c = bits.Add64(x[i], z[i], c)
		}
		return base2FloatNorm(bn, x[:bn+2], a.e+64, a.neg)
	}
	for i := 0; i < bn+2; i++ {
		x[i], c = bits.Sub64(x[i], z[i], c)
	}
	if c != 0 {
		neg_u64Array(x[:bn+2])
	}
	return base2FloatNorm(bn, x[:bn+2], a.e+64, a.neg != (c != 0))
}

// base2FloatSub (C's sub).
func base2FloatSub(bn int, a, b base2Float) base2Float {
	return base2FloatAdd(bn, a, base2FloatNegate(b))
}

// base2FloatToDouble (C's toDouble), for |exponent| below 1000.
func base2FloatToDouble(bn int, a base2Float) float64 {
	d := math.Ldexp(float64(a.w[bn-1])+float64(a.w[bn-2])*0x1p-64, a.e-64)
	if a.neg {
		return -d
	}
	return d
}

// base2FloatOfDouble (C's ofDouble).
func base2FloatOfDouble(bn int, d float64) base2Float {
	m, e := math.Frexp(d)
	return base2FloatScale(base2FloatOf(bn, int64(math.Ldexp(m, 53))), e-53)
}

// base2FloatInv (C's inv) returns 1 / a.
func base2FloatInv(bn int, a base2Float) base2Float {
	e := a.e
	a.e = 0
	r := base2FloatOfDouble(bn, 1/base2FloatToDouble(bn, a))
	for b := 50; b < 64*bn; b *= 2 {
		r = base2FloatAdd(bn, r, base2FloatMul(bn, r, base2FloatSub(bn, base2FloatOf(bn, 1), base2FloatMul(bn, a, r))))
	}
	return base2FloatScale(r, -e)
}

// base2FloatDiv (C's div).
func base2FloatDiv(bn int, a, b base2Float) base2Float {
	return base2FloatMul(bn, a, base2FloatInv(bn, b))
}

// base2FloatPow10 (C's pow10) returns a * 10^j.
func base2FloatPow10(bn int, a base2Float, j int) base2Float {
	n := j
	if j < 0 {
		n = -j
	}
	if n <= 76 {
		for ; n > 0; n -= 19 {
			t := min(n, 19)
			if j < 0 {
				a = base2FloatDivPow10w(bn, a, t)
			} else {
				a = base2FloatMulw(bn, a, p10lo(t))
			}
		}
		return a
	}
	r, p := base2FloatOf(bn, 1), base2FloatOf(bn, 10)
	for ; n > 0; n >>= 1 {
		if (n & 1) != 0 {
			r = base2FloatMul(bn, r, p)
		}
		p = base2FloatSqr(bn, p)
	}
	if j < 0 {
		return base2FloatDiv(bn, a, r)
	}
	return base2FloatMul(bn, a, r)
}

// base2FloatSqrt (C's sqrt), for a >= 0.
func base2FloatSqrt(bn int, a base2Float) base2Float {
	if base2FloatIsZero(bn, &a) {
		return a
	}
	half := a.e >> 1
	a.e &= 1
	r := base2FloatOfDouble(bn, 1/math.Sqrt(base2FloatToDouble(bn, a)))
	for b := 50; b < 64*bn; b *= 2 {
		t := base2FloatSub(bn, base2FloatOf(bn, 1), base2FloatMul(bn, a, base2FloatSqr(bn, r)))
		r = base2FloatAdd(bn, r, base2FloatScale(base2FloatMul(bn, r, t), -1))
	}
	return base2FloatScale(base2FloatMul(bn, a, r), half)
}
