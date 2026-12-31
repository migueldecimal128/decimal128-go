// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// exp, exp2, exp10, e^x - 1, 2^x - 1, 10^x - 1, ln, log2, log10 and ln(1 + x) in its three
// bases in fixed point, decimal128-c-libbid's method (src/bid128_exp.c and src/bid128_log.c): e^x as
// 10^k e^r with e^r from tables and a short series in 192 bits, ln x as k ln 10 + e ln 2
// + ln(1 + v) from tables and a short series in 256 bits. The error is far below a unit
// in the last place, so it decides the rounding of nearly every result.
//
// Ported from decimal128-c (core/src/FixedPointElementary.c), which ported it from
// decimal128-c-libbid 4003c4c: d128bid_exp, d128bid_exp10, d128bid_expm1 and expm1Near0
// (src/bid128_exp.c); logAny, logNear1, firstDigit, d128bid_log1p, divideByLn2 and
// divideByLn10 (src/bid128_log.c); d128bid_fixed_decimal and d128bid_fixed_round
// (src/bid_fixed.c). Where c-libbid goes on to its 512-bit series or its wide path, or
// nudges a short number, these return false and the caller's multiple-precision path
// decides, except that the log of 1 + x nudges a tiny x as d128bid_log1p does
// (d128bid_nudge, src/bid_wide.c). 2^x is d128bid_exp2 (src/bid128_exp.c, 7180e91) without its whole numbers,
// which the caller takes. 2^x - 1, 10^x - 1 and the logs of 1 + x in bases 2 and 10,
// which c-libbid does not have, are its e^x - 1 on x ln 2 and x ln 10 and its ln(1 + x)
// divided as its log2 and log10 divide ln x.
//
// Each returns the correctly rounded result with ok true, and its flags (inexact) in
// ctxnull, when the fixed-point value decides the rounding. ok is false, with no result
// and no flags, when it does not: an exact result (which takes the preferred exponent),
// one within the error of half way between two decimal128 values, or an input outside
// the range it covers (near the ends of the exponent range, or so near 0 or 1 that the
// result is a short number nudged). The caller then computes the result in multiple
// precision (multi_precision_elementary.go), as before.

package decimal128

import "math/bits"

// The bases of the logarithms. They are the values d128_logp1_expm1.go's
// const_LOGP1_BASE_* use.
const (
	const_FIXED_POINT_BASE_E  = 0
	const_FIXED_POINT_BASE_2  = 2
	const_FIXED_POINT_BASE_10 = 10
)

// MARK: - Rounding

// fixedDecimal (C's fixedDecimal) returns m / 2^sh (m has at most 9 words, sh at least
// 192) as its 34 digits z * 10^(guess - 33), guess being the power of ten of the first
// digit, tried and corrected up to three times, and whether the fraction after z is above
// a half. ok is false when the fraction is within 2^-window of 0 or of a half, so that
// the error might change the rounding.
func fixedDecimal(m []uint64, sh int, guess int, window int) (z unsignedInt128, aboveHalf bool, guessOut int, ok bool) {
	d := guess
	n := len(m)
	var p [14]uint64
	var o [7]uint64 // 256 fraction bits, then 192 integer bits
	for tries := 0; ; tries++ {
		if tries == 4 || d > 33 || d < -42 {
			return z, false, 0, false
		}
		var t [4]uint64
		t[0], t[1], t[2], t[3] = pow10_4(33 - d)
		mul_u64Array(p[1:], m, t[:]) // and 64 more fraction bits, so that sh + 64 >= 256
		shr_u64Array(o[:], p[:n+5], sh-192)
		z = unsignedInt128{lo: o[4], hi: o[5]}
		if o[6] != 0 || !isBelow128(z, powerOfTen128(34)) {
			d++
		} else if isBelow128(z, powerOfTen128(33)) {
			d--
		} else {
			break
		}
	}
	// The fraction is within the window of 0, a half or 1 when its bits after the first,
	// up to the window, are all equal.
	f := [4]uint64{o[0] << 1, (o[1] << 1) | (o[0] >> 63), (o[2] << 1) | (o[1] >> 63), (o[3] << 1) | (o[2] >> 63)}
	const ones = ^uint64(0)
	all0, all1 := uint64(0), ones
	for left, i := window-1, 3; left > 0; left, i = left-64, i-1 {
		mask := ones
		if left < 64 {
			mask = ^(ones >> uint(left))
		}
		all0 |= f[i] & mask
		all1 &= f[i] | ^mask
	}
	if all0 == 0 || all1 == ones {
		return z, false, 0, false
	}
	return z, (o[3] >> 63) != 0, d, true
}

