// IEEE 754-2019 Section 9.2 pown(x, n) = x^n, Go's math/decimal Pown: the special
// cases and the exact powers decided from the coefficients, and the rest computed in
// multiple precision (multi_precision_elementary.go) and rounded once, so that the
// results are Go's bit for bit under ties to even. Go rounds only to nearest with ties
// to even; the other rounding directions round the same 37 digits and sticky bit, which
// serve any direction. The flags are the port's: zero to a negative power is a division
// by zero, and the rounding signals inexact, overflow and underflow.
//
// In Go: n is int, 64 bits, and every value of it is valid (the multiple-precision path
// takes |n| as a uint64; the exact path below checks |n| before it multiplies by it).

package decimal128

import "math/bits"

// MARK: small n: the exact power, rounded once

const (
	// The exact path keeps c^|n| whole when it fits in this many bits (16 words).
	exactPowerMaxBits  = 1024
	exactPowerMaxWords = exactPowerMaxBits / 64

	// The digits the exact path hands to the rounding: the format's 34 and 3 more, as
	// the multiple-precision path does, so a nonzero remainder below them only needs
	// to be marked (RESIDUE_LT_HALF), never compared with a half.
	exactPowerKeptDigits = 37
)

// trimmedWords returns words without its leading zero words.
func trimmedWords(words []uint64) []uint64 {
	count := len(words)
	for count > 0 && words[count-1] == 0 {
		count--
	}
	return words[:count]
}

// wordStringBitLength returns the bit length of the integer words.
func wordStringBitLength(words []uint64) int {
	if len(words) == 0 {
		return 0
	}
	return 64*(len(words)-1) + bits.Len64(words[len(words)-1])
}

// multiplyWordStrings sets product (room for len(a) + len(b) words) to a * b and
// returns it without leading zero words.
func multiplyWordStrings(product, a, b []uint64) []uint64 {
	product = product[:len(a)+len(b)]
	clear(product)
	for i, ai := range a {
		var carry uint64
		for j, bj := range b {
			high, low := bits.Mul64(ai, bj)
			var carryLow, carrySum uint64
			low, carryLow = bits.Add64(low, product[i+j], 0)
			low, carrySum = bits.Add64(low, carry, 0)
			product[i+j] = low
			carry = high + carryLow + carrySum
		}
		product[i+len(b)] = carry
	}
	return trimmedWords(product)
}

// multiplyWordStringBySmall multiplies words[:count] (room for one more word) by
// factor in place and returns the new count.
func multiplyWordStringBySmall(words []uint64, count int, factor uint64) int {
	var carry uint64
	for i := 0; i < count; i++ {
		high, low := bits.Mul64(words[i], factor)
		var carryLow uint64
		words[i], carryLow = bits.Add64(low, carry, 0)
		carry = high + carryLow
	}
	words[count] = carry
	return len(trimmedWords(words[:count+1]))
}

// powerOfTenWords sets words (room for wordStringMaxWords) to 10^digits and returns
// it.
func powerOfTenWords(words []uint64, digits int) []uint64 {
	words[0] = 1
	count := 1
	for ; digits >= 19; digits -= 19 {
		count = multiplyWordStringBySmall(words, count, p10lo(19))
	}
	if digits > 0 {
		count = multiplyWordStringBySmall(words, count, p10lo(digits))
	}
	return words[:count]
}

// exactCoefficientPower sets power (room for 2 * exactPowerMaxWords words) to
// coefficient^count, by squaring and multiplying, and returns it. The caller has
// checked that the power fits in exactPowerMaxBits.
func exactCoefficientPower(power, coefficient []uint64, count uint64) []uint64 {
	var first, second [2 * exactPowerMaxWords]uint64
	current, next := first[:], second[:]
	currentWords := current[:copy(current, coefficient)]
	for bit := bits.Len64(count) - 2; bit >= 0; bit-- {
		currentWords = multiplyWordStrings(next, currentWords, currentWords)
		current, next = next, current
		if (count>>uint(bit))&1 != 0 {
			currentWords = multiplyWordStrings(next, currentWords, coefficient)
			current, next = next, current
		}
	}
	return power[:copy(power, currentWords)]
}

// decimalDigitsAtMost returns a lower bound on the number of decimal digits of a
// positive integer of bitLength bits: the true count or one less.
func decimalDigitsAtMost(bitLength int) int { return int((int64(bitLength-1)*1233)>>12) + 1 }

