// IEEE 754-2019 Section 5.6.1 comparison: the quiet and signaling tri-state cores over
// Comparison754, the int boundary shims (`d128_comparePartial`,
// `d128_comparePartialSignaling`), the FNZ magnitude compare `cmpMagFnzFnz` (shared
// with the other operations) with its binary-exponent bracket pre-check, and the
// Boolean comparison predicates, each in a quiet and a `_ctx` form. NaN operands yield
// UNORDERED; the quiet cores signal invalid only on sNaN, the signaling cores on any
// NaN.

package decimal128

import "math/bits"

// --- tri-state cores ---

// IEEE 754 quiet compare core. NaN operands yield `.unordered`.
// Signaling NaNs do not signal under `Quiet` (flags discarded).
func comparePartialQuiet754(x, y d128) comparison754 {
	if bothFinite(x, y) {
		return compareFinFin(x, y)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		return const_CMP754_UNORDERED
	}
	return compareNonFinite(x, y)
}

// IEEE 754 signaling compare core. Same as `comparePartialQuiet754` but signals
// invalid on any NaN (quiet or signaling). Under `Quiet`, signaling is a no-op.
func comparePartialSignaling754(x, y d128) comparison754 {
	if bothFinite(x, y) {
		return compareFinFin(x, y)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		signalInvalidCompare_quiet()
		return const_CMP754_UNORDERED
	}
	return compareNonFinite(x, y)
}

// --- one-word operands ---

// Whether x and y are both finite with one-word coefficients: their high words hold
// only the exponent and the sign. An infinity or a NaN has bits set there.
func bothOneWord(x, y d128) bool {
	return ((x.ubdHi64 | y.ubdHi64) & ((1 << 49) - 1)) == 0
}

// Whether x and y have equal high words that hold no coefficient bits (the test of
// d128_add_tte's inline entry): finite, one-word, the same sign and exponent.
func sameHighWordOneWord(x, y d128) bool {
	return ((x.ubdHi64 ^ y.ubdHi64) | (x.ubdHi64 << 15)) == 0
}

// The comparison code for x and y whose high words are equal and hold no coefficient
// bits: the same sign and exponent, one-word coefficients. The coefficients compare
// as they are, reversed for a negative sign (two zeros of one sign are equal).
func compareSameHighWord(x, y d128) comparison754 {
	_, below := bits.Sub64(uint64(x.ubdLo64), uint64(y.ubdLo64), 0)
	_, above := bits.Sub64(uint64(y.ubdLo64), uint64(x.ubdLo64), 0)
	negative := int(x.ubdHi64>>49) & 1
	order := int(above) - int(below)
	return const_CMP754_EQ + (order ^ -negative) + negative
}