// roundFixed (C's roundFixed) returns z * 10^e10 and a fraction after it that is neither
// 0 nor a half, rounded.
func roundFixed(neg bool, z unsignedInt128, aboveHalf bool, e10 int, rounding round, ctxnull *context) d128 {
	residue := const_RESIDUE_LT_HALF
	if aboveHalf {
		residue = const_RESIDUE_GT_HALF
	}
	coeff := fromLoHi_128_64x64(int64(z.lo), int64(z.hi))
	return finalize_128_ctxnull(neg, e10, coeff, residue, rounding, ctxnull)
}

// fixedNudge (C's fixedNudge) returns a result very slightly above (or, when !above,
// below) c * 10^q in magnitude, c nonzero, by less than a tenth of a unit in the 34th
// digit, rounded (inexact): for an f(x) that differs from x, or from 1, by far less than
// that. d128bid_nudge (decimal128-c-libbid src/bid_wide.c).
func fixedNudge(neg bool, c unsignedInt128, q int, above bool, rounding round, ctxnull *context) d128 {
	pad := 34 - digitLen_u128(c.lo, c.hi)
	for k := pad; k > 0; k -= 19 { // c * 10^pad < 10^34, so no step overflows
		t := p10lo(min(k, 19))
		hi, lo := bits.Mul64(c.lo, t)
		c = unsignedInt128{lo: lo, hi: hi + c.hi*t}
	}
	q -= pad
	if above {
		return roundFixed(neg, c, false, q, rounding, ctxnull)
	}
	// 10^33 less a little is 10^34 - 1 tenths and a little
	if c == powerOfTen128(33) {
		c = powerOfTen128(34)
		q--
	}
	return roundFixed(neg, subtractUnsigned128(c, unsignedInt128{lo: 1}), true, q, rounding, ctxnull)
}

// fixedRound (C's fixedRound) is fixedDecimal, then rounded.
func fixedRound(m []uint64, sh int, guess int, neg bool, window int, rounding round, ctxnull *context) (d128, bool) {
	z, aboveHalf, guess, ok := fixedDecimal(m, sh, guess, window)
	if !ok {
		return d128{}, false
	}
	return roundFixed(neg, z, aboveHalf, guess-33, rounding, ctxnull), true
}

// fixedOperand (C's FixedOperand) is the sign, the coefficient, the exponent and the
// power of ten of the first digit of a finite x.
type fixedOperand struct {
	neg    bool
	c      unsignedInt128
	q, sci int
}

func fixedOperandOf(x d128) fixedOperand {
	cx := d128_u128(x)
	var a fixedOperand
	a.neg = d128_signFlag(x)
	a.c = unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	a.q = d128_qExp(x)
	a.sci = a.q + digitLen_u128(uint64(cx.dw0), uint64(cx.dw1)) - 1
	return a
}

// shiftLeftUnsigned128 returns a << s, 0 <= s < 128.
func shiftLeftUnsigned128(a unsignedInt128, s int) unsignedInt128 {
	if s >= 64 {
		return unsignedInt128{hi: a.lo << uint(s-64)}
	}
	if s == 0 {
		return a
	}
	return unsignedInt128{lo: a.lo << uint(s), hi: (a.hi << uint(s)) | (a.lo >> uint(64-s))}
}

// shiftRightUnsigned128 returns a >> s, 0 <= s < 128.
func shiftRightUnsigned128(a unsignedInt128, s int) unsignedInt128 {
	if s >= 64 {
		return unsignedInt128{lo: a.hi >> uint(s-64)}
	}
	if s == 0 {
		return a
	}
	return unsignedInt128{lo: (a.lo >> uint(s)) | (a.hi << uint(64-s)), hi: a.hi >> uint(s)}
}

// MARK: - exp and exp10

// wholeNumber (C's wholeNumber) reports whether c * 10^q, at least 1 and below 10^4, is
// a whole number, and returns the number when it is.
func wholeNumber(c unsignedInt128, q int) (uint64, bool) {
	if q >= 0 {
		return c.lo * p10lo(q), true
	}
	if c.lo&((uint64(1)<<uint(min(-q, 31)))-1) != 0 { // 2^-q divides c
		return 0, false
	}
	for k := -q; k > 0; { // c / 10^-q, 19 digits at a time, while nothing is left over
		step := min(k, 19)
		quotient, r := divPow10_q128r64_128(c, step)
		if r != 0 {
			return 0, false
		}
		c = quotient
		k -= step
	}
	return c.lo, true
}

