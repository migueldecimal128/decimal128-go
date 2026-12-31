// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// sinh, cosh and tanh on the fixed-point e^x of fixed_point_exp_log.go (expCore), asinh,
// acosh and atanh on its ln(1 + v) (lnCore), with short series near 0 and a 4-word binary
// floating point (base2_float_arithmetic.go) between them. Like
// fixed_point_elementary.go's functions, each returns the correctly rounded result with
// ok true, and its flags in ctxnull, when its error bound decides the rounding, and ok
// false, with no result and no flags, when it does not; the caller then takes the
// base-2 float kernel (base2_float_kernel.go).
//
// Ported from decimal128-c (core/src/FixedPointHyperbolic.c).
//
// Error bounds. A value v with a relative error below 2^-R, rounded to 34 digits (v below
// 10^34 units, 10^34 < 2^113), is off by less than 2^(113 - R) of a unit: fixedDecimal's
// window is R - 114. expCore's e^|x| = y 10^k has y in [1, 10) and an error below 6 of
// its 188 fraction bits, a relative error below 2^-185.4; the 4-word arithmetic adds a few
// in 2^-250 at each step. lnCore's s = ln v has an absolute error below 6 of its 192
// fraction bits, 2^-189.4, all told.

package decimal128

import (
	"math"
	"math/bits"
)

// decimalValue (C's decimalValue) returns |x| = c 10^q as a 4-word number, from c times
// or divided by 19 digits at a time: |q| at most 76.
func decimalValue(c unsignedInt128, q int) base2Float {
	return base2FloatPow10(4, base2FloatOf128(4, c), q)
}

// expValue (C's expValue) returns y 10^k from expCore: y has 188 fraction bits.
func expValue(y *fixed192, k int) base2Float {
	w := [5]uint64{0, 0, y[0], y[1], y[2]}
	return base2FloatPow10(4, base2FloatNorm(4, w[:], 4, false), k)
}

// fixedPointHyperbolicRoundValue (C's fixedPointHyperbolicRoundValue) returns v, at least 10^-42 and below 2^128, rounded, its
// error being below 2^-window of a unit.
func fixedPointHyperbolicRoundValue(v base2Float, window int, neg bool, rounding round, ctxnull *context) (d128, bool) {
	if window < 20 {
		return d128{}, false
	}
	m := [5]uint64{0, v.w[0], v.w[1], v.w[2], v.w[3]} // v = m / 2^(320 - v.e)
	guess := int(math.Floor((float64(v.e) - 1) * 0.30102999566398120))
	z, aboveHalf, guess, ok := fixedDecimal(m[:], 320-v.e, guess, window)
	if !ok {
		return d128{}, false
	}
	return roundFixed(neg, z, aboveHalf, guess-33, rounding, ctxnull), true
}

// lnOfValue (C's lnOfValue) sets s = ln v, for v at least 1: 192 fraction bits and a
// whole word.
func lnOfValue(s *[4]uint64, v base2Float) {
	// v = 2^(e - 1) (1 + f), f being the 192 bits after the first
	f := fixed192{(v.w[1] << 1) | (v.w[0] >> 63), (v.w[2] << 1) | (v.w[1] >> 63), (v.w[3] << 1) | (v.w[2] >> 63)}
	s[0], s[1], s[2], s[3] = 0, 0, 0, 0
	addMultiple(s, &const_FIXED_LN2, 0, v.e-1)
	lnCore(&f, s)
}

// lnOfTwice (C's lnOfTwice) sets s = ln 2|x| for |x| = c 10^q at least 10^30, which is
// asinh |x| and acosh |x| but for 1/(4x^2), below 2^-199.
func lnOfTwice(s *[4]uint64, c unsignedInt128, q int) {
	var e int
	if c.hi != 0 {
		e = 64 + bits.Len64(c.hi) - 1
	} else {
		e = bits.Len64(c.lo) - 1
	}
	var cf unsignedInt128 // c = 2^e (1 + v)
	if e != 0 {
		cf = shiftLeftUnsigned128(c, 128-e)
	}
	v := fixed192{0, cf.lo, cf.hi}
	s[0], s[1], s[2], s[3] = 0, 0, 0, 0
	addMultiple(s, &const_FIXED_LN10, 2, q)
	addMultiple(s, &const_FIXED_LN2, 0, e+1)
	lnCore(&v, s)
}

// fixedPointHyperbolicRoundLog (C's roundLog in FixedPointHyperbolic.c) returns s, a logarithm with
// an absolute error below 2^-189.4 and at least 2^-190, or, when halve, half of it,
// rounded.
func fixedPointHyperbolicRoundLog(s *[4]uint64, halve bool, neg bool, rounding round, ctxnull *context) (d128, bool) {
	top := 3
	for top > 0 && s[top] == 0 {
		top--
	}
	b := 64*top + bits.Len64(s[top]) // s is in [2^(b - 193), 2^(b - 192)): R = b - 4
	if halve {
		for i := 0; i < 3; i++ {
			s[i] = (s[i] >> 1) | (s[i+1] << 63)
		}
		s[3] >>= 1
		b--
	}
	window := b - 118
	if window < 20 {
		return d128{}, false
	}
	if window > 100 {
		window = 100
	}
	guess := int(math.Floor(float64(b-193) * 0.30102999566398120))
	z, aboveHalf, guess, ok := fixedDecimal(s[:], 192, guess, window)
	if !ok {
		return d128{}, false
	}
	return roundFixed(neg, z, aboveHalf, guess-33, rounding, ctxnull), true
}

