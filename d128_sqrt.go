// IEEE 754-2019 Section 5.4.1 squareRoot. The dispatch handles the special classes;
// the finite non-zero magnitude is computed by sqrtMagnitudeFnz_ctxnull as an exact
// integer square root in the unsigned-integer domain, which yields a correctly-rounded
// result for every input. An exact (perfect-square) result is then reduced toward the
// GDAS ideal exponent floor(Q/2).

package decimal128

func d128_sqrt_tte(x d128) d128            { return d128_sqrt_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_sqrt_rnd(x d128, rnd round) d128 { return d128_sqrt_rnd_ctxnull(x, rnd, nil) }
func d128_sqrt_ctx(x d128, ctx *context) d128 {
	return d128_sqrt_rnd_ctxnull(x, ctx.round, ctx)
}

func d128_sqrt_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_sqrt_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFIN(x) {
		if d128_isZER(x) {
			// §6.3: squareRoot(±0) = ±0, sign preserved; qExp = floor(Q/2).
			return d128_zero(d128_signFlag(x), d128_qExp(x)>>1)
		}
		if d128_signFlag(x) {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeSquareRootOfNegFiniteNonZero, const_D128_QNAN0)
		}
		return sqrtMagnitudeFnz_ctxnull(x, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeSquareRootOfNegInfinity, const_D128_QNAN0)
	}
	return const_D128_POS_INFINITY
}

// Square root of a positive, finite, non-zero value, correctly rounded.
//
// The coefficient is scaled to a 75-76 digit integer `R` (parity chosen so
// `(scaleUp - rQExp)` is even, keeping the exponent halving exact). Its exact
// integer floor root `s = floor(sqrtR)` then has 38 digits -- 34 for the result
// plus 4 guard digits -- and the exact remainder `rem = R - s^2` gives the
// residue for the final round. `R`, `s^2` and the Newton intermediates all
// stay below U256's 1.157*10^77 ceiling.
func sqrtMagnitudeFnz_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	f := sqrtFloorScaled(d128_u128(x), d128_qExp(x), d128_digitLen(x))
	result := finalize_256_ctxnull(false, f.resultQExp, f.s, f.residue, rounding, ctxnull)

	// GDAS ideal exponent floor(Q/2): reduce toward it ONLY for exact results
	// (a perfect square whose root fits in <=34 digits). Inexact results keep
	// full precision — their trailing zeros are significant.
	isExact := f.residue == const_RESIDUE_EXACT && isMultipleOfPow10_4(f.s)
	if isExact {
		maxToStrip := (d128_qExp(x) >> 1) - d128_qExp(result)
		if maxToStrip > 0 {
			return d128_stripTrailingZeros(result, maxToStrip)
		}
	}
	return result
}

// True iff `s` is divisible by 10^4. Since `s` is always exactly 38 digits,
// this holds exactly when its root reduces to <=34 significant digits.
func isMultipleOfPow10_4(s u256) bool {
	w := [4]uint64{uint64(s.dw0), uint64(s.dw1), uint64(s.dw2), uint64(s.dw3)}
	return wordsRemPow10(w[:], 4) == 0
}
