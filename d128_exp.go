// exp(x) = e^x and exp10(x) = 10^x. A finite non-zero x is computed in fixed point
// first (fixed_point_elementary.go, decimal128-c-libbid's method), which decides nearly
// every result; the rest are computed in multiple precision to as many digits as the
// rounding needs (multi_precision_elementary.go, Go's math/decimal method). Either way
// the result is rounded once: correctly rounded in every rounding direction.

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
	return expDispatch(x, false, rounding, ctxnull)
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
	return expDispatch(x, true, rounding, ctxnull)
}

// --- dispatch ---

func expDispatch(x d128, isExp10 bool, rounding round, ctxnull *context) d128 {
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
		var fixed d128
		var ok bool
		if isExp10 {
			fixed, ok = fixedPointExp10(x, rounding, ctxnull)
		} else {
			fixed, ok = fixedPointExp(x, rounding, ctxnull)
		}
		if ok {
			return fixed
		}
		d := unpackedFromD128(x)
		var r unroundedResult
		if isExp10 {
			r = multiPrecisionExp10_128(d)
		} else {
			r = multiPrecisionExp128(d)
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
