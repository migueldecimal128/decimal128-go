// Binary floating point of bn 64-bit words: add, multiply, divide, square root and times a
// power of ten, each right to a few last bits. Used at 6 and 12 words by the wide-precision
// kernel (wide_precision_kernel.go) and at 4 by the fixed-point hyperbolic functions
// (fixed_point_hyperbolic.go). Ported from decimal128-c (core/src/WidePrecisionArithmeticBody.h),
// which ported it from decimal128-c-libbid 648b420 (src/bid_wide_impl.h).
// A number is (-1)^neg * 0.w * 2^e, with the top bit of w set, or zero, with w all 0.
//
// In Go: C includes the body once for each word count BN and names its functions
// name_wBN; here each function takes the word count bn (4, 6 or 12) as its first
// parameter, and a wideFloat keeps room for 12 words, of which it uses the low bn.

package decimal128

import (
	"math"
	"math/bits"
)

// wideFloat (C's wf) is (-1)^neg * 0.w[0:bn] * 2^e.
type wideFloat struct {
	w   [12]uint64
	e   int
	neg bool
}

// wideIsZero (C's isZero).
func wideIsZero(bn int, a *wideFloat) bool { return a.w[bn-1] == 0 }

// wideNorm (C's norm) normalizes w, at least bn + 1 words, times 2^e. A Go shift by 64
// gives 0, so a shift of 0 needs no case of its own.
func wideNorm(bn int, w []uint64, e int, neg bool) wideFloat {
	var r wideFloat
	n := len(w)
	top := n - 1
	for top >= 0 && w[top] == 0 {
		top--
	}
	if top < 0 {
		return r
	}
	sh := uint(bits.LeadingZeros64(w[top]))
	i := 0
	for ; i < bn && top-i-1 >= 0; i++ {
		r.w[bn-1-i] = (w[top-i] << sh) | (w[top-i-1] >> (64 - sh))
	}
	if i < bn {
		r.w[bn-1-i] = w[top-i] << sh // the last word; any below it are 0
	}
	r.e = e - 64*(n-1-top) - int(sh)
	r.neg = neg
	return r
}

// wideOf (C's of).
func wideOf(bn int, v int64) wideFloat {
	var w [13]uint64
	if v < 0 {
		w[bn] = uint64(0) - uint64(v)
	} else {
		w[bn] = uint64(v)
	}
	return wideNorm(bn, w[:bn+1], 64, v < 0)
}

// wideOf128 (C's of128).
func wideOf128(bn int, c unsignedInt128) wideFloat {
	var w [13]uint64
	w[bn] = c.hi
	w[bn-1] = c.lo
	return wideNorm(bn, w[:bn+1], 128, false)
}

// wideLoad (C's load) takes the top bn of 12 words.
func wideLoad(bn int, c *[12]uint64, e int) wideFloat {
	r := wideFloat{e: e}
	for i := 0; i < bn; i++ {
		r.w[i] = c[12-bn+i]
	}
	return r
}

// wideMul (C's mul).
func wideMul(bn int, a, b wideFloat) wideFloat {
	var p [24]uint64
	wordsMultiply(p[:2*bn], a.w[:bn], b.w[:bn])
	return wideNorm(bn, p[:2*bn], a.e+b.e, a.neg != b.neg)
}

// wideSquare (C's sqr) returns a^2, the same as wideMul(bn, a, a): the exact square,
// normalized.
func wideSquare(bn int, a wideFloat) wideFloat {
	var p [24]uint64
	wordsSquare(p[:2*bn], a.w[:bn])
	return wideNorm(bn, p[:2*bn], 2*a.e, false)
}

// wideMulw (C's mulw) returns a * m.
func wideMulw(bn int, a wideFloat, m uint64) wideFloat {
	var p [13]uint64
	mw := [1]uint64{m}
	wordsMultiply(p[:bn+1], mw[:], a.w[:bn])
	return wideNorm(bn, p[:bn+1], a.e+64, a.neg)
}

// wideDivw (C's divw) returns a / d. A d below 2^32 takes two machine divisions a word
// (divideBySmallWord), where bits.Div64 is many steps: the same quotient.
func wideDivw(bn int, a wideFloat, d uint64) wideFloat {
	var q [14]uint64
	var r uint64
	if d>>32 == 0 {
		for i := bn + 1; i >= 2; i-- {
			q[i], r = divideBySmallWord(r, a.w[i-2], d)
		}
		q[1], r = divideBySmallWord(r, 0, d)
		q[0], _ = divideBySmallWord(r, 0, d)
		return wideNorm(bn, q[:bn+2], a.e, a.neg)
	}
	for i := bn + 1; i >= 0; i-- {
		var lo uint64
		if i >= 2 {
			lo = a.w[i-2]
		}
		q[i], r = bits.Div64(r, lo, d)
	}
	return wideNorm(bn, q[:bn+2], a.e, a.neg)
}