// sinhOverX (C's sinhOverX): the odd series near 0, for |x| below 2^-16: seven terms
// leave out less than 2^-224 of it. sinh x / x = 1 + x^2/3! + x^4/5! + ...
func sinhOverX(x2 base2Float) base2Float {
	one := base2FloatOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = base2FloatAdd(4, one, base2FloatDivw(4, base2FloatMul(4, x2, s), (2*n)*(2*n+1)))
	}
	return s
}

// coshSeries (C's coshSeries): cosh x = 1 + x^2/2! + x^4/4! + ...
func coshSeries(x2 base2Float) base2Float {
	one := base2FloatOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = base2FloatAdd(4, one, base2FloatDivw(4, base2FloatMul(4, x2, s), (2*n-1)*(2*n)))
	}
	return s
}

// asinhOverX (C's asinhOverX): asinh x / x = 1 - x^2/6 + 3x^4/40 - ..., the ratio of the
// terms being -x^2 (2n - 1)^2 / (2n (2n + 1)).
func asinhOverX(x2 base2Float) base2Float {
	one := base2FloatOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = base2FloatSub(4, one, base2FloatDivw(4, base2FloatMulw(4, base2FloatMul(4, x2, s), (2*n-1)*(2*n-1)), (2*n)*(2*n+1)))
	}
	return s
}

// atanhOverX (C's atanhOverX): atanh x / x = 1 + x^2/3 + x^4/5 + ..., the ratio of the
// terms being x^2 (2n - 1) / (2n + 1).
func atanhOverX(x2 base2Float) base2Float {
	one := base2FloatOf(4, 1)
	s := one
	for n := uint64(7); n >= 1; n-- {
		s = base2FloatAdd(4, one, base2FloatDivw(4, base2FloatMulw(4, base2FloatMul(4, x2, s), 2*n-1), 2*n+1))
	}
	return s
}

// nearZero (C's nearZero): the series near 0. Each 4-word step is low by less than
// 2^-255 of its value, and the series leave out less than 2^-224: R is above 244, so the
// window can be 130. It must be that wide for a short x, whose first terms can be exact
// in 34 digits: cosh 4E-16 = 1 + 8E-32 + 6.7E-64.
func nearZero(fn hyperbolicFunction, neg bool, x base2Float, rounding round, ctxnull *context) (d128, bool) {
	x2 := base2FloatSquare(4, x)
	var v base2Float
	switch fn {
	case const_HYPERBOLIC_FUNCTION_SINH:
		v = base2FloatMul(4, x, sinhOverX(x2))
	case const_HYPERBOLIC_FUNCTION_COSH:
		v = coshSeries(x2)
	case const_HYPERBOLIC_FUNCTION_TANH:
		v = base2FloatDiv(4, base2FloatMul(4, x, sinhOverX(x2)), coshSeries(x2))
	case const_HYPERBOLIC_FUNCTION_ASINH:
		v = base2FloatMul(4, x, asinhOverX(x2))
	default: // atanh
		v = base2FloatMul(4, x, atanhOverX(x2))
	}
	return fixedPointHyperbolicRoundValue(v, 130, neg, rounding, ctxnull)
}

