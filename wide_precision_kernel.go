// The wide-precision kernel: binary floating point of 6, then 12, 64-bit words, for the
// results the fixed-point paths cannot decide. Slow, simple and right: ported from
// decimal128-c (core/src/WidePrecisionKernel.c, core/src/WidePrecisionKernelBody.h and
// core/src/WidePrecisionTables.h), which ported it from decimal128-c-libbid 648b420
// (src/bid_wide.c, src/bid_wide_impl.h), which checks it against a 20,000-bit oracle:
// exp, ln, the rounding test and the hyperbolic functions; its trig functions follow
// with their own step. Each operation is right to a few last bits; wideSafe leaves 80
// bits for all of them.
//
// In Go: C includes its body once for each word count (6 and 12); here each function
// takes the word count bn, as the arithmetic (wide_precision_arithmetic.go) does.

package decimal128

import "math"

// wideHyperbolic (C's WideHyperbolic) names the function.
type wideHyperbolic int

const (
	const_WIDE_SINH wideHyperbolic = iota
	const_WIDE_COSH
	const_WIDE_TANH
	const_WIDE_ASINH
	const_WIDE_ACOSH
	const_WIDE_ATANH
)

// const_WIDE_LN2 is ln 2, 768 fraction bits, 12 words, least significant first, the top
// bit of the last word set: decimal128-c-libbid 648b420 src/bid_wide_tables.h
// (make_wide_tables.py).
var const_WIDE_LN2 = [12]uint64{
	0x256fa0ec7657f74b, 0xb9ea9bc3b136603b, 0x1acbda11317c387e, 0x3e96ca16224ae8c5,
	0x27573b291169b825, 0xed2eae35c1382144, 0x559552fb4afa1b10, 0xe7b876206debac98,
	0x8a0d175b8baafa2b, 0x40f343267298b62d, 0xc9e3b39803f2f6af, 0xb17217f7d1cf79ab}

// wideSafe (C's WIDE_SAFE).
func wideSafe(bn int) int { return 64*bn - 80 }

// wideExp (C's exp) returns e^a, for |a| below 2^20.
func wideExp(bn int, a wideFloat) wideFloat {
	if wideIsZero(bn, &a) || a.e < -64*bn {
		return wideAdd(bn, wideOf(bn, 1), a)
	}
	seed := a
	if a.e < -900 {
		seed = wideOf(bn, 0)
	}
	k := int(math.Floor(wideToDouble(bn, seed)*1.4426950408889634 + 0.5))
	ak := k
	if k < 0 {
		ak = -k
	}
	r := wideSub(bn, a, wideScale(wideMulw(bn, wideLoad(bn, &const_WIDE_LN2, 0), uint64(ak)), 0))
	if k < 0 {
		r = wideAdd(bn, a, wideMulw(bn, wideLoad(bn, &const_WIDE_LN2, 0), uint64(-k)))
	}
	r.e -= 12
	s := wideOf(bn, 1)
	for n := 64 * bn / 12; n >= 1; n-- {
		s = wideAdd(bn, wideOf(bn, 1), wideDivw(bn, wideMul(bn, s, r), uint64(n)))
	}
	for i := 0; i < 12; i++ {
		s = wideMul(bn, s, s)
	}
	return wideScale(s, k)
}

// wideLn (C's ln) returns ln a, for a > 0.
func wideLn(bn int, a wideFloat) wideFloat {
	k := a.e
	a.e = 0
	if wideToDouble(bn, a) < 0.7 {
		a.e = 1
		k--
	}
	y := wideOfDouble(bn, math.Log(wideToDouble(bn, a)))
	t, s := wideSub(bn, wideMul(bn, a, wideExp(bn, wideNegate(y))), wideOf(bn, 1)), wideOf(bn, 0)
	if !wideIsZero(bn, &t) {
		for n := 64*bn/-t.e + 2; n >= 1; n-- {
			s = wideSub(bn, wideDivw(bn, wideOf(bn, 1), uint64(n)), wideMul(bn, t, s))
		}
		s = wideMul(bn, s, t)
	}
	ak := k
	if k < 0 {
		ak = -k
	}
	l := wideMulw(bn, wideLoad(bn, &const_WIDE_LN2, 0), uint64(ak))
	l.neg = k < 0
	// Near 1, where they would cancel, k is 0.
	return wideAdd(bn, l, wideAdd(bn, y, s))
}

