// IEEE 754-2019 Section 9.2 powr(x, y) = x^y as exp(y log(x)): no negative x, and its own
// special cases (9.2.1); otherwise pow, correctly rounded in every rounding direction, an
// exact result with the preferred exponent floor(y Q(x)).
//
// Ported from decimal128-c (core/src/D128Powr.c). Its domain excludes negative x, and its
// special cases are its own (9.2.1). For a finite x above zero and a finite nonzero y it
// is pow, whose value and preferred exponent floor(y Q(x)) it shares.

package decimal128

var const_D128_POWR_ONE = d128_fromInt64(1)

func powrInvalid(ctxnull *context) d128 {
	return ctxSignalInvalidOperation_ctxnull(ctxnull, causePowerOfNegBaseNonIntegerExponent, const_D128_QNAN0)
}

func d128_powr_tte(x, y d128) d128            { return d128_powr_rnd_ctxnull(x, y, const_ROUND_TIES_TO_EVEN, nil) }
func d128_powr_rnd(x, y d128, rnd round) d128 { return d128_powr_rnd_ctxnull(x, y, rnd, nil) }
func d128_powr_ctx(x, y d128, ctx *context) d128 {
	return d128_powr_rnd_ctxnull(x, y, ctx.round, ctx)
}

func d128_powr_rnd_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_powr_rnd_ctxnull(x, y, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	// powr(qNaN, y) and powr(x, qNaN) are qNaN; a signaling NaN signals invalid.
	if d128_isNAN(x) || d128_isNAN(y) {
		return ctxNanOperand2_ctxnull(ctxnull, x, y)
	}
	xZero, xInf := d128_isZER(x), d128_isINF(x)
	if d128_signFlag(x) && !xZero {
		return powrInvalid(ctxnull) // x < 0, -inf included
	}
	if d128_isZER(y) {
		// powr(±0, ±0) and powr(+inf, ±0) are invalid; powr(x, ±0) is 1 for finite x > 0.
		if xZero || xInf {
			return powrInvalid(ctxnull)
		}
		return d128_fromInt64(1)
	}
	yNeg, yInf := d128_signFlag(y), d128_isINF(y)
	if xZero {
		if yNeg {
			// powr(±0, -inf) is +inf; powr(±0, y) for finite y < 0 is +inf, a pole:
			// divideByZero.
			if yInf {
				return const_D128_POS_INFINITY
			}
			return ctxSignalDivByZero_ctxnull(ctxnull, false)
		}
		// powr(±0, y) is +0 for y > 0: exact, with the preferred exponent floor(y Q(x))
		// for a finite y.
		if yInf {
			return d128_zero(false, 0)
		}
		e := multiPrecisionPreferredPowerExponent(unpackedFromD128(y), d128_qExp(x))
		return d128_zero(false, int(e)) // within ±2^24 + 1; d128_zero clamps it to the range
	}
	if xInf {
		if yInf && !yNeg {
			return const_D128_POS_INFINITY
		}
		if yNeg {
			return d128_zero(false, 0)
		}
		return const_D128_POS_INFINITY
	}
	// x is finite and above zero.
	if yInf {
		cmp := cmpMagFnzFnz(x, const_D128_POWR_ONE)
		if cmp == 0 {
			return powrInvalid(ctxnull) // powr(+1, ±inf)
		}
		if (cmp < 0) == yNeg {
			return const_D128_POS_INFINITY
		}
		return d128_zero(false, 0)
	}
	return d128_pow_rnd_ctxnull(x, y, rounding, ctxnull)
}