// comparePartial754Slow is the compare past the inline test, for the quiet and the
// signaling entries without a context alike: without a context the signaling
// compare's only extra step, signalInvalidCompare_quiet, is empty.
// For one-word operands a zero or differing signs decide at once; otherwise the
// coefficient of the operand with the larger exponent is scaled by 10^gap, gap
// capped at 19 (a larger gap with a nonzero coefficient decides by itself), and
// compared with the other after one 64-by-64-bit multiply, the result chosen without
// branches (go-decimal's ubdCmpWord). Everything else takes the general core.
//
// Go cannot force code inline, and the word path is far over the inliner's budget,
// so it is written out here rather than called, and one function serves both entries:
// a one-word compare that fails the inline test makes this one call. Out of line,
// like d128_add_slow_tte.
//
//go:noinline
func comparePartial754Slow(x, y d128) comparison754 {
	if sameHighWordOneWord(x, y) {
		return compareSameHighWord(x, y)
	}
	if bothOneWord(x, y) {
		xNegative := int(x.ubdHi64>>49) & 1
		yNegative := int(y.ubdHi64>>49) & 1
		if x.ubdLo64 == 0 || y.ubdLo64 == 0 || xNegative != yNegative {
			// A zero or the signs decide: x's signed sense, -1, 0 or 1, against y's.
			xSense, ySense := 0, 0
			if x.ubdLo64 != 0 {
				xSense = 1 - 2*xNegative
			}
			if y.ubdLo64 != 0 {
				ySense = 1 - 2*yNegative
			}
			return const_CMP754_EQ + signBitOf(xSense > ySense) - signBitOf(xSense < ySense)
		}
		// Both nonzero, one sign.
		xCoefficient := uint64(x.ubdLo64)
		yCoefficient := uint64(y.ubdLo64)
		gap := int(x.ubdHi64>>50) - int(y.ubdHi64>>50)
		swapped := gap >> 63 // all ones if x has the smaller exponent, and y is scaled
		difference := (xCoefficient ^ yCoefficient) & uint64(swapped)
		scaled := xCoefficient ^ difference
		other := yCoefficient ^ difference
		gapMagnitude := (gap ^ swapped) - swapped
		over := gapMagnitude - 19
		capped := 19 + (over & (over >> 63)) // min(gapMagnitude, 19), without a branch
		// No bounds check: the index is masked, and a no-op mask for a gap of at most 19.
		high, low := bits.Mul64(scaled, uint64(const_POW10[(capped<<1)&const_POW10_BCE]))
		// A gap above 19 with a nonzero scaled coefficient: the scaled one is larger.
		far := (uint64(-over) >> 63) & ((scaled | -scaled) >> 63)
		_, below := bits.Sub64(low, other, 0)
		_, above := bits.Sub64(other, low, 0)
		beyond := ((high | -high) >> 63) | far
		order := int(above|beyond) - int(below&^beyond)
		order = (order ^ swapped) - swapped      // reversed if the operands were swapped
		order = (order ^ -xNegative) + xNegative // reversed for negative operands
		return const_CMP754_EQ + order
	}
	// The general core's dispatch, written out here so that a two-word or non-finite
	// pair makes no call more than it did before the word path: Go does not inline
	// comparePartialQuiet754 (cost 283) into this function. Without a context the
	// quiet and signaling compares do the same (signalInvalidCompare_quiet is empty).
	if bothFinite(x, y) {
		return compareFinFin(x, y)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		return const_CMP754_UNORDERED
	}
	return compareNonFinite(x, y)
}

// The quiet core for the entries without a context: only the same sign and exponent
// with one-word coefficients is decided before the call, the rest past it. The test
// and the call do not both fit Go's inlining budget, so the test is the slow
// function's first (see comparePartial754Slow) and this wrapper is the call.
func comparePartialQuiet754WithWordPath(x, y d128) comparison754 {
	return comparePartial754Slow(x, y)
}

// The signaling core for the entries without a context, as the quiet one.
func comparePartialSignaling754WithWordPath(x, y d128) comparison754 {
	return comparePartial754Slow(x, y)
}

// --- Int boundary (quiet) ---

// IEEE 754 quiet compare. Returns a `CMP754_*` code; NaN operands yield
// `CMP754_UNORDERED`.
func d128_comparePartial(x, y d128) int { return comparePartialQuiet754WithWordPath(x, y) }

// IEEE 754 signaling compare. As `d128_comparePartial`, but signals invalid on any
// NaN. Returns a `CMP754_*` code.
func d128_comparePartialSignaling(x, y d128) int {
	return comparePartialSignaling754WithWordPath(x, y)
}

