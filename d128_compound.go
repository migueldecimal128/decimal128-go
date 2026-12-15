// IEEE 754-2019 Section 9.2 compound(x, n) = (1+x)^n, Go's math/decimal Compound: the
// special cases and the exact powers decided from the coefficients, and the rest
// computed in multiple precision (multi_precision_elementary.go) and rounded once, so
// that the results are Go's bit for bit under ties to even. Go rounds only to nearest
// with ties to even; the other rounding directions round the same 37 digits and sticky
// bit, which serve any direction. The flags are the port's: an x below -1 (and -inf)
// is an invalid operation, -1 to a negative power a division by zero, and the rounding
// signals inexact, overflow and underflow.
//
// In Go: n is int, 64 bits, and every value of it is valid (the multiple-precision path
// takes |n| as a uint64).

package decimal128

func d128_compound_tte(x d128, n int) d128 {
	return d128_compound_rnd_ctxnull(x, n, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_compound_rnd(x d128, n int, rnd round) d128 {
	return d128_compound_rnd_ctxnull(x, n, rnd, nil)
}
func d128_compound_ctx(x d128, n int, ctx *context) d128 {
	return d128_compound_rnd_ctxnull(x, n, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 compound(x, n) = (1 + x)^n for x >= -1 and integer n:
// correctly rounded in every rounding direction.
func d128_compound_rnd_ctxnull(x d128, n int, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_compound_rnd_ctxnull(x, n, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNAN(x) {
		// compound(x, 0) is 1 for a quiet NaN (IEEE 754-2019 Section 9.2).
		if n == 0 && d128_isQNAN(x) {
			return d128_fromInt64(1)
		}
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	dx := unpackedFromD128(x)
	r := multiPrecisionCompound128(dx, int64(n))
	switch r.value.kind {
	case unpackedNaN:
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeCompoundXLtNegOne, const_D128_QNAN0)
	case unpackedInfinity:
		if dx.kind == unpackedFinite {
			return ctxSignalDivByZero_ctxnull(ctxnull, false) // (1 + -1)^(n<0)
		}
		return const_D128_POS_INFINITY // (1 + inf)^(n>0)
	}
	// The coefficient has 37 digits when sticky is set, so the rounding drops at least
	// three and the fraction below its last digit only breaks a tie among them.
	return roundUnroundedResult_ctxnull(r, rounding, ctxnull)
}