// fixedPointExp (C's fixedPointExp) returns e^x for a finite nonzero x.
func fixedPointExp(x d128, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	if a.sci > 4 || a.sci < -35 {
		return d128{}, false
	}
	var o [5]uint64
	ofDecimal_fixed64_256(&o, a.c, a.q)
	if o[4] > 14200 {
		return d128{}, false
	}
	z, aboveHalf, e10, ok := expFixed(&o, a.neg, 0, false, 74)
	if !ok {
		return d128{}, false
	}
	return roundFixed(false, z, aboveHalf, e10, rounding, ctxnull), true
}

// fixedPointExp10 (C's fixedPointExp10) returns 10^x for a finite nonzero x. A whole x
// gives its exact power of ten, with the preferred exponent 0 (IEEE 754-2019 9.2.2) or
// as near to it as 34 digits allow.
func fixedPointExp10(x d128, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	if a.sci > 3 || a.sci < -35 {
		return d128{}, false
	}
	// A whole x is the only exact one, and there is no half way.
	if a.sci >= 0 {
		if w, whole := wholeNumber(a.c, a.q); whole {
			n := int(w)
			if a.neg {
				n = -n
			}
			if n < -6176 || n > 6144 {
				return d128{}, false
			}
			// The preferred exponent is 0 (IEEE 754-2019 9.2.2); this is as near as 34
			// digits allow.
			zeros := 0
			if n > 0 {
				zeros = min(n, 33)
			}
			return decimalFNZ_64x64(false, n-zeros, int64(p10lo(zeros)), int64(p10hi(zeros))), true
		}
	}
	var o [5]uint64
	var p [9]uint64
	ofDecimal_fixed64_256(&o, a.c, a.q)
	// x = n + the fraction, which is then at least 0
	n := int(o[4])
	if a.neg {
		n = -n
		if o[0]|o[1]|o[2]|o[3] != 0 {
			n--
		}
		neg_u64Array(o[:4])
	}
	if n > 6144 || n < -6144 {
		return d128{}, false
	}
	// Times ln 10. The error is below 2^-240.
	mul_u64Array(p[:8], o[:4], const_FIXED_LN10[:])
	var carry uint64
	for i := 0; i < 4; i++ { // const_FIXED_LN10 is ln 10 - 2
		lo, c1 := bits.Add64(o[i]<<1, p[i+4], 0)
		lo, c2 := bits.Add64(lo, carry, 0)
		p[i+4] = lo
		carry = (o[i] >> 63) + c1 + c2
	}
	p[8] = carry
	z, aboveHalf, e10, ok := expFixed((*[5]uint64)(p[4:9]), false, n, false, 74)
	if !ok {
		return d128{}, false
	}
	return roundFixed(false, z, aboveHalf, e10, rounding, ctxnull), true
}

// timesLn2 (C's timesLn2) sets o = o ln 2, o having 256 fraction bits and an integer
// word. It is low by less than 2^-240.
func timesLn2(o *[5]uint64) {
	var p [9]uint64
	mul_u64Array(p[:], o[:], const_FIXED_LN2[:])
	copy(o[:], p[4:9])
}

// fixedPointExp2 (C's fixedPointExp2) returns 2^x for a finite nonzero x that is not a
// whole number (the caller takes those: 2^n is pown).
func fixedPointExp2(x d128, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	if a.sci > 4 || a.sci < -35 {
		return d128{}, false
	}
	// |x| ln 2. It is low by less than 2^-240.
	var o [5]uint64
	ofDecimal_fixed64_256(&o, a.c, a.q)
	timesLn2(&o)
	if o[4] > 14200 {
		return d128{}, false
	}
	z, aboveHalf, e10, ok := expFixed(&o, a.neg, 0, false, 74)
	if !ok {
		return d128{}, false
	}
	return roundFixed(false, z, aboveHalf, e10, rounding, ctxnull), true
}

// MARK: - e^x - 1, 2^x - 1 and 10^x - 1

// timesLn10 (C's timesLn10) sets o = o ln 10, o having 256 fraction bits and an integer
// word. It is low by less than 2^-240.
func timesLn10(o *[5]uint64) {
	var p [9]uint64
	mul_u64Array(p[:], o[:], const_FIXED_LN10[:])
	var carry uint64
	for i := 0; i < 5; i++ { // const_FIXED_LN10 is ln 10 - 2; the integer word stays below 2^15
		lo, c1 := bits.Add64(o[i]<<1, p[i+4], 0)
		lo, c2 := bits.Add64(lo, carry, 0)
		carry = (o[i] >> 63) + c1 + c2
		o[i] = lo
	}
}

