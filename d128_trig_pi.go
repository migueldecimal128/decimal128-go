// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// IEEE 754-2019 Section 9.2 sinPi, cosPi and tanPi: sin, cos and tan of pi x, x in
// half-revolutions, correctly rounded in every rounding direction. The exact results are
// the zeros and poles of 9.2.1 and the values 1 and -1, with the preferred exponent 0
// (9.2.2). Every other result is inexact: for a rational x, sin pi x is rational only at 0,
// +-1/2 and +-1 (Niven), and +-1/2 needs an x of the form n + 1/6, which is not a decimal;
// tan pi x likewise only at 0 and +-1.
//
// Ported from decimal128-c (core/src/D128TrigPi.c). x = c 10^-k is reduced exactly, in
// integers: its fraction of a revolution (2 half-revolutions; 1 for tanPi) is N / 10^k,
// which the symmetries fold to g in (0, 1/4], and the result is sin, cos, tan or cot of pi
// g. An integer x (k at most 0) and the folds that land on 0, 1/4 or 1/2 are the exact
// results; the rest go to the fixed-point kernels (fixed_point_trig.go) or, when their
// error bound does not decide the rounding, to the base-2 float kernel
// (base2_float_kernel.go).

package decimal128

// trigPiKernel (C's kernel in D128TrigPi.c).
func trigPiKernel(fn trigPiFunction, neg bool, n unsignedInt128, k int, a int, rounding round, ctxnull *context) d128 {
	if fn == const_TRIG_PI_FUNCTION_COS && digitLen_u128(n.lo, n.hi)-k <= -18 {
		// cos pi g = 1 - (pi g)^2/2 + ..., g below 10^-18: less than a tenth of a unit below 1
		return fixedNudge(neg, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull)
	}
	if r, ok := fixedPointTrigPi(fn, neg, n, k, a, rounding, ctxnull); ok {
		return r
	}
	return base2FloatTrigPi(fn, neg, n, k, a, rounding, ctxnull)
}

// trigPiOne (C's one in D128TrigPi.c) returns +-1, exactly.
func trigPiOne(neg bool, ctxnull *context) d128 {
	if neg {
		return d128_fromInt64QExp_ctxnull(-1, 0, ctxnull)
	}
	return d128_fromInt64QExp_ctxnull(1, 0, ctxnull)
}

// trigPiImpl (C's trigPiImpl) returns fn of x.
// fn is const_TRIG_PI_FUNCTION_SIN, _COS or _TAN: the public function being computed.
func trigPiImpl(fn trigPiFunction, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := trigPiImpl(fn, x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNaN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	if d128_isInfinite(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
	}
	xneg := d128_signFlag(x)
	cx := d128_u128(x)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	k := -d128_qExp(x)
	if isZeroUnsigned128(c) || k <= 0 { // an integer: its multiples of 10 are even
		odd := k == 0 && (c.lo&1) != 0
		if fn == const_TRIG_PI_FUNCTION_COS {
			return trigPiOne(odd, ctxnull)
		}
		if fn == const_TRIG_PI_FUNCTION_TAN {
			return d128_zero(xneg != odd, 0) // 9.2.1
		}
		return d128_zero(xneg, 0)
	}
	if k > 34 { // |x| below 1/10
		if fn == const_TRIG_PI_FUNCTION_COS {
			return trigPiKernel(fn, false, c, k, 0, rounding, ctxnull)
		}
		return trigPiKernel(fn, xneg, c, k, 0, rounding, ctxnull)
	}
	// |x| = m + lo / 10^k, m odd or even
	d := powerOfTen128(k)
	lo, odd := fixedFractionOfTen(c, k)
	if isZeroUnsigned128(lo) {
		if fn == const_TRIG_PI_FUNCTION_COS {
			return trigPiOne(odd, ctxnull)
		}
		if fn == const_TRIG_PI_FUNCTION_TAN {
			return d128_zero(xneg != odd, 0)
		}
		return d128_zero(xneg, 0)
	}
	lo2 := addUnsigned128(lo, lo)
	if fn == const_TRIG_PI_FUNCTION_TAN {
		if lo2 == d {
			return ctxSignalDivByZero_ctxnull(ctxnull, xneg != odd) // 9.2.1
		}
		neg := xneg
		if isBelow128(d, lo2) { // tan pi (1 - f) = -tan pi f
			lo = subtractUnsigned128(d, lo)
			lo2 = addUnsigned128(lo, lo)
			neg = !neg
		}
		lo4 := addUnsigned128(lo2, lo2)
		if lo4 == d {
			return trigPiOne(neg, ctxnull)
		}
		if isBelow128(lo4, d) {
			return trigPiKernel(const_TRIG_PI_FUNCTION_TAN, neg, lo, k, 0, rounding, ctxnull)
		}
		return trigPiKernel(const_TRIG_PI_FUNCTION_COT, neg, subtractUnsigned128(d, lo2), k, 1, rounding, ctxnull) // tan pi f = cot pi (1/2 - f)
	}
	// sin pi (m + f) = (-1)^m sin pi f, cos pi (m + f) = (-1)^m cos pi f
	neg := odd
	if fn == const_TRIG_PI_FUNCTION_SIN {
		neg = xneg != odd
	}
	if isBelow128(d, lo2) { // sin pi (1 - f) = sin pi f, cos pi (1 - f) = -cos pi f
		lo = subtractUnsigned128(d, lo)
		lo2 = addUnsigned128(lo, lo)
		if fn == const_TRIG_PI_FUNCTION_COS {
			neg = !neg
		}
	}
	if !isBelow128(lo2, d) { // f = 1/2
		if fn == const_TRIG_PI_FUNCTION_SIN {
			return trigPiOne(neg, ctxnull)
		}
		return d128_zero(false, 0)
	}
	lo4 := addUnsigned128(lo2, lo2)
	near := !isBelow128(d, lo4) // f at most 1/4: the kernel of the function itself
	kn := const_TRIG_PI_FUNCTION_COS
	if (fn == const_TRIG_PI_FUNCTION_SIN) == near {
		kn = const_TRIG_PI_FUNCTION_SIN
	}
	if near {
		return trigPiKernel(kn, neg, lo, k, 0, rounding, ctxnull)
	}
	return trigPiKernel(kn, neg, subtractUnsigned128(d, lo2), k, 1, rounding, ctxnull) // sin pi f = cos pi (1/2 - f)
}

func d128_sinPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_SIN, x, rounding, ctxnull)
}
func d128_sinPi_tte(x d128) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_SIN, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_sinPi_rnd(x d128, rnd round) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_SIN, x, rnd, nil)
}
func d128_sinPi_ctx(x d128, ctx *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_SIN, x, ctx.round, ctx)
}

func d128_cosPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_COS, x, rounding, ctxnull)
}
func d128_cosPi_tte(x d128) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_COS, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_cosPi_rnd(x d128, rnd round) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_COS, x, rnd, nil)
}
func d128_cosPi_ctx(x d128, ctx *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_COS, x, ctx.round, ctx)
}

func d128_tanPi_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_TAN, x, rounding, ctxnull)
}
func d128_tanPi_tte(x d128) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_TAN, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_tanPi_rnd(x d128, rnd round) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_TAN, x, rnd, nil)
}
func d128_tanPi_ctx(x d128, ctx *context) d128 {
	return trigPiImpl(const_TRIG_PI_FUNCTION_TAN, x, ctx.round, ctx)
}
