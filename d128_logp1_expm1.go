// IEEE 754-2019 Section 9.2 logp1, log2p1, log10p1, expm1, exp2m1 and exp10m1: ln(1 + x),
// log2(1 + x), log10(1 + x), e^x - 1, 2^x - 1 and 10^x - 1. A finite non-zero x is computed in
// fixed point first (fixed_point_elementary.go, decimal128-c-libbid's method), which
// decides nearly every result; the rest are computed in multiple precision to as many
// digits as the rounding needs (multi_precision_elementary.go, Go's math/decimal
// method). Either way the result is rounded once: correctly rounded in every rounding
// direction. The exact results are log2(1 + x) = k for 1 + x = 2^k, log10(1 + x) = k
// for 1 + x = 10^k, and 2^k - 1 and 10^k - 1 for an integer k when 34 digits hold them.

package decimal128

var const_D128_EXP10M1_OVERFLOW = d128_fromInt64(6200)
var const_D128_EXP2M1_OVERFLOW = d128_fromInt64(21000)

var const_D128_LOGP1_ONE = d128_fromInt64(1)

const (
	const_LOGP1_BASE_E  = 0
	const_LOGP1_BASE_2  = 2
	const_LOGP1_BASE_10 = 10
)

// MARK: - logp1 / log2p1 / log10p1 ladders

func d128_logp1_tte(x d128) d128               { return d128_logp1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_logp1_rnd(x d128, rnd round) d128    { return d128_logp1_rnd_ctxnull(x, rnd, nil) }
func d128_logp1_ctx(x d128, ctx *context) d128 { return d128_logp1_rnd_ctxnull(x, ctx.round, ctx) }

// IEEE 754-2019 Section 9.2 logp1(x) = ln(1 + x), with one final rounding:
// accurate for x near 0, where ln(1 + x) composed in decimal128 loses digits.
// Correctly rounded in every rounding direction.
func d128_logp1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_logp1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return logP1Dispatch(x, const_LOGP1_BASE_E, rounding, ctxnull)
}

func d128_log2p1_tte(x d128) d128               { return d128_log2p1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_log2p1_rnd(x d128, rnd round) d128    { return d128_log2p1_rnd_ctxnull(x, rnd, nil) }
func d128_log2p1_ctx(x d128, ctx *context) d128 { return d128_log2p1_rnd_ctxnull(x, ctx.round, ctx) }
func d128_log2p1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_log2p1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return logP1Dispatch(x, const_LOGP1_BASE_2, rounding, ctxnull)
}

func d128_log10p1_tte(x d128) d128               { return d128_log10p1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_log10p1_rnd(x d128, rnd round) d128    { return d128_log10p1_rnd_ctxnull(x, rnd, nil) }
func d128_log10p1_ctx(x d128, ctx *context) d128 { return d128_log10p1_rnd_ctxnull(x, ctx.round, ctx) }
func d128_log10p1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_log10p1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	return logP1Dispatch(x, const_LOGP1_BASE_10, rounding, ctxnull)
}

// MARK: - expm1 / exp2m1 / exp10m1 ladders

func d128_expm1_tte(x d128) d128               { return d128_expm1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_expm1_rnd(x d128, rnd round) d128    { return d128_expm1_rnd_ctxnull(x, rnd, nil) }
func d128_expm1_ctx(x d128, ctx *context) d128 { return d128_expm1_rnd_ctxnull(x, ctx.round, ctx) }
func d128_expm1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_expm1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFIN(x) {
		if d128_isZER(x) {
			return x // expm1(±0) = ±0
		}
		return expM1FNZ(x, rounding, ctxnull)
	}
	return expM1NonFinite(x, ctxnull)
}

func d128_exp2m1_tte(x d128) d128               { return d128_exp2m1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_exp2m1_rnd(x d128, rnd round) d128    { return d128_exp2m1_rnd_ctxnull(x, rnd, nil) }
func d128_exp2m1_ctx(x d128, ctx *context) d128 { return d128_exp2m1_rnd_ctxnull(x, ctx.round, ctx) }
func d128_exp2m1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_exp2m1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFIN(x) {
		if d128_isZER(x) {
			return x // exp2m1(±0) = ±0
		}
		return exp2M1FNZ(x, rounding, ctxnull)
	}
	return expM1NonFinite(x, ctxnull)
}