// expMinusOneNear0 (C's expMinusOneNear0) returns e^u - 1 for |u| = p / 2^sh below 2^-16
// (p has at most 12 words): the series, with 192 bits kept after the leading zeros. The
// error is below 2^-187 of the result.
func expMinusOneNear0(neg bool, p []uint64, sh int, guess int, rounding round, ctxnull *context) (d128, bool) {
	top := len(p) - 1
	for p[top] == 0 {
		top--
	}
	cut := 64*top + bits.Len64(p[top]) - 192
	var z, f fixed192 // |u| = z / 2^(192 + g), and the same as a fraction
	shr_u64Array(z[:], p, cut)
	g := sh - cut - 192
	shr_u64Array(f[:], z[:], g)
	h := const_FIXED_FACT[13]
	for k := 12; k >= 2; k-- {
		t := mul_fixed192(&h, &f)
		if neg {
			h = sub_fixed192(&const_FIXED_FACT[k], &t)
		} else {
			h, _ = add_fixed192(&const_FIXED_FACT[k], &t)
		}
	}
	fh := mul_fixed192(&f, &h)
	t := mul_fixed192(&z, &fh)
	var carry uint64
	var y fixed192
	if neg {
		y = sub_fixed192(&z, &t)
	} else {
		y, carry = add_fixed192(&z, &t)
	}
	m := [4]uint64{y[0], y[1], y[2], carry}
	return fixedRound(m[:], 192+g, guess, neg, 70, rounding, ctxnull)
}

// fixedPointExpMinusOne (C's fixedPointExpMinusOne) returns base^x - 1, for base
// const_FIXED_POINT_BASE_E, _2 or _10, for a finite nonzero x.
func fixedPointExpMinusOne(x d128, base int, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	maxSci := 4
	if base == const_FIXED_POINT_BASE_10 {
		maxSci = 3
	}
	if a.sci > maxSci || a.sci < -35 {
		return d128{}, false
	}
	var o [5]uint64
	ofDecimal_fixed64_256(&o, a.c, a.q)
	if base == const_FIXED_POINT_BASE_10 {
		timesLn10(&o)
	}
	if base == const_FIXED_POINT_BASE_2 {
		timesLn2(&o)
	}
	if o[4] == 0 && (o[3]>>48) == 0 {
		// |u| below 2^-16, which makes x below 1, so q < 0: |x| = p / 2^sh exactly, and
		// for 2^x - 1 and 10^x - 1, |u| = |x| ln base = p (ln base) / 2^(sh + 256),
		// const_FIXED_LN2 being ln 2 and const_FIXED_LN10 ln 10 - 2.
		var p [7]uint64
		sh := ofDecimal_u64Array(&p, a.c, a.q)
		if base == const_FIXED_POINT_BASE_E {
			return expMinusOneNear0(a.neg, p[:], sh, a.sci, rounding, ctxnull)
		}
		ln := [5]uint64{const_FIXED_LN2[0], const_FIXED_LN2[1], const_FIXED_LN2[2], const_FIXED_LN2[3], 0}
		if base == const_FIXED_POINT_BASE_10 {
			ln = [5]uint64{const_FIXED_LN10[0], const_FIXED_LN10[1], const_FIXED_LN10[2], const_FIXED_LN10[3], 2}
		}
		var w [12]uint64
		mul_u64Array(w[:], p[:], ln[:])
		return expMinusOneNear0(a.neg, w[:], sh+256, a.sci, rounding, ctxnull)
	}
	if (a.neg && o[4] >= 85) || (!a.neg && o[4] >= 77) {
		if a.neg { // e^-85 < 10^-36: -1 and less than a half unit above it
			nines := subtractUnsigned128(powerOfTen128(34), unsignedInt128{lo: 1})
			return roundFixed(true, nines, true, -34, rounding, ctxnull), true
		}
		if o[4] > 14200 {
			return d128{}, false
		}
		z, aboveHalf, e10, ok := expFixed(&o, false, 0, true, 74)
		if !ok {
			return d128{}, false
		}
		return roundFixed(false, z, aboveHalf, e10, rounding, ctxnull), true
	}
	y, k, ok := expCore(&o, a.neg)
	if !ok {
		return d128{}, false
	}
	// |e^u - 1|, 192 fraction bits. The error is below 2^-185 (e^u), and |u| is at least
	// 2^-16, so that is below 2^-55 of a unit in the last place.
	var m [6]uint64
	var guess int
	if k >= 0 {
		ten := [2]uint64{p10lo(k), p10hi(k)}
		var w [5]uint64
		mul_u64Array(w[:], y[:], ten[:])
		for i := 0; i < 6; i++ {
			var hiPart, loPart uint64
			if i < 5 {
				hiPart = w[i] << 4
			}
			if i > 0 {
				loPart = w[i-1] >> 60
			}
			m[i] = hiPart | loPart
		}
		whole := subtractUnsigned128(unsignedInt128{lo: m[3], hi: m[4]}, unsignedInt128{lo: 1})
		m[3], m[4] = whole.lo, whole.hi
		switch {
		case k > 0:
			guess = k
		case a.sci < 0:
			guess = a.sci
		default:
			guess = 0
		}
	} else {
		j := (15 - k) >> 4
		unit := [1]uint64{p10lo(16*j + k)}
		var scaled [4]uint64
		var w [8]uint64
		mul_u64Array(scaled[:], y[:], unit[:])
		mul_u64Array(w[:], scaled[:], const_FIXED_P10[j][:])
		shr_u64Array(m[:3], w[:], 188+int(const_FIXED_P10_SHIFT[j])-192)
		var b uint64
		for i := 0; i < 3; i++ {
			m[i], b = bits.Sub64(0, m[i], b)
		}
		guess = -1
		if a.sci < 0 {
			guess = a.sci
		}
	}
	return fixedRound(m[:], 192, guess, a.neg, 55, rounding, ctxnull)
}