// Magnitude compare of two finite-nonzero values: -1 / 0 / +1. Shared with the
// add and subtract cores.
func cmpMagFnzFnz(x, y d128) int {
	verify("", func() bool { return d128_isFNZ(x) && d128_isFNZ(y) })
	qDelta := d128_qExp(x) - d128_qExp(y)
	if qDelta >= 34 {
		return 1
	}
	if qDelta <= -34 {
		return -1
	}
	xCoeff := d128_u128(x)
	yCoeff := d128_u128(y)
	xBitLen := bitLen_int_128(xCoeff.dw0, xCoeff.dw1)
	yBitLen := bitLen_int_128(yCoeff.dw0, yCoeff.dw1)
	xDigitLen := digitLen_int_128_withBitLen(xCoeff.dw0, xCoeff.dw1, xBitLen)
	yDigitLen := digitLen_int_128_withBitLen(yCoeff.dw0, yCoeff.dw1, yBitLen)
	cmpBExp := compareBExpMagnitudeFnzFnz(d128_qExp(x), xBitLen, xDigitLen, d128_qExp(y), yBitLen, yDigitLen)
	if cmpBExp != 0 {
		return cmpBExp
	}
	xAligned := xCoeff
	yAligned := yCoeff
	// |qDelta| is bounded by digitLen_max (34 for decimal128) because sciExps
	// match, so qDelta = digitLen_y - digitLen_x. The binary-bracket pre-check
	// makes typical qDelta small but doesn't tighten this worst-case bound.
	if qDelta > 0 {
		xAligned = mulPow10_128_128(xAligned.dw0, xAligned.dw1, qDelta)
	} else if qDelta < 0 {
		yAligned = mulPow10_128_128(yAligned.dw0, yAligned.dw1, -qDelta)
	}
	return cmp_int_128x128(xAligned.dw0, xAligned.dw1, yAligned.dw0, yAligned.dw1)
}

func compareBExpMagnitudeFnzFnz(xQExp, xBitLen, xDigitLen, yQExp, yBitLen, yDigitLen int) int {
	xE := eExpFnz(xQExp, xDigitLen)
	yE := eExpFnz(yQExp, yDigitLen)
	if xE != yE {
		return ((xE - yE) >> 63) | 1 // -1 or 1
	}
	if calcBExpMin(xBitLen, xQExp) > calcBExpMax(yBitLen, yQExp) {
		return 1
	}
	if calcBExpMax(xBitLen, xQExp) < calcBExpMin(yBitLen, yQExp) {
		return -1
	}
	return 0
}

func eExpFnz(qExp, digitLen int) int {
	verify("", func() bool { return digitLen > 0 })
	return qExp + digitLen - 1
}

// --- quiet Boolean predicates (11) ---
//
// The predicates true on two codes test a range of codes, not two equalities: one
// comparison fewer keeps them, and Decimal128's methods over them, inside Go's
// inlining budget.

func d128_isEqual(x, y d128) bool { return comparePartialQuiet754WithWordPath(x, y) == const_CMP754_EQ }
func d128_isNotEqual(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) != const_CMP754_EQ
}
func d128_isLess(x, y d128) bool { return comparePartialQuiet754WithWordPath(x, y) == const_CMP754_LT }

func d128_isLessEqual(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) <= const_CMP754_EQ // LT or EQ
}
func d128_isGreater(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) == const_CMP754_GT
}

func d128_isGreaterEqual(x, y d128) bool {
	return uint(comparePartialQuiet754WithWordPath(x, y)-const_CMP754_EQ) <= 1 // EQ or GT
}
func d128_isUnordered(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) == const_CMP754_UNORDERED
}
func d128_isOrdered(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) != const_CMP754_UNORDERED
}

// `not(x > y)` -- true when `x <= y` or unordered. Distinct from
// `isLessEqual` because NaN cases differ: this returns true on
// unordered, the other false.
func d128_isNotGreater(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) != const_CMP754_GT
}

// `not(x < y)` -- true when `x >= y` or unordered.
func d128_isNotLess(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) != const_CMP754_LT
}

// True when `x > y` or unordered.
func d128_isGreaterUnordered(x, y d128) bool {
	return comparePartialQuiet754WithWordPath(x, y) >= const_CMP754_GT // GT or UNORDERED
}

// True when `x < y` or unordered.
func d128_isLessUnordered(x, y d128) bool {
	return uint(comparePartialQuiet754WithWordPath(x, y)-const_CMP754_EQ) > 1 // LT or UNORDERED
}