func d128_exp10m1_tte(x d128) d128               { return d128_exp10m1_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_exp10m1_rnd(x d128, rnd round) d128    { return d128_exp10m1_rnd_ctxnull(x, rnd, nil) }
func d128_exp10m1_ctx(x d128, ctx *context) d128 { return d128_exp10m1_rnd_ctxnull(x, ctx.round, ctx) }
func d128_exp10m1_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_exp10m1_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFIN(x) {
		if d128_isZER(x) {
			return x // exp10m1(±0) = ±0
		}
		return exp10M1FNZ(x, rounding, ctxnull)
	}
	return expM1NonFinite(x, ctxnull)
}

// MARK: - Special values (IEEE 754-2019 §9.2, LP-6)

// Log family: -1 -> -inf with divideByZero; below -1 (and -inf) -> invalid; +inf -> +inf.
func logP1Dispatch(x d128, base int, rounding round, ctxnull *context) d128 {
	if d128_isFIN(x) {
		if d128_isZER(x) {
			return x // ±0, sign and exponent kept
		}
		if d128_signFlag(x) {
			cmp := cmpMagFnzFnz(x, const_D128_LOGP1_ONE)
			if cmp == 0 {
				return ctxSignalDivByZero_ctxnull(ctxnull, true)
			}
			if cmp > 0 {
				return ctxSignalInvalidOperation_ctxnull(ctxnull, causeLogOfNegNumber, const_D128_QNAN0)
			}
		}
		return logP1FNZ(x, base, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeLogOfNegNumber, const_D128_QNAN0)
	}
	return const_D128_POS_INFINITY
}

// Exp family: +inf -> +inf, -inf -> -1 exactly, NaN propagates.
func expM1NonFinite(x d128, ctxnull *context) d128 {
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return d128_fromInt64(-1)
	}
	return const_D128_POS_INFINITY
}

// MARK: - Log family

// ln(1 + x) / ln(base) for a finite non-zero x > -1.
func logP1FNZ(x d128, base int, rounding round, ctxnull *context) d128 {
	if r, ok := fixedPointLogOnePlus(x, base, rounding, ctxnull); ok {
		return r
	}
	return roundUnroundedResult_ctxnull(multiPrecisionLogOnePlus128(unpackedFromD128(x), base), rounding, ctxnull)
}

// MARK: - Exp family

// e^x - 1 for a finite non-zero x.
func expM1FNZ(x d128, rounding round, ctxnull *context) d128 {
	if !d128_signFlag(x) && d128_sciExp(x) >= 6 {
		return finalizeOverflow_ctxnull(false, rounding, ctxnull)
	}
	if r, ok := fixedPointExpMinusOne(x, const_FIXED_POINT_BASE_E, rounding, ctxnull); ok {
		return r
	}
	// x <= -10^6 is -1 and a little: the multiple-precision path says so without the
	// exponential.
	t := x
	if d128_sciExp(x) >= 6 {
		t = d128_fromInt64(-1000000)
	}
	return roundUnroundedResult_ctxnull(multiPrecisionExpMinusOne128(unpackedFromD128(t), const_LOGP1_BASE_E), rounding, ctxnull)
}

// 10^x - 1 for a finite non-zero x.
func exp10M1FNZ(x d128, rounding round, ctxnull *context) d128 {
	if !d128_signFlag(x) && cmpMagFnzFnz(x, const_D128_EXP10M1_OVERFLOW) > 0 {
		return finalizeOverflow_ctxnull(false, rounding, ctxnull) // x > 6200
	}
	if r, ok := fixedPointExpMinusOne(x, const_FIXED_POINT_BASE_10, rounding, ctxnull); ok {
		return r
	}
	// x <= -10^6 is -1 and a little, as for x = -10^6.
	t := x
	if d128_sciExp(x) >= 6 {
		t = d128_fromInt64(-1000000)
	}
	return roundUnroundedResult_ctxnull(multiPrecisionExpMinusOne128(unpackedFromD128(t), const_LOGP1_BASE_10), rounding, ctxnull)
}

// 2^x - 1 for a finite non-zero x.
func exp2M1FNZ(x d128, rounding round, ctxnull *context) d128 {
	if !d128_signFlag(x) && cmpMagFnzFnz(x, const_D128_EXP2M1_OVERFLOW) > 0 {
		return finalizeOverflow_ctxnull(false, rounding, ctxnull) // x > 21000: 2^x > 10^6321
	}
	if r, ok := fixedPointExpMinusOne(x, const_FIXED_POINT_BASE_2, rounding, ctxnull); ok {
		return r
	}
	// x <= -10^6 is -1 and a little, as for x = -10^6.
	t := x
	if d128_sciExp(x) >= 6 {
		t = d128_fromInt64(-1000000)
	}
	return roundUnroundedResult_ctxnull(multiPrecisionExpMinusOne128(unpackedFromD128(t), const_LOGP1_BASE_2), rounding, ctxnull)
}