// MARK: - Logarithms

// divideByLn2 (C's divideByLn2) sets s = s / ln 2, half as large: 1 / ln 2 < 2, taken
// with 255 fraction bits.
func divideByLn2(s *[4]uint64) {
	var p [8]uint64
	mul_u64Array(p[:], s[:], const_FIXED_INVLN2_511[4:])
	copy(s[:], p[4:8])
}

// divideByLn10 (C's divideByLn10) sets s = s / ln 10.
func divideByLn10(s *[4]uint64) {
	var p [8]uint64
	mul_u64Array(p[:], s[:], const_FIXED_INVLN10_512[4:])
	copy(s[:], p[4:8])
}

// divideByLnBase (C's divideByLnBase) sets s = s / ln base, for s with 192 fraction
// bits.
func divideByLnBase(s *[4]uint64, base int) {
	if base == const_FIXED_POINT_BASE_10 {
		divideByLn10(s)
	} else if base == const_FIXED_POINT_BASE_2 {
		divideByLn2(s)
		s[3] = (s[3] << 1) | (s[2] >> 63) // and not half as large
		s[2] = (s[2] << 1) | (s[1] >> 63)
		s[1] = (s[1] << 1) | (s[0] >> 63)
		s[0] <<= 1
	}
}

// firstDigit (C's firstDigit) returns the power of ten of the first digit of s, which has
// 192 fraction bits; not below -6.
func firstDigit(s *[4]uint64) int {
	d := 0
	switch {
	case s[3] >= 1000:
		d = 3
	case s[3] >= 100:
		d = 2
	case s[3] >= 10:
		d = 1
	}
	for t := s[2]; s[3] == 0 && d > -6; { // after the point
		hi, lo := bits.Mul64(t, 10)
		d--
		if hi != 0 {
			break
		}
		t = lo
	}
	return d
}

// fixedLogNear1 (C's logNear1) returns the log of 1 + d * 10^q or, when neg, of
// 1 - d * 10^q, both below 2^-16: the series, with 192 bits kept after the leading
// zeros. The error is below 2^-187 of the result.
func fixedLogNear1(base int, d unsignedInt128, q int, neg bool, rounding round, ctxnull *context) (d128, bool) {
	var m [4]uint64
	shift := lnNear1(&m, d, q, neg)
	guess := q + digitLen_u128(d.lo, d.hi) - 1
	if base == const_FIXED_POINT_BASE_2 {
		divideByLn2(&m)
		shift--
	} else if base == const_FIXED_POINT_BASE_10 {
		divideByLn10(&m)
	}
	return fixedRound(m[:], shift, guess, neg, 70, rounding, ctxnull)
}