// wideRound (C's round) rounds v, whose error is below 2^(v.e - safe). ok is false when
// it is undecided; 12 words take the result as it is.
func wideRound(bn int, v wideFloat, safe int, rounding round, ctxnull *context) (d128, bool) {
	if wideIsZero(bn, &v) || (safe < 130 && bn != 12) {
		return d128{}, false
	}
	neg := v.neg
	v.neg = false
	d := int(math.Floor((float64(v.e) - 1) * 0.30102999566398120))
	for tries := 0; tries < 4; tries++ {
		y := widePow10(bn, v, 33-d)
		if y.e < 100 || y.e > 127 { // y is near 10^33 to 10^34
			return d128{}, false
		}
		var o [6]uint64
		// the value is a / 2^(64 bn - y.e): the integer, and the 256 bits below it
		sh := 64*bn - y.e - 256
		if sh < 0 {
			sh = 0
		}
		wordsShiftRight(o[:], y.w[:bn], sh)
		z := unsignedInt128{lo: o[4], hi: o[5]}
		if !isBelow128(z, powerOfTen128(34)) {
			d++
			continue
		}
		if isBelow128(z, powerOfTen128(33)) {
			d--
			continue
		}
		f := [4]uint64{o[0] << 1, (o[1] << 1) | (o[0] >> 63), (o[2] << 1) | (o[1] >> 63), (o[3] << 1) | (o[2] >> 63)}
		window := safe - y.e
		if window > 250 {
			window = 250
		}
		const ones = ^uint64(0)
		all0, all1 := uint64(0), ones
		for left, i := window-1, 3; left > 0 && i >= 0; left, i = left-64, i-1 {
			mask := ones
			if left < 64 {
				mask = ^(ones >> uint(left))
			}
			all0 |= f[i] & mask
			all1 &= f[i] | ^mask
		}
		if (window < 8 || all0 == 0 || all1 == ones) && bn != 12 {
			return d128{}, false
		}
		coeff := fromLoHi_128_64x64(int64(z.lo), int64(z.hi))
		residue := const_RESIDUE_LT_HALF
		if (o[3] >> 63) != 0 {
			residue = const_RESIDUE_GT_HALF
		}
		return finalize_128_ctxnull(neg, d-33, coeff, residue, rounding, ctxnull), true
	}
	return d128{}, false
}

// wideHyperbolicAt (C's hyperbolic_wBN) returns fn of |x| = c 10^q, below 10^5 for sinh
// and cosh, in bn words.
func wideHyperbolicAt(bn int, fn wideHyperbolic, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	x, one := widePow10(bn, wideOf128(bn, c), q), wideOf(bn, 1)
	var v wideFloat
	safe := wideSafe(bn)
	if fn == const_WIDE_SINH || fn == const_WIDE_COSH || fn == const_WIDE_TANH {
		e := wideExp(bn, x)
		i := wideInv(bn, e)
		sum, diff := wideAdd(bn, e, i), wideSub(bn, e, i)
		if fn != const_WIDE_COSH {
			safe -= e.e - diff.e // for a small x
		}
		if fn == const_WIDE_TANH {
			v = wideDiv(bn, diff, sum)
		} else if fn == const_WIDE_SINH {
			v = wideScale(diff, -1)
		} else {
			v = wideScale(sum, -1)
		}
	} else {
		// |x - 1| exactly, for x near 1
		var unit unsignedInt128
		if q <= 0 && q >= -34 {
			unit = powerOfTen128(-q)
		}
		var less wideFloat
		if !isZeroUnsigned128(unit) {
			if isBelow128(unit, c) {
				less = widePow10(bn, wideOf128(bn, subtractUnsigned128(c, unit)), q)
			} else {
				less = widePow10(bn, wideOf128(bn, subtractUnsigned128(unit, c)), q)
			}
		} else {
			less = wideSub(bn, x, one)
		}
		less.neg = false
		if fn == const_WIDE_ATANH {
			v = wideScale(wideLn(bn, wideDiv(bn, wideAdd(bn, one, x), less)), -1)
		} else {
			var sq wideFloat
			if fn == const_WIDE_ACOSH {
				sq = wideMul(bn, less, wideAdd(bn, x, one))
			} else {
				sq = wideAdd(bn, wideMul(bn, x, x), one)
			}
			v = wideLn(bn, wideAdd(bn, x, wideSqrt(bn, sq)))
		}
		if v.e < 0 {
			safe += v.e - 1 // the logarithm of a value near 1
		}
	}
	v.neg = neg
	return wideRound(bn, v, safe, rounding, ctxnull)
}

// widePrecisionHyperbolic (C's widePrecisionHyperbolic) returns fn of x = (-1)^neg c
// 10^q, correctly rounded, with every flag. |x| is below 10^5 for sinh and cosh; not 0,
// and inside the domain (acosh: x > 1; atanh: |x| < 1); not an exact result.
func widePrecisionHyperbolic(fn wideHyperbolic, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) d128 {
	if r, ok := wideHyperbolicAt(6, fn, neg, c, q, rounding, ctxnull); ok {
		return r
	}
	if r, ok := wideHyperbolicAt(12, fn, neg, c, q, rounding, ctxnull); ok {
		return r
	}
	verify("12 words round every result", func() bool { return false })
	return const_D128_QNAN0
}
