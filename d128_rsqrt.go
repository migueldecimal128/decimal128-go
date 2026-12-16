// IEEE 754-2019 Section 9.2 rSqrt(x) = 1/sqrt(x), correctly rounded in every rounding
// direction, in whole numbers as squareRoot is. An exact result takes the preferred
// exponent -floor(Q(x)/2). rSqrt(±0) is ±inf with divideByZero; rSqrt(+inf) is +0.
//
// Ported from decimal128-c (core/src/D128RSqrt.c). As squareRoot is (u256_sqrt.go): for
// x = c * 10^q with q even (an odd q gives 10c and q - 1), 1/sqrt(x) = sqrt(10^m / c) *
// 10^-((m + q)/2) for an even m chosen so that R = floor(10^m / c) has 75 or 76 digits.
// Its floor square root s has 38 or 39 digits, and the remainders of the division and of
// the root give where 1/sqrt(x) lies against s and s + 1/2 exactly: correctly rounded in
// every rounding direction, the exact results included. An exact result takes the
// preferred exponent -floor(Q(x)/2) (IEEE 754-2019 9.2.2), or as near to it as 34 digits
// allow. 1/sqrt(x) is between 10^-3073 and 10^3089, so it neither overflows nor
// underflows.

package decimal128

import "math/bits"

func d128_rsqrt_tte(x d128) d128            { return d128_rsqrt_rnd_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil) }
func d128_rsqrt_rnd(x d128, rnd round) d128 { return d128_rsqrt_rnd_ctxnull(x, rnd, nil) }
func d128_rsqrt_ctx(x d128, ctx *context) d128 {
	return d128_rsqrt_rnd_ctxnull(x, ctx.round, ctx)
}

func d128_rsqrt_rnd_ctxnull(x d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_rsqrt_rnd_ctxnull(x, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFIN(x) {
		if d128_isZER(x) {
			// rSqrt(±0) = ±inf, a pole: divideByZero (IEEE 754-2019 9.2.1).
			return ctxSignalDivByZero_ctxnull(ctxnull, d128_signFlag(x))
		}
		if d128_signFlag(x) {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeSquareRootOfNegFiniteNonZero, const_D128_QNAN0)
		}
		return rSqrtFnz(x, rounding, ctxnull)
	}
	if d128_isNAN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	verify("", func() bool { return d128_isINF(x) })
	if d128_signFlag(x) {
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeSquareRootOfNegInfinity, const_D128_QNAN0)
	}
	return d128_zero(false, 0) // rSqrt(+inf) = +0, no exception
}

// rSqrtWordCount (C's wordCount) returns the number of words of w up to its top nonzero
// one (at least one).
func rSqrtWordCount(w []uint64) int {
	n := len(w)
	for n > 1 && w[n-1] == 0 {
		n--
	}
	return n
}

// rSqrtMultipleOfPow10 (C's multipleOfPow10) reports whether w is a multiple of 10^k, k
// at most 19.
func rSqrtMultipleOfPow10(w []uint64, k int) bool {
	d := p10lo(k)
	var rem uint64
	for i := len(w) - 1; i >= 0; i-- {
		_, rem = bits.Div64(rem, w[i], d)
	}
	return rem == 0
}

func rSqrtFnz(x d128, rounding round, ctxnull *context) d128 {
	cx := d128_u128(x)
	q := d128_qExp(x)
	c := [2]uint64{uint64(cx.dw0), uint64(cx.dw1)}
	qe := q
	if (q & 1) != 0 { // 10c * 10^(q - 1), below 10^35 < 2^117
		hi, lo := bits.Mul64(c[0], 10)
		c[0], c[1] = lo, hi+c[1]*10
		qe = q - 1
	}
	d := digitLen_u128(c[0], c[1])
	m := 74 + d + ((74 + d) & 1) // even; 10^m / c is in (10^(m - d), 10^(m - d + 1)]
	// N = 10^m, m at most 110: below 2^366.
	var t1, t2 [4]uint64
	var n [8]uint64
	m1 := min(m, 77)
	m2 := m - m1
	t1[0], t1[1], t1[2], t1[3] = pow10_4(m1)
	t2[0], t2[1], t2[2], t2[3] = pow10_4(m2)
	wordsMultiply(n[:], t1[:], t2[:])
	nn, nc := rSqrtWordCount(n[:]), rSqrtWordCount(c[:])
	// R = floor(N / c), below 10^76 < 2^253, and whether anything is left over.
	var quotient [wordStringMaxWords]uint64
	fraction := divideWordStrings(quotient[:], n[:nn], c[:nc])
	r := [4]uint64{quotient[0], quotient[1], quotient[2], quotient[3]}
	sU := isqrtFloor(u256{int64(r[0]), int64(r[1]), int64(r[2]), int64(r[3])}) // s^2 <= R < (s + 1)^2
	s := [4]uint64{uint64(sU.dw0), uint64(sU.dw1), uint64(sU.dw2), uint64(sU.dw3)}
	// rem = R - s^2, at most 2s
	var sq [8]uint64
	var rem [4]uint64
	var b uint64
	wordsMultiply(sq[:], s[:], s[:])
	for i := 0; i < 4; i++ {
		rem[i], b = bits.Sub64(r[i], sq[i], b)
	}
	// N / c - s^2 = rem + f, with f = (N mod c) / c in [0, 1). Against (s + 1/2)^2 - s^2 =
	// s + 1/4: rem < s is below a half, rem > s above; at rem = s it is f against 1/4.
	cmp := 0
	for i := 3; i >= 0 && cmp == 0; i-- {
		if rem[i] < s[i] {
			cmp = -1
		} else if rem[i] > s[i] {
			cmp = 1
		}
	}
	remZero := (rem[0] | rem[1] | rem[2] | rem[3]) == 0
	var res residue
	switch {
	case remZero && !fraction:
		res = const_RESIDUE_EXACT
	case cmp < 0:
		res = const_RESIDUE_LT_HALF
	case cmp > 0:
		res = const_RESIDUE_GT_HALF
	default:
		// N mod c = N - R c, below c < 2^117; 4 (N mod c) against c.
		var rc [6]uint64
		var left [2]uint64
		wordsMultiply(rc[:], r[:], c[:])
		left[0], b = bits.Sub64(n[0], rc[0], 0)
		left[1], _ = bits.Sub64(n[1], rc[1], b)
		four := unsignedInt128{lo: left[0] << 2, hi: (left[1] << 2) | (left[0] >> 62)}
		cc := unsignedInt128{lo: c[0], hi: c[1]}
		switch {
		case isBelow128(four, cc):
			res = const_RESIDUE_LT_HALF
		case isBelow128(cc, four):
			res = const_RESIDUE_GT_HALF
		default:
			res = const_RESIDUE_HALF
		}
	}
	resultQExp := -((qe + m) / 2) // qe and m even
	result := finalize_256_ctxnull(false, resultQExp, sU, res, rounding, ctxnull)
	if res == const_RESIDUE_EXACT {
		// Exact if the digits the rounding dropped were zeros; then the preferred exponent
		// -floor(Q(x)/2), or as near as 34 digits allow.
		sd := digitLen_u128(s[0], s[1]) // s <= 10^38 < 2^127
		if sd > 34 && !rSqrtMultipleOfPow10(s[:2], sd-34) {
			return result
		}
		maxToStrip := -(q >> 1) - d128_qExp(result)
		if maxToStrip > 0 {
			return d128_stripTrailingZeros(result, maxToStrip)
		}
	}
	return result
}