// fixedPointElementaryRoundLog (C's fixedPointElementaryRoundLog) returns s, the log of x, rounded. Below 6 last bits of error,
// and 10 in base 2. |ln x| >= 2^-17 here, so that is below 2^-62 of a unit in the last
// place. In base 10 both are smaller by ln 10, but for the last bit lost by the
// division.
func fixedPointElementaryRoundLog(s *[4]uint64, base int, rounding round, ctxnull *context) (d128, bool) {
	neg := int64(s[3]) < 0
	if neg {
		neg_u64Array(s[:])
	}
	divideByLnBase(s, base)
	return fixedRound(s[:], 192, firstDigit(s), neg, 58, rounding, ctxnull)
}

// fixedPointLog (C's fixedPointLog) returns the log of x in base
// const_FIXED_POINT_BASE_*, for a finite x above zero.
func fixedPointLog(x d128, base int, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	if a.q <= 0 && a.q >= -34 {
		one := powerOfTen128(-a.q)
		below := isBelow128(a.c, one)
		var d unsignedInt128
		if below {
			d = subtractUnsigned128(one, a.c)
		} else {
			d = subtractUnsigned128(a.c, one)
		}
		if isZeroUnsigned128(d) {
			return d128{}, false // x = 1
		}
		if isBelow128(d, shiftRightUnsigned128(one, 16)) {
			return fixedLogNear1(base, d, a.q, below, rounding, ctxnull)
		}
	}
	// x = 10^q 2^e (1 + v)
	e := bitLengthUnsigned128(a.c) - 1
	var cf unsignedInt128
	if e != 0 {
		cf = shiftLeftUnsigned128(a.c, 128-e)
	}
	v := fixed192{0, cf.lo, cf.hi}
	var s [4]uint64
	addMultiple(&s, &const_FIXED_LN10, 2, a.q)
	addMultiple(&s, &const_FIXED_LN2, 0, e)
	lnCore(&v, &s)
	return fixedPointElementaryRoundLog(&s, base, rounding, ctxnull)
}

// fixedPointLogOnePlus (C's fixedPointLogOnePlus) returns the log of 1 + x in base
// const_FIXED_POINT_BASE_*, for a finite nonzero x above -1.
func fixedPointLogOnePlus(x d128, base int, rounding round, ctxnull *context) (d128, bool) {
	a := fixedOperandOf(x)
	if a.sci < -35 { // ln(1 + x) is x - x^2 / 2: x nudged; in base 2 or 10 it is not
		if base != const_FIXED_POINT_BASE_E {
			return d128{}, false
		}
		return fixedNudge(a.neg, a.c, a.q, a.neg, rounding, ctxnull), true
	}
	q := a.q
	w := [7]uint64{a.c.lo, a.c.hi} // 1 + x = w * 10^q, exactly
	if q < -38 {                   // so |x| is below 10^-5
		return fixedLogNear1(base, a.c, q, a.neg, rounding, ctxnull)
	}
	if q < 0 {
		one := powerOfTen128(-q)
		if isBelow128(a.c, shiftRightUnsigned128(one, 16)) {
			return fixedLogNear1(base, a.c, q, a.neg, rounding, ctxnull)
		}
		if a.neg && !isBelow128(a.c, one) {
			return d128{}, false // x <= -1: the caller's
		}
		if a.neg {
			one = subtractUnsigned128(one, a.c)
		} else {
			one = addUnsigned128(one, a.c)
		}
		w[0], w[1] = one.lo, one.hi
	} else if a.neg {
		return d128{}, false // x <= -1: the caller's
	} else if a.sci < 57 { // and beyond that, 1 is too small to matter
		var t [4]uint64
		t[0], t[1], t[2], t[3] = pow10_4(q)
		cw := [2]uint64{a.c.lo, a.c.hi}
		mul_u64Array(w[:6], cw[:], t[:])
		b := uint64(1)
		for i := 0; i < 3; i++ {
			w[i], b = bits.Add64(w[i], 0, b)
		}
		q = 0
	}
	// w = 2^e (1 + v), w below 2^192
	top := 2
	for w[top] == 0 {
		top--
	}
	e := 64*top + bits.Len64(w[top]) - 1
	var v fixed192
	wide := [6]uint64{0, 0, 0, w[0], w[1], w[2]}
	shr_u64Array(v[:], wide[:], e)
	var s [4]uint64
	addMultiple(&s, &const_FIXED_LN10, 2, q)
	addMultiple(&s, &const_FIXED_LN2, 0, e)
	lnCore(&v, &s)
	return fixedPointElementaryRoundLog(&s, base, rounding, ctxnull) // the error is as for the log of x
}