// --- signaling Boolean predicates (11) — quiet-path no-op, same values ---

func d128_isEqualSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) == const_CMP754_EQ
}
func d128_isNotEqualSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) != const_CMP754_EQ
}
func d128_isLessSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) == const_CMP754_LT
}

func d128_isLessEqualSignaling(x, y d128) bool {
	r := comparePartialSignaling754WithWordPath(x, y)
	return r == const_CMP754_LT || r == const_CMP754_EQ
}
func d128_isGreaterSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) == const_CMP754_GT
}

func d128_isGreaterEqualSignaling(x, y d128) bool {
	r := comparePartialSignaling754WithWordPath(x, y)
	return r == const_CMP754_GT || r == const_CMP754_EQ
}
func d128_isUnorderedSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) == const_CMP754_UNORDERED
}
func d128_isOrderedSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) != const_CMP754_UNORDERED
}
func d128_isNotGreaterSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) != const_CMP754_GT
}
func d128_isNotLessSignaling(x, y d128) bool {
	return comparePartialSignaling754WithWordPath(x, y) != const_CMP754_LT
}
func d128_isGreaterUnorderedSignaling(x, y d128) bool {
	r := comparePartialSignaling754WithWordPath(x, y)
	return r == const_CMP754_GT || r == const_CMP754_UNORDERED
}
func d128_isLessUnorderedSignaling(x, y d128) bool {
	r := comparePartialSignaling754WithWordPath(x, y)
	return r == const_CMP754_LT || r == const_CMP754_UNORDERED
}

func compareFinFin(x, y d128) comparison754 {
	verify("", func() bool { return bothFinite(x, y) })
	if d128_isZER(x) {
		if d128_isZER(y) {
			return const_CMP754_EQ
		}
		if d128_signFlag(y) {
			return const_CMP754_GT
		}
		return const_CMP754_LT
	}
	if d128_isZER(y) {
		if d128_signFlag(x) {
			return const_CMP754_LT
		}
		return const_CMP754_GT
	}
	xSignFlag := d128_signFlag(x)
	if xSignFlag != d128_signFlag(y) {
		if xSignFlag {
			return const_CMP754_LT
		}
		return const_CMP754_GT
	}
	cmpMag := cmpMagFnzFnz(x, y)
	if cmpMag == 0 {
		return const_CMP754_EQ
	}
	signed := cmpMag
	if xSignFlag {
		signed = -cmpMag
	}
	return comparison754FromSignum(signed)
}

func compareNonFinite(x, y d128) comparison754 {
	verify("", func() bool { return !d128_isNAN(x) && !d128_isNAN(y) })
	verify("", func() bool { return d128_isINF(x) || d128_isINF(y) })
	if d128_isINF(x) && d128_isINF(y) {
		if d128_signFlag(x) == d128_signFlag(y) {
			return const_CMP754_EQ
		}
		if d128_signFlag(x) {
			return const_CMP754_LT
		}
		return const_CMP754_GT
	}
	if d128_isINF(x) {
		if d128_signFlag(x) {
			return const_CMP754_LT
		}
		return const_CMP754_GT
	}
	if d128_signFlag(y) {
		return const_CMP754_GT
	}
	return const_CMP754_LT
}

// --- context-aware cores ---

func comparePartialQuiet754_ctx(x, y d128, ctx *context) comparison754 {
	if bothFinite(x, y) {
		return compareFinFin(x, y)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		if d128_isSNAN(x) || d128_isSNAN(y) {
			ctxSignalInvalidOperation_ctxnull(ctx, causeSnanOperand, const_D128_QNAN0)
		}
		return const_CMP754_UNORDERED
	}
	return compareNonFinite(x, y)
}

