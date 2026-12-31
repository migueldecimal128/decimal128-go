// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// IEEE 754-2019 Section 9.2 sin, cos and tan of x in radians, correctly rounded in every
// rounding direction. Only sin(+-0), tan(+-0) (+-0) and cos(+-0) (+1) are exact, with the
// preferred exponent 0 (9.2.1, 9.2.2): the sine, cosine and tangent of a nonzero algebraic
// number are transcendental (Lindemann-Weierstrass). sin, cos and tan of an infinity are
// invalid.
//
// Ported from decimal128-c (core/src/D128Trig.c), after decimal128-c-libbid 648b420
// (src/bid128_trig.c, trig) for the special values and the tiny arguments: for |x| below
// 10^-20, x nudged toward zero (sin, x - x^3/6) or away from it (tan, x + x^3/3), and 1
// nudged down (cos, 1 - x^2/2). The rest in fixed point (fixed_point_trig.go) for |x|
// below 10^38, with a 4-word series behind it for |x| below 10^-3, and otherwise, or when
// its error bound does not decide the rounding, in the base-2 float kernel
// (base2_float_kernel.go), whose reduction takes any exponent: correctly rounded.

package decimal128

// trigImpl (C's trigImpl) returns fn of x.
func trigImpl(fn trigFunction, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := trigImpl(fn, x, const_ROUND_TOWARD_ZERO, tz)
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
		if fn == const_TRIG_FUNCTION_COS {
			return d128_fromInt64QExp_ctxnull(1, 0, ctxnull)
		}
		return d128_zero(neg, 0)
	}
	cx := d128_u128(x)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	q := d128_qExp(x)
	n := digitLen_u128(uint64(cx.dw0), uint64(cx.dw1))
	if q+n <= -20 { // 1 - x^2/2, or x and a term in x^3
		if fn == const_TRIG_FUNCTION_COS {
			return fixedNudge(false, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull)
		}
		return fixedNudge(neg, c, q, fn == const_TRIG_FUNCTION_TAN, rounding, ctxnull)
	}
	if q+n <= 38 {
		if r, ok := fixedPointTrig(fn, neg, c, q, rounding, ctxnull); ok {
			return r
		}
	}
	if q+n <= -3 {
		if r, ok := fixedPointTrigNearZero(fn, neg, c, q, rounding, ctxnull); ok {
			return r
		}
	}
	return base2FloatTrig(fn, neg, c, q, rounding, ctxnull)
}

func d128_sin_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_SIN, x, rounding, ctxnull)
}
func d128_sin_tte(x d128) d128 {
	return trigImpl(const_TRIG_FUNCTION_SIN, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_sin_rnd(x d128, rnd round) d128 { return trigImpl(const_TRIG_FUNCTION_SIN, x, rnd, nil) }
func d128_sin_ctx(x d128, ctx *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_SIN, x, ctx.round, ctx)
}

func d128_cos_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_COS, x, rounding, ctxnull)
}
func d128_cos_tte(x d128) d128 {
	return trigImpl(const_TRIG_FUNCTION_COS, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_cos_rnd(x d128, rnd round) d128 { return trigImpl(const_TRIG_FUNCTION_COS, x, rnd, nil) }
func d128_cos_ctx(x d128, ctx *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_COS, x, ctx.round, ctx)
}

func d128_tan_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_TAN, x, rounding, ctxnull)
}
func d128_tan_tte(x d128) d128 {
	return trigImpl(const_TRIG_FUNCTION_TAN, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_tan_rnd(x d128, rnd round) d128 { return trigImpl(const_TRIG_FUNCTION_TAN, x, rnd, nil) }
func d128_tan_ctx(x d128, ctx *context) d128 {
	return trigImpl(const_TRIG_FUNCTION_TAN, x, ctx.round, ctx)
}