// pownByExactPower computes x^n, for a finite nonzero x and |n| >= 2, from the exact
// integer power of x's coefficient, rounded once: correctly rounded, so the result is
// the one Go gives. ok is false, and the work left to the multiple-precision path,
// when the power would not fit in exactPowerMaxBits or when the result is exact
// (whose exponent then follows the preferred one).
func pownByExactPower(x d128, n int, rounding round, ctxnull *context) (d128, bool) {
	c128 := d128_u128(x)
	coefficient := [2]uint64{uint64(c128.dw0), uint64(c128.dw1)}
	exponent := d128_qExp(x)
	// Without trailing zeros, the power has none either, so a power longer than the
	// kept digits is never exact.
	for {
		high := coefficient[1] / 10
		low, remainder := bits.Div64(coefficient[1]%10, coefficient[0], 10)
		if remainder != 0 {
			break
		}
		coefficient[0], coefficient[1] = low, high
		exponent++
	}
	coefficientWords := 1
	if coefficient[1] != 0 {
		coefficientWords = 2
	}
	count := uint64(n)
	if n < 0 {
		count = -count
	}
	coefficientBits := wordStringBitLength(coefficient[:coefficientWords])
	// count first: with a 64-bit n the product could wrap.
	if count > exactPowerMaxBits || uint64(coefficientBits)*count > exactPowerMaxBits {
		return d128{}, false
	}
	negative := d128_signFlag(x) && n&1 != 0
	var powerStore [2*exactPowerMaxWords + 1]uint64
	power := exactCoefficientPower(powerStore[:], coefficient[:coefficientWords], count)
	powerBits := wordStringBitLength(power)
	powerExponent := int64(exponent) * int64(count)
	var kept [wordStringMaxWords]uint64
	var keptExponent int64
	var remainderNonzero bool
	if n > 0 {
		if powerBits <= 126 {
			return d128{}, false // at most 38 digits: exact, or the multiple-precision path is as quick
		}
		// Drop all but the first 37 or 38 digits: power / 10^dropped.
		dropped := decimalDigitsAtMost(powerBits) - exactPowerKeptDigits
		var tenStore [wordStringMaxWords]uint64
		tenToDropped := powerOfTenWords(tenStore[:], dropped)
		remainderNonzero = divideWordStrings(kept[:], power, tenToDropped)
		keptExponent = powerExponent + int64(dropped)
	} else {
		// 1 / (power * 10^powerExponent) = (10^scale / power) * 10^(-scale -
		// powerExponent), with scale such that the quotient has 36 or 37 digits.
		scale := decimalDigitsAtMost(powerBits) + exactPowerKeptDigits - 1
		var tenStore [wordStringMaxWords]uint64
		tenToScale := powerOfTenWords(tenStore[:], scale)
		remainderNonzero = divideWordStrings(kept[:], tenToScale, power)
		keptExponent = -int64(scale) - powerExponent
	}
	if !remainderNonzero {
		return d128{}, false // exact: the multiple-precision path gives the preferred exponent
	}
	// keptExponent is within a few million of zero: |exponent| <= 6177 + 33 and count
	// <= exactPowerMaxBits; finalize overflows or underflows it as needed.
	keptCoefficient := fromLoHi_128_64x64(int64(kept[0]), int64(kept[1]))
	return finalize_128_ctxnull(negative, int(keptExponent), keptCoefficient, const_RESIDUE_LT_HALF, rounding, ctxnull), true
}

// MARK: entries

func d128_pown_tte(x d128, n int) d128 {
	return d128_pown_rnd_ctxnull(x, n, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_pown_rnd(x d128, n int, rnd round) d128 { return d128_pown_rnd_ctxnull(x, n, rnd, nil) }
func d128_pown_ctx(x d128, n int, ctx *context) d128 {
	return d128_pown_rnd_ctxnull(x, n, ctx.round, ctx)
}

// IEEE 754-2019 Section 9.2 pown(x, n): x raised to a signed integer power, correctly
// rounded in every rounding direction.
func d128_pown_rnd_ctxnull(x d128, n int, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_pown_rnd_ctxnull(x, n, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNAN(x) {
		// pown(x, 0) is 1 unless x is a signaling NaN (IEEE 754-2019 Section 9.2).
		if n == 0 && d128_isQNAN(x) {
			return d128_fromInt64(1)
		}
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	if d128_isFIN(x) && !d128_isZER(x) {
		// One correctly rounded operation, whose preferred exponent is pown's n * Q(x):
		// the same result as the evaluation below, without it.
		switch n {
		case 1:
			return x
		case 2:
			return d128_square_rnd_ctxnull(x, rounding, ctxnull)
		case -1:
			return d128_divide_rnd_ctxnull(d128_fromInt64(1), x, rounding, ctxnull)
		case 0:
			return d128_fromInt64(1)
		default:
			if result, ok := pownByExactPower(x, n, rounding, ctxnull); ok {
				return result
			}
		}
	}
	dx := unpackedFromD128(x)
	r := multiPrecisionPown128(dx, int64(n))
	if r.value.kind == unpackedInfinity {
		if dx.kind == unpackedFinite {
			return ctxSignalDivByZero_ctxnull(ctxnull, r.value.negative) // 0^(n<0)
		}
		return d128_infinity(r.value.negative) // inf^(n>0)
	}
	// The coefficient has 37 digits when sticky is set, so the rounding drops at least
	// three and the fraction below its last digit only breaks a tie among them.
	return roundUnroundedResult_ctxnull(r, rounding, ctxnull)
}

// +/-1 carrying quantum exponent `qExp` (in [-33, 0]); coefficient is 10^(-qExp).
func d128_oneWithQExp(sign bool, qExp int) d128 {
	p := -qExp
	coeff := fromLoHi_128_64x64(pow10_128_dw0(p), pow10_128_dw1(p))
	return d128Pack(sign, qExp, coeff.dw0, coeff.dw1)
}