func comparePartialSignaling754_ctx(x, y d128, ctx *context) comparison754 {
	if bothFinite(x, y) {
		return compareFinFin(x, y)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		cause := causeNanOperand
		if d128_isSNAN(x) || d128_isSNAN(y) {
			cause = causeSnanOperand
		}
		ctxSignalInvalidOperation_ctxnull(ctx, cause, const_D128_QNAN0)
		return const_CMP754_UNORDERED
	}
	return compareNonFinite(x, y)
}

func d128_comparePartial_ctx(x, y d128, ctx *context) int {
	return comparePartialQuiet754_ctx(x, y, ctx)
}
func d128_comparePartialSignaling_ctx(x, y d128, ctx *context) int {
	return comparePartialSignaling754_ctx(x, y, ctx)
}

// --- quiet Boolean predicates (ctx) ---

func d128_isEqual_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) == const_CMP754_EQ
}
func d128_isNotEqual_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) != const_CMP754_EQ
}
func d128_isLess_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) == const_CMP754_LT
}

func d128_isLessEqual_ctx(x, y d128, ctx *context) bool {
	r := comparePartialQuiet754_ctx(x, y, ctx)
	return r == const_CMP754_LT || r == const_CMP754_EQ
}
func d128_isGreater_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) == const_CMP754_GT
}

func d128_isGreaterEqual_ctx(x, y d128, ctx *context) bool {
	r := comparePartialQuiet754_ctx(x, y, ctx)
	return r == const_CMP754_GT || r == const_CMP754_EQ
}
func d128_isUnordered_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) == const_CMP754_UNORDERED
}
func d128_isOrdered_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) != const_CMP754_UNORDERED
}
func d128_isNotGreater_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) != const_CMP754_GT
}
func d128_isNotLess_ctx(x, y d128, ctx *context) bool {
	return comparePartialQuiet754_ctx(x, y, ctx) != const_CMP754_LT
}
func d128_isGreaterUnordered_ctx(x, y d128, ctx *context) bool {
	r := comparePartialQuiet754_ctx(x, y, ctx)
	return r == const_CMP754_GT || r == const_CMP754_UNORDERED
}
func d128_isLessUnordered_ctx(x, y d128, ctx *context) bool {
	r := comparePartialQuiet754_ctx(x, y, ctx)
	return r == const_CMP754_LT || r == const_CMP754_UNORDERED
}

// --- signaling Boolean predicates (ctx) ---

func d128_isEqualSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) == const_CMP754_EQ
}
func d128_isNotEqualSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) != const_CMP754_EQ
}
func d128_isLessSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) == const_CMP754_LT
}

func d128_isLessEqualSignaling_ctx(x, y d128, ctx *context) bool {
	r := comparePartialSignaling754_ctx(x, y, ctx)
	return r == const_CMP754_LT || r == const_CMP754_EQ
}
func d128_isGreaterSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) == const_CMP754_GT
}

func d128_isGreaterEqualSignaling_ctx(x, y d128, ctx *context) bool {
	r := comparePartialSignaling754_ctx(x, y, ctx)
	return r == const_CMP754_GT || r == const_CMP754_EQ
}
func d128_isUnorderedSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) == const_CMP754_UNORDERED
}
func d128_isOrderedSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) != const_CMP754_UNORDERED
}
func d128_isNotGreaterSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) != const_CMP754_GT
}
func d128_isNotLessSignaling_ctx(x, y d128, ctx *context) bool {
	return comparePartialSignaling754_ctx(x, y, ctx) != const_CMP754_LT
}
func d128_isGreaterUnorderedSignaling_ctx(x, y d128, ctx *context) bool {
	r := comparePartialSignaling754_ctx(x, y, ctx)
	return r == const_CMP754_GT || r == const_CMP754_UNORDERED
}
func d128_isLessUnorderedSignaling_ctx(x, y d128, ctx *context) bool {
	r := comparePartialSignaling754_ctx(x, y, ctx)
	return r == const_CMP754_LT || r == const_CMP754_UNORDERED
}