// expBased (C's expBased): sinh, cosh and tanh.
func expBased(fn hyperbolicFunction, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	var o [5]uint64
	ofDecimal_fixed64_256(&o, c, q)   // |x|, below 10^5 here, and at least 10^-20
	if o[4] == 0 && (o[3]>>48) == 0 { // below 2^-16
		return nearZero(fn, neg, decimalValue(c, q), rounding, ctxnull)
	}
	if fn == const_HYPERBOLIC_FUNCTION_TANH {
		if o[4] >= 40 { // 1 - 2e^-2|x| (1 - ...), and 2e^-80 is below half a unit below 1
			return fixedNudge(neg, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull), true
		}
		// tanh |x| = 1 - 2 / (e^2|x| + 1). With t its value, the error is below 2^-185.3
		// (1 - t): R = 184.3 + t.e.
		for i := 4; i > 0; i-- {
			o[i] = (o[i] << 1) | (o[i-1] >> 63)
		}
		o[0] <<= 1
		y, k, ok := expCore(&o, false)
		if !ok {
			return d128{}, false
		}
		one := base2FloatOf(4, 1)
		t := base2FloatSub(4, one, base2FloatScale(base2FloatInv(4, base2FloatAdd(4, expValue(&y, k), one)), 1))
		return fixedPointHyperbolicRoundValue(t, 69+t.e, neg, rounding, ctxnull)
	}
	if o[4] >= 70 { // e^|x| / 2 = e^(|x| - ln 2): e^-|x| is below 2^-89 of a unit, and expFixed's error 2^-75
		if o[4] >= 14200 { // e^14200 / 2 is above 10^6166
			return finalizeOverflow_ctxnull(neg, rounding, ctxnull), true
		}
		var b uint64
		for i := 0; i < 4; i++ {
			o[i], b = bits.Sub64(o[i], const_FIXED_LN2[i], b)
		}
		o[4] -= b
		z, aboveHalf, e10, ok := expFixed(&o, false, 0, false, 74)
		if !ok {
			return d128{}, false
		}
		return roundFixed(neg, z, aboveHalf, e10, rounding, ctxnull), true
	}
	// (e^|x| -+ e^-|x|) / 2. The error of each is below 2^-185.4 of it: for the difference d
	// and the sum s, below 2^-185.4 s, so R = 184.4 - (s.e - d.e).
	o2 := o
	y1, k1, ok := expCore(&o, false)
	if !ok {
		return d128{}, false
	}
	y2, k2, ok := expCore(&o2, true)
	if !ok {
		return d128{}, false
	}
	e1, e2 := expValue(&y1, k1), expValue(&y2, k2)
	sum := base2FloatAdd(4, e1, e2)
	if fn == const_HYPERBOLIC_FUNCTION_COSH {
		return fixedPointHyperbolicRoundValue(base2FloatScale(sum, -1), 69, false, rounding, ctxnull)
	}
	d := base2FloatSub(4, e1, e2)
	return fixedPointHyperbolicRoundValue(base2FloatScale(d, -1), 69-(sum.e-d.e), neg, rounding, ctxnull)
}

// lnBased (C's lnBased): asinh, acosh and atanh.
func lnBased(fn hyperbolicFunction, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	sci := q + digitLen_u128(c.lo, c.hi) - 1
	var s [4]uint64
	if sci >= 30 { // asinh or acosh: ln 2|x|
		lnOfTwice(&s, c, q)
		return fixedPointHyperbolicRoundLog(&s, false, neg, rounding, ctxnull)
	}
	x, one := decimalValue(c, q), base2FloatOf(4, 1)
	if fn != const_HYPERBOLIC_FUNCTION_ACOSH && x.e <= -16 { // below 2^-16
		return nearZero(fn, neg, x, rounding, ctxnull)
	}
	if fn == const_HYPERBOLIC_FUNCTION_ASINH {
		lnOfValue(&s, base2FloatAdd(4, x, base2FloatSqrt(4, base2FloatAdd(4, base2FloatSquare(4, x), one)))) // ln(|x| + sqrt(x^2 + 1))
		return fixedPointHyperbolicRoundLog(&s, false, neg, rounding, ctxnull)
	}
	// |x - 1|, exactly when q is from -34 to 0
	var less base2Float
	if q <= 0 && q >= -34 {
		unit := powerOfTen128(-q)
		if isBelow128(c, unit) {
			less = decimalValue(subtractUnsigned128(unit, c), q)
		} else {
			less = decimalValue(subtractUnsigned128(c, unit), q)
		}
	} else {
		less = base2FloatSub(4, x, one)
	}
	less.neg = false
	if fn == const_HYPERBOLIC_FUNCTION_ACOSH && less.e <= -16 { // d = x - 1 below 2^-16: 2 asinh sqrt(d/2), as nearZero
		half := base2FloatScale(less, -1)
		y := base2FloatSqrt(4, half)
		return fixedPointHyperbolicRoundValue(base2FloatScale(base2FloatMul(4, y, asinhOverX(half)), 1), 130, false, rounding, ctxnull)
	}
	if fn == const_HYPERBOLIC_FUNCTION_ACOSH { // ln(1 + d + sqrt(d (d + 2))), d = x - 1
		lnOfValue(&s, base2FloatAdd(4, one, base2FloatAdd(4, less, base2FloatSqrt(4, base2FloatMul(4, less, base2FloatAdd(4, less, base2FloatOf(4, 2)))))))
		return fixedPointHyperbolicRoundLog(&s, false, false, rounding, ctxnull)
	}
	lnOfValue(&s, base2FloatDiv(4, base2FloatAdd(4, one, x), less)) // atanh: ln((1 + |x|) / (1 - |x|)) / 2
	return fixedPointHyperbolicRoundLog(&s, true, neg, rounding, ctxnull)
}

// fixedPointHyperbolic (C's fixedPointHyperbolic) returns fn of x = (-1)^neg c 10^q, for
// the x that base2FloatHyperbolic takes and with |x| at least 10^-20
// (d128_hyperbolic.go nudges smaller ones); tanh's |x| is below 100.
func fixedPointHyperbolic(fn hyperbolicFunction, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	if fn == const_HYPERBOLIC_FUNCTION_SINH || fn == const_HYPERBOLIC_FUNCTION_COSH || fn == const_HYPERBOLIC_FUNCTION_TANH {
		return expBased(fn, neg, c, q, rounding, ctxnull)
	}
	return lnBased(fn, neg, c, q, rounding, ctxnull)
}
