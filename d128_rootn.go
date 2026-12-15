// IEEE 754-2019 Section 9.2 rootn(x, n) = x^(1/n) for an integer n != 0. n = 1 is x
// itself, n = 2 a square root and n = -1 a reciprocal: one correctly rounded operation
// each. Any other n is computed in multiple precision to as many digits as the rounding
// needs (multi_precision_elementary.go, Go's math/decimal method), then rounded once:
// correctly rounded in every rounding direction. An exact root takes the preferred
// exponent floor(Q(x) / n).
//
// In Go: n is int, 64 bits, and every value of it is valid (the multiple-precision path
// takes |n| as a uint64).

package decimal128

var const_D128_ROOTN_ONE = d128_fromInt64(1)

func d128_rootn_tte(x d128, n int) d128 {
	return d128_rootn_rnd_ctxnull(x, n, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_rootn_rnd(x d128, n int, rnd round) d128 { return d128_rootn_rnd_ctxnull(x, n, rnd, nil) }
func d128_rootn_ctx(x d128, n int, ctx *context) d128 {
	return d128_rootn_rnd_ctxnull(x, n, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 rootn(x, n) = x^(1/n) for integer n != 0: correctly
// rounded in every rounding direction.
func d128_rootn_rnd_ctxnull(x d128, n int, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_rootn_rnd_ctxnull(x, n, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if n == 0 {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeRootnBadArgs, const_D128_QNAN0)
	}
	xSign := d128_signFlag(x)
	nIsOdd := (n & 1) != 0

	if d128_isFIN(x) {
		if d128_isZER(x) {
			// rootn(±0, n): n < 0 → ±∞ (divideByZero); n > 0 → ±0. Sign carries
			// only for odd n.
			resultSign := nIsOdd && xSign
			if n < 0 {
				return ctxSignalDivByZero_ctxnull(ctxnull, resultSign)
			}
			return d128_zero(resultSign, 0)
		}
		// Finite non-zero.
		if xSign && !nIsOdd {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeRootnBadArgs, const_D128_QNAN0) // even root of a negative
		}
		return rootnFNZ(x, n, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	// x = ±∞.
	if xSign && nIsOdd {
		if n < 0 {
			return d128_zero(true, 0)
		}
		return const_D128_NEG_INFINITY // -∞, odd n
	}
	if xSign {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeRootnBadArgs, const_D128_QNAN0) // -∞, even n
	}
	if n < 0 {
		return d128_zero(false, 0)
	}
	return const_D128_POS_INFINITY // +∞
}

func rootnFNZ(x d128, n int, rounding round, ctxnull *context) d128 {
	switch n {
	case 1:
		return x
	case 2:
		return d128_sqrt_rnd_ctxnull(x, rounding, ctxnull)
	case -1:
		return d128_divide_rnd_ctxnull(const_D128_ROOTN_ONE, x, rounding, ctxnull)
	}
	return roundUnroundedResult_ctxnull(multiPrecisionRootn128(unpackedFromD128(x), int64(n)), rounding, ctxnull)
}
