// exp(x) = e^x, exp2(x) = 2^x and exp10(x) = 10^x. A finite non-zero x is computed in
// fixed point first (fixed_point_elementary.go, decimal128-c-libbid's method), which
// decides nearly every result; the rest are computed in multiple precision to as many
// digits as the rounding needs (multi_precision_elementary.go, Go's math/decimal method).
// Either way the result is rounded once: correctly rounded in every rounding direction.
// 2^n for a whole number n is pown(2, n), exact when 34 digits hold it, and 10^n is
// exact; any other non-special result is irrational, hence inexact.

package decimal128

// --- exp ladder ---

func d128_exp_tte(x d128) d128            { return d128_exp_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_exp_rnd(x d128, rnd round) d128 { return d128_exp_rnd_ctxnull(x, rnd, nil) }
func d128_exp_ctx(x d128, ctx *context) d128 {
	return d128_exp_rnd_ctxnull(x, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 exp(x) = e^x: correctly rounded in every rounding
// direction.
func d128_exp_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_exp_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return expDispatch(x, const_FIXED_POINT_BASE_E, rounding, ctxnull)
}

// --- exp2 ladder ---

func d128_exp2_tte(x d128) d128            { return d128_exp2_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_exp2_rnd(x d128, rnd round) d128 { return d128_exp2_rnd_ctxnull(x, rnd, nil) }
func d128_exp2_ctx(x d128, ctx *context) d128 {
	return d128_exp2_rnd_ctxnull(x, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 exp2(x) = 2^x, correctly rounded.
func d128_exp2_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_exp2_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return expDispatch(x, const_FIXED_POINT_BASE_2, rounding, ctxnull)
}

// --- exp10 ladder ---

func d128_exp10_tte(x d128) d128            { return d128_exp10_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_exp10_rnd(x d128, rnd round) d128 { return d128_exp10_rnd_ctxnull(x, rnd, nil) }
func d128_exp10_ctx(x d128, ctx *context) d128 {
	return d128_exp10_rnd_ctxnull(x, ctx.round, ctx)
}

func d128_exp10_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_exp10_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return expDispatch(x, const_FIXED_POINT_BASE_10, rounding, ctxnull)
}

// --- dispatch ---

func expDispatch(x d128, base int, rounding round, ctxnull *context) d128 {
	if d128_isFIN(x) {
		if d128_isZER(x) {
			return d128_fromInt64(1) // exp(±0) = 1 exactly
		}
		// |x| >= 10^6: the result overflows (x > 0) or underflows to 0 (x < 0).
		if d128_sciExp(x) >= 6 {
			if d128_signFlag(x) {
				return finalizeUnderflowFullySwamped(false, rounding, ctxnull)
			}
			return finalizeOverflow_ctxnull(false, rounding, ctxnull)
		}
		var r unroundedResult
		switch base {
		case const_FIXED_POINT_BASE_2:
			// 2^n for a whole number n (below 10^6 in size) is pown(2, n): exact when 34
			// digits hold it, with the preferred exponent 0 or as near as they allow.
			if d128_isExactIntegral(x) {
				return d128_pown_rnd_ctxnull(d128_fromInt64(2), int(d128_toInt64TowardZero_ctxnull(x, nil)),
					rounding, ctxnull)
			}
			if fixed, ok := fixedPointExp2(x, rounding, ctxnull); ok {
				return fixed
			}
			r = multiPrecisionExp2_128(unpackedFromD128(x))
		case const_FIXED_POINT_BASE_10:
			if fixed, ok := fixedPointExp10(x, rounding, ctxnull); ok {
				return fixed
			}
			r = multiPrecisionExp10_128(unpackedFromD128(x))
		default:
			if fixed, ok := fixedPointExp(x, rounding, ctxnull); ok {
				return fixed
			}
			r = multiPrecisionExp128(unpackedFromD128(x))
		}
		return roundUnroundedResult_ctxnull(r, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return d128_zero(false, 0) // exp(−∞) = +0
	}
	return const_D128_POS_INFINITY // exp(+∞) = +∞
}