// wideDivPow10w (C's divPow10w) returns a / 10^k, k from 0 to 19: wideDivw by 10^k with
// reciprocal multiplies, no divide.
func wideDivPow10w(bn int, a wideFloat, k int) wideFloat {
	var q [14]uint64
	copy(q[2:bn+2], a.w[:bn])
	wordsDivPow10(q[:bn+2], k, 0)
	return wideNorm(bn, q[:bn+2], a.e, a.neg)
}

// wideNegate (C's negate).
func wideNegate(a wideFloat) wideFloat {
	a.neg = !a.neg
	return a
}

// wideScale (C's scale) returns a * 2^n.
func wideScale(a wideFloat, n int) wideFloat {
	a.e += n
	return a
}

// wideAdd (C's add).
func wideAdd(bn int, a, b wideFloat) wideFloat {
	if wideIsZero(bn, &a) {
		return b
	}
	if wideIsZero(bn, &b) {
		return a
	}
	if a.e < b.e {
		a, b = b, a
	}
	if a.e-b.e > 64*(bn+1) {
		return a
	}
	var x, y, z [14]uint64
	var c uint64
	for i := 0; i < bn; i++ {
		x[i+1] = a.w[i]
		y[i+1] = b.w[i]
	}
	wordsShiftRight(z[:bn+2], y[:bn+2], a.e-b.e)
	if a.neg == b.neg {
		for i := 0; i < bn+2; i++ {
			x[i], c = bits.Add64(x[i], z[i], c)
		}
		return wideNorm(bn, x[:bn+2], a.e+64, a.neg)
	}
	for i := 0; i < bn+2; i++ {
		x[i], c = bits.Sub64(x[i], z[i], c)
	}
	if c != 0 {
		wordsNegate(x[:bn+2])
	}
	return wideNorm(bn, x[:bn+2], a.e+64, a.neg != (c != 0))
}

// wideSub (C's sub).
func wideSub(bn int, a, b wideFloat) wideFloat { return wideAdd(bn, a, wideNegate(b)) }

// wideToDouble (C's toDouble), for |exponent| below 1000.
func wideToDouble(bn int, a wideFloat) float64 {
	d := math.Ldexp(float64(a.w[bn-1])+float64(a.w[bn-2])*0x1p-64, a.e-64)
	if a.neg {
		return -d
	}
	return d
}

// wideOfDouble (C's ofDouble).
func wideOfDouble(bn int, d float64) wideFloat {
	m, e := math.Frexp(d)
	return wideScale(wideOf(bn, int64(math.Ldexp(m, 53))), e-53)
}

// wideInv (C's inv) returns 1 / a.
func wideInv(bn int, a wideFloat) wideFloat {
	e := a.e
	a.e = 0
	r := wideOfDouble(bn, 1/wideToDouble(bn, a))
	for b := 50; b < 64*bn; b *= 2 {
		r = wideAdd(bn, r, wideMul(bn, r, wideSub(bn, wideOf(bn, 1), wideMul(bn, a, r))))
	}
	return wideScale(r, -e)
}

// wideDiv (C's div).
func wideDiv(bn int, a, b wideFloat) wideFloat { return wideMul(bn, a, wideInv(bn, b)) }

// widePow10 (C's pow10) returns a * 10^j.
func widePow10(bn int, a wideFloat, j int) wideFloat {
	n := j
	if j < 0 {
		n = -j
	}
	if n <= 76 {
		for ; n > 0; n -= 19 {
			t := min(n, 19)
			if j < 0 {
				a = wideDivPow10w(bn, a, t)
			} else {
				a = wideMulw(bn, a, p10lo(t))
			}
		}
		return a
	}
	r, p := wideOf(bn, 1), wideOf(bn, 10)
	for ; n > 0; n >>= 1 {
		if (n & 1) != 0 {
			r = wideMul(bn, r, p)
		}
		p = wideSquare(bn, p)
	}
	if j < 0 {
		return wideDiv(bn, a, r)
	}
	return wideMul(bn, a, r)
}

// wideSqrt (C's sqrt), for a >= 0.
func wideSqrt(bn int, a wideFloat) wideFloat {
	if wideIsZero(bn, &a) {
		return a
	}
	half := a.e >> 1
	a.e &= 1
	r := wideOfDouble(bn, 1/math.Sqrt(wideToDouble(bn, a)))
	for b := 50; b < 64*bn; b *= 2 {
		t := wideSub(bn, wideOf(bn, 1), wideMul(bn, a, wideSquare(bn, r)))
		r = wideAdd(bn, r, wideScale(wideMul(bn, r, t), -1))
	}
	return wideScale(wideMul(bn, a, r), half)
}
