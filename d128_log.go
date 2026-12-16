// Natural log and base-10 log. A finite x above zero is computed in fixed point first
// (fixed_point_elementary.go, decimal128-c-libbid's method), which decides nearly every
// result; the rest are computed in multiple precision to as many digits as the rounding
// needs (multi_precision_elementary.go, Go's math/decimal method). Either way the result
// is rounded once: correctly rounded in every rounding direction.

package decimal128

// --- ln ladder ---

func d128_ln_tte(x d128) d128            { return d128_ln_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_ln_rnd(x d128, rnd round) d128 { return d128_ln_rnd_ctxnull(x, rnd, nil) }
func d128_ln_ctx(x d128, ctx *context) d128 {
	return d128_ln_rnd_ctxnull(x, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 log(x), the natural logarithm: correctly rounded in
// every rounding direction.
func d128_ln_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_ln_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return logDispatch(x, false, rounding, ctxnull)
}

// --- log10 ladder ---

func d128_log10_tte(x d128) d128            { return d128_log10_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_log10_rnd(x d128, rnd round) d128 { return d128_log10_rnd_ctxnull(x, rnd, nil) }
func d128_log10_ctx(x d128, ctx *context) d128 {
	return d128_log10_rnd_ctxnull(x, ctx.round, ctx)
}

func d128_log10_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_log10_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return logDispatch(x, true, rounding, ctxnull)
}

// --- dispatch (IEEE 754-2019 §9.2 special cases) ---

// The IEEE 754-2019 Section 9.2 special cases of log and log10 (zero,
// negative, NaN, infinity, and log10 of an exact power of ten); any other
// finite x goes to logImplFNZ.
func logDispatch(x d128, isLog10 bool, rounding round, ctxnull *context) d128 {
	if d128_isFIN(x) {
		if d128_isZER(x) {
			// log(±0) = −∞, signalling division-by-zero.
			return ctxSignalDivByZero_ctxnull(ctxnull, true)
		}
		if d128_signFlag(x) {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeLogOfNegNumber, const_D128_QNAN0)
		}
		if isLog10 && isExactPowerOf10(x) {
			// log10(10^n) = n exactly — no rounding, no inexact flag.
			return d128_fromInt64(d128_sciExp(x))
		}
		return logImplFNZ(x, isLog10, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeLogOfNegNumber, const_D128_QNAN0)
	}
	return const_D128_POS_INFINITY // log(+∞) = +∞
}

// --- magnitude ---

// ln(x) or log10(x) for a finite x above zero, rounded once into D128. ln(1) = 0 is
// the one exact natural log; log10's exact results take the fast path above.
func logImplFNZ(x d128, isLog10 bool, rounding round, ctxnull *context) d128 {
	base := const_FIXED_POINT_BASE_E
	if isLog10 {
		base = const_FIXED_POINT_BASE_10
	}
	if r, ok := fixedPointLog(x, base, rounding, ctxnull); ok {
		return r
	}
	return roundUnroundedResult_ctxnull(multiPrecisionLog128(unpackedFromD128(x), isLog10), rounding, ctxnull)
}

// True iff x is exactly an integer power of ten (1*10^n) -- the log10 fast path.
func isExactPowerOf10(x d128) bool {
	digitLen := d128_digitLen(x)
	c := d128_u128(x)
	return cmp_int_128x128_pow10(c.dw0, c.dw1, digitLen-1) == 0
}
