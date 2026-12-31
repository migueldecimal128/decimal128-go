// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// IEEE 754-2019 Section 9.2 sinh, cosh, tanh, asinh, acosh and atanh, correctly rounded
// in every rounding direction. Each result is inexact except at the 9.2.1 values (0, 1,
// infinities); an exact zero takes the preferred exponent 0 (9.2.2).
//
// Ported from decimal128-c (core/src/D128Hyperbolic.c), which ported it from
// decimal128-c-libbid 648b420 (src/bid128_trig.c, hyper): the special values of IEEE
// 754-2019 9.2.1; for |x| below 10^-20, x (or 1 for cosh) nudged by the next term of the
// series; tanh of |x| from 100 up, 1 nudged down; sinh and cosh of |x| from 10^5 up,
// overflow; the rest in fixed point (fixed_point_hyperbolic.go) or, when its error bound
// does not decide the rounding, in the base-2 float kernel (base2_float_kernel.go):
// correctly rounded. None of these values is exact: a function of a nonzero algebraic
// number with a transcendental value (Lindemann-Weierstrass).

package decimal128

// hyperbolicImpl (C's hyperbolicImpl) returns fn of x.
func hyperbolicImpl(fn hyperbolicFunction, x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := hyperbolicImpl(fn, x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNaN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	neg := d128_signFlag(x)
	if d128_isInfinite(x) {
		if fn == const_HYPERBOLIC_FUNCTION_ATANH || (fn == const_HYPERBOLIC_FUNCTION_ACOSH && neg) {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
		}
		if fn == const_HYPERBOLIC_FUNCTION_TANH {
			if neg {
				return d128_fromInt64QExp_ctxnull(-1, 0, ctxnull)
			}
			return d128_fromInt64QExp_ctxnull(1, 0, ctxnull)
		}
		if fn == const_HYPERBOLIC_FUNCTION_COSH || !neg {
			return const_D128_POS_INFINITY
		}
		return const_D128_NEG_INFINITY
	}
	if d128_isZero(x) {
		if fn == const_HYPERBOLIC_FUNCTION_COSH {
			return d128_fromInt64QExp_ctxnull(1, 0, ctxnull)
		}
		if fn == const_HYPERBOLIC_FUNCTION_ACOSH {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
		}
		return d128_zero(neg, 0)
	}
	cx := d128_u128(x)
	c := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	q := d128_qExp(x)
	n := digitLen_u128(uint64(cx.dw0), uint64(cx.dw1))
	if fn == const_HYPERBOLIC_FUNCTION_ACOSH || fn == const_HYPERBOLIC_FUNCTION_ATANH {
		one := q+n == 1 && c == powerOfTen128(n-1)
		below := q+n < 1
		if one && fn == const_HYPERBOLIC_FUNCTION_ATANH {
			return ctxSignalDivByZero_ctxnull(ctxnull, neg)
		}
		if one && !neg {
			return d128_zero(false, 0) // acosh(1)
		}
		outside := below || neg
		if fn == const_HYPERBOLIC_FUNCTION_ATANH {
			outside = !below
		}
		if outside {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeOutsideDomain, const_D128_QNAN0)
		}
	}
	if q+n <= -20 { // 1 + x^2/2, or x and a term in x^3
		if fn == const_HYPERBOLIC_FUNCTION_COSH {
			return fixedNudge(false, unsignedInt128{lo: 1}, 0, true, rounding, ctxnull)
		}
		return fixedNudge(neg, c, q, fn == const_HYPERBOLIC_FUNCTION_SINH || fn == const_HYPERBOLIC_FUNCTION_ATANH, rounding, ctxnull)
	}
	if fn == const_HYPERBOLIC_FUNCTION_TANH && q+n > 2 { // 1 - 2e^-2|x|
		return fixedNudge(neg, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull)
	}
	if fn == const_HYPERBOLIC_FUNCTION_COSH {
		neg = false
	}
	if (fn == const_HYPERBOLIC_FUNCTION_SINH || fn == const_HYPERBOLIC_FUNCTION_COSH) && q+n > 5 {
		return finalizeOverflow_ctxnull(neg, rounding, ctxnull)
	}
	if r, ok := fixedPointHyperbolic(fn, neg, c, q, rounding, ctxnull); ok {
		return r
	}
	return base2FloatHyperbolic(fn, neg, c, q, rounding, ctxnull)
}

func d128_sinh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_SINH, x, rounding, ctxnull)
}
func d128_sinh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_SINH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_sinh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_SINH, x, rnd, nil)
}
func d128_sinh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_SINH, x, ctx.round, ctx)
}

func d128_cosh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_COSH, x, rounding, ctxnull)
}
func d128_cosh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_COSH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_cosh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_COSH, x, rnd, nil)
}
func d128_cosh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_COSH, x, ctx.round, ctx)
}

func d128_tanh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_TANH, x, rounding, ctxnull)
}
func d128_tanh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_TANH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_tanh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_TANH, x, rnd, nil)
}
func d128_tanh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_TANH, x, ctx.round, ctx)
}

func d128_asinh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ASINH, x, rounding, ctxnull)
}
func d128_asinh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ASINH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_asinh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ASINH, x, rnd, nil)
}
func d128_asinh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ASINH, x, ctx.round, ctx)
}

func d128_acosh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ACOSH, x, rounding, ctxnull)
}
func d128_acosh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ACOSH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_acosh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ACOSH, x, rnd, nil)
}
func d128_acosh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ACOSH, x, ctx.round, ctx)
}

func d128_atanh_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ATANH, x, rounding, ctxnull)
}
func d128_atanh_tte(x d128) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ATANH, x, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_atanh_rnd(x d128, rnd round) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ATANH, x, rnd, nil)
}
func d128_atanh_ctx(x d128, ctx *context) d128 {
	return hyperbolicImpl(const_HYPERBOLIC_FUNCTION_ATANH, x, ctx.round, ctx)
}
