// IEEE 754-2019 Section 9.2 pow(x, y): x raised to a decimal power. Integer exponents
// in int32 delegate to d128_pown; a larger integer y keeps x's sign iff y is odd
// (powHugeIntegerY). A finite non-zero x^y takes the fixed-point path first
// (d128_pow_fixed_point.go), which decides nearly every inexact result; the rest, and
// the exact results, are computed in multiple precision to as many digits as the
// rounding needs (multi_precision_elementary.go, Go's math/decimal method) and rounded
// once: correctly rounded in every rounding direction. An exact result takes the GDAS
// preferred exponent floor(y*Q(x)), an inexact one keeps all 34 digits (IEEE 754-2019
// Section 5.2).

package decimal128

import "math"

var const_D128_POW_ONE = d128_fromInt64(1)

// --- ladder ---

func d128_pow_tte(x, y d128) d128            { return d128_pow_rnd_ctxnull(x, y, const_ROUND_TIES_TO_EVEN, nil) }
func d128_pow_rnd(x, y d128, rnd round) d128 { return d128_pow_rnd_ctxnull(x, y, rnd, nil) }
func d128_pow_ctx(x, y d128, ctx *context) d128 {
	return d128_pow_rnd_ctxnull(x, y, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 pow(x, y): x raised to a decimal power. An integer
// y delegates to pown (or, beyond 32 bits, to powHugeIntegerY); the
// finite-nonzero core is correctly rounded in every rounding direction, and an
// exact result takes the GDAS preferred exponent floor(y * Q(x)).
func d128_pow_rnd_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_pow_rnd_ctxnull(x, y, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	// Integer exponent → pown. Covers y = 0 (→ 1 for any x), every integer
	// power, and zero/inf/nan bases with integer y (pown owns those classes).
	if d128_isExactIntegral(y) {
		n := d128_toInt64TowardZero_ctxnull(y, nil)
		if n > math.MinInt32 && n <= math.MaxInt32 {
			return d128_pown_rnd_ctxnull(x, int(n), rounding, ctxnull)
		}
		return powHugeIntegerY(x, y, rounding, ctxnull)
	}

	// NaN operands (y is not an exact integer here).
	if d128_isNAN(x) || d128_isNAN(y) {
		// pow(1, qNaN) = 1 with no exception (§9.2).
		if d128_isFNZ(x) && !d128_signFlag(x) && d128_isQNAN(y) && cmpMagFnzFnz(x, const_D128_POW_ONE) == 0 {
			return d128_fromInt64(1)
		}
		return ctxNanOperand2_ctxnull(ctxnull, x, y)
	}

	// x, y finite or infinite; y is non-integer (y may be ∞).
	if d128_isZER(x) {
		if d128_isINF(y) {
			// pow(±0, ±∞): y > 0 → +0, y < 0 → +∞ (no divideByZero, per §9.2).
			if d128_signFlag(y) {
				return const_D128_POS_INFINITY
			}
			return d128_zero(false, 0)
		}
		return powZerFnz(y, ctxnull)
	}
	if d128_isINF(x) {
		if d128_isINF(y) {
			return powFnzInf(x, y)
		}
		return powInfFnz(y)
	}
	// x finite non-zero.
	if d128_isINF(y) {
		return powFnzInf(x, y)
	}
	return powFnzFnz(x, y, rounding, ctxnull)
}

// pow(x, y) for an integer y outside pown's int32 window (|y| >= 2^31): x's sign
// survives iff y is odd (IEEE 754-2019 Section 9.2.1); +/-0 and +/-1 take pown's
// cohorts. A finite non-zero |x| != 1 is computed in multiple precision, as Go's
// math/decimal does: by pown for |y| < 2^62, else as e^(y ln |x|).
func powHugeIntegerY(x, y d128, rounding round, ctxnull *context) d128 {
	if d128_isNAN(x) {
		return ctxNanOperand2_ctxnull(ctxnull, x, y)
	}
	neg := d128_signFlag(x) && d128_isOddIntegral(y)
	yNeg := d128_signFlag(y)
	if d128_isZER(x) {
		if yNeg {
			return ctxSignalDivByZero_ctxnull(ctxnull, neg) // ±∞, divideByZero
		}
		return d128_zero(neg, d128_qExp(x)*9999) // pownZER's cohort (clamped)
	}
	if d128_isINF(x) {
		if yNeg {
			return d128_zero(neg, 0)
		}
		return d128_infinity(neg)
	}
	// |x| == 1: pown's cohort, clamp(y·Q(x), −33, 0); |y| >= 2^31 and Q(x) <= 0.
	if cmpMagFnzFnz(x, const_D128_POW_ONE) == 0 {
		q := 0
		if d128_qExp(x) < 0 && !yNeg {
			q = -33
		}
		return d128_oneWithQExp(neg, q)
	}
	// multiPrecisionPow128 gives x's sign to an odd y.
	return roundUnroundedResult_ctxnull(multiPrecisionPow128(unpackedFromD128(x), unpackedFromD128(y)), rounding, ctxnull)
}

// --- special classes (non-integer y) ---

// pow(+/-0, y), y finite non-integer. Sign is always positive (y can't be odd).
func powZerFnz(y d128, ctxnull *context) d128 {
	if d128_signFlag(y) {
		return ctxSignalDivByZero_ctxnull(ctxnull, false) // y < 0 → +∞, divideByZero
	}
	return d128_zero(false, 0) // y > 0 → +0
}

// pow(+/-inf, y), y finite non-integer.
func powInfFnz(y d128) d128 {
	if d128_signFlag(y) {
		return d128_zero(false, 0) // y < 0 → +0
	}
	return const_D128_POS_INFINITY // y > 0 → +∞
}

// pow(x, +/-inf), x finite non-zero or +/-inf.
func powFnzInf(x, y d128) d128 {
	if d128_isFNZ(x) && cmpMagFnzFnz(x, const_D128_POW_ONE) == 0 {
		return d128_fromInt64(1) // pow(±1, ±∞) = 1
	}
	xLessThanOne := d128_isFNZ(x) && d128_sciExp(x) < 0
	yNeg := d128_signFlag(y)
	if xLessThanOne != yNeg {
		return d128_zero(false, 0)
	}
	return const_D128_POS_INFINITY
}

// --- finite non-zero core ---

func powFnzFnz(x, y d128, rounding round, ctxnull *context) d128 {
	// Negative base with non-integer exponent → invalid.
	if d128_signFlag(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causePowerOfNegBaseNonIntegerExponent, const_D128_QNAN0)
	}
	// Fixed point first (decimal128-c-libbid's method): it decides nearly every result.
	// What it leaves (exact results, which take the preferred exponent; results within
	// its error of a rounding boundary; the ends of the range) takes the multiple-
	// precision path.
	if r, ok := d128_powFixedPoint(x, y, rounding, ctxnull); ok {
		return r
	}
	return roundUnroundedResult_ctxnull(multiPrecisionPow128(unpackedFromD128(x), unpackedFromD128(y)), rounding, ctxnull)
}

// --- integrality predicates ---

// True iff x is an exact integer (a finite value with no fractional part).
func d128_isExactIntegral(x d128) bool {
	if !d128_isFIN(x) {
		return false
	}
	if d128_isZER(x) {
		return true
	}
	q := d128_qExp(x)
	if q >= 0 {
		return true
	}
	drop := -q
	digitLen := d128_digitLen(x)
	if drop >= digitLen {
		return false // |x| < 1, nonzero
	}
	qr := div_128_pow10_q128res(d128_u128(x), drop)
	return qr.residue == const_RESIDUE_EXACT
}

// True iff x is an odd integer. The caller guarantees x is an exact integer.
func d128_isOddIntegral(x d128) bool {
	q := d128_qExp(x)
	if q > 0 {
		return false // a multiple of 10
	}
	c := d128_u128(x)
	if q == 0 {
		return (c.dw0 & 1) != 0
	}
	qr := div_128_pow10_q128res(c, -q)
	return (qr.quotDw0 & 1) != 0
}
