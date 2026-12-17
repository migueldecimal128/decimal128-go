// The trigonometric functions in fixed point. The half-revolution kernels: sin and cos of
// pi g from a table of step 1/1024 and short series in 192 bits; for g below 2^-12 the
// series alone, on pi g normalized; tan and cot as sin times a Newton reciprocal of cos,
// and the reverse. sin, cos and tan of x reduce |x| / pi with 512 bits of 1/pi to the
// same kernels. The inverse functions: the angle of a point (x, y) from a table of
// atan((2j + 1)/128), j from 0 to 63, one division and a short series; for y/x below
// 2^-11 the series alone; asin and acos through the root of 1 - a^2 by a Newton
// reciprocal root. A 4-word binary floating point (wide_precision_arithmetic.go) and a
// window of 130 bits behind them for short arguments near 0. Like
// fixed_point_hyperbolic.go's functions, each returns the correctly rounded result with
// ok true, and its flags in ctxnull, when its error bound decides the rounding, and ok
// false, with no result and no flags, when it does not; the caller then takes the
// wide-precision kernel (wide_precision_kernel.go).
//
// Ported from decimal128-c (core/src/FixedPointTrig.c, core/include/FixedPointTrig.h).

package decimal128

import (
	"math"
	"math/bits"
)

// trigRoundValue (C's roundValue in FixedPointTrig.c) returns v times 10^e10, v at least
// 10^-42 and below 2^128, rounded, its relative error being below 2^-(window + 114) (a
// 34-digit value is below 2^113 units).
func trigRoundValue(v wideFloat, e10 int, window int, neg bool, rounding round, ctxnull *context) (d128, bool) {
	m := [5]uint64{0, v.w[0], v.w[1], v.w[2], v.w[3]} // v = m / 2^(320 - v.e)
	guess := int(math.Floor((float64(v.e) - 1) * 0.30102999566398120))
	z, aboveHalf, guess, ok := fixedDecimal(m[:], 320-v.e, guess, window)
	if !ok {
		return d128{}, false
	}
	return roundFixed(neg, z, aboveHalf, guess-33+e10, rounding, ctxnull), true
}

// sinOverT (C's sinOverT): sin t / t = 1 - t^2/3! + t^4/5! - ..., for t below 2^-9.9: ten
// terms leave out less than 2^-250.
func sinOverT(t2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(10); n >= 1; n-- {
		s = wideSub(4, one, wideDivw(4, wideMul(4, t2, s), (2*n)*(2*n+1)))
	}
	return s
}

// cosSeries (C's cosSeries): cos t = 1 - t^2/2! + t^4/4! - ...
func cosSeries(t2 wideFloat) wideFloat {
	one := wideOf(4, 1)
	s := one
	for n := uint64(10); n >= 1; n-- {
		s = wideSub(4, one, wideDivw(4, wideMul(4, t2, s), (2*n-1)*(2*n)))
	}
	return s
}

// fixedShiftLeft2 (C's f3_shl2) returns the 192-bit fraction a shifted left by 2, its top
// 2 bits being 0.
func fixedShiftLeft2(a fixedPoint192) fixedPoint192 {
	return fixedPoint192{a[0] << 2, (a[1] << 2) | (a[0] >> 62), (a[2] << 2) | (a[1] >> 62)}
}

// fixedShiftLeft1 (C's f3_shl1).
func fixedShiftLeft1(a fixedPoint192) fixedPoint192 {
	return fixedPoint192{a[0] << 1, (a[1] << 1) | (a[0] >> 63), (a[2] << 1) | (a[1] >> 63)}
}

// fixedShiftLeft (C's f3_shl) returns a shifted left by z, 0 <= z < 64, its top z bits
// being 0.
func fixedShiftLeft(a fixedPoint192, z int) fixedPoint192 {
	if z == 0 {
		return a
	}
	s := uint(z)
	return fixedPoint192{a[0] << s, (a[1] << s) | (a[0] >> (64 - s)), (a[2] << s) | (a[1] >> (64 - s))}
}

// fixedShiftRight (C's f3_shr) returns a shifted right by s, s at least 0.
func fixedShiftRight(a fixedPoint192, s int) fixedPoint192 {
	var r fixedPoint192
	wordsShiftRight(r[:], a[:], s)
	return r
}

// halfReciprocal (C's halfReciprocal) returns 1/(2d) for d in [0.5, 1), in (0.5, 1): two
// Newton steps from a double, 53 -> 106 -> 212 bits. Each step is at most the true value
// (1/d (1 - (1 - dY)^2)), and the products are low, so Y never passes 1. The result is
// low by below 4 last bits.
func halfReciprocal(d fixedPoint192) fixedPoint192 {
	y := 0.5 / (float64(d[2])*0x1p-64 + float64(d[1])*0x1p-128)
	r := fixedPoint192{0, 0, ^uint64(0)}
	if y < 1 {
		r[2] = uint64(y * 0x1p64)
	}
	half := fixedPoint192{0, 0, 1 << 63}
	for i := 0; i < 2; i++ { // r += 2 r (1/2 - d r)
		p := fixedMultiply(&d, &r)
		if p[2]>>63 != 0 {
			e := fixedSubtract(&p, &half)
			t := fixedShiftLeft1(fixedMultiply(&r, &e))
			r = fixedSubtract(&r, &t)
		} else {
			e := fixedSubtract(&half, &p)
			t := fixedShiftLeft1(fixedMultiply(&r, &e))
			r, _ = fixedAdd(&r, &t)
		}
	}
	return r
}

// sinVersSeries (C's sinVersSeries): from s2 = s^2, below 2^-16.7: p = 1/3! - s^2/5! + ...
// + s^14/17! and q = 1/2! - s^2/4! + ... + s^14/16!, so that sin s = s - s s^2 p and vers
// s = 1 - cos s = s^2 q. They leave out s^19/19! and s^18/18!, below 2^-215 and 2^-202,
// and are low by below 4 last bits.
func sinVersSeries(s2 fixedPoint192) (p, q fixedPoint192) {
	p = const_FIXED_FACT[17]
	q = const_FIXED_FACT[16]
	for i := 15; i >= 3; i -= 2 {
		t := fixedMultiply(&s2, &p)
		p = fixedSubtract(&const_FIXED_FACT[i], &t)
	}
	for i := 14; i >= 2; i -= 2 {
		t := fixedMultiply(&s2, &q)
		q = fixedSubtract(&const_FIXED_FACT[i], &t)
	}
	return p, q
}

// sinTimesSeries returns s - s (s2 p), sin s from sinVersSeries's p.
func sinTimesSeries(s, s2, p fixedPoint192) fixedPoint192 {
	t := fixedMultiply(&s2, &p)
	t = fixedMultiply(&s, &t)
	return fixedSubtract(&s, &t)
}

// rotate (C's rotate) is the rotation by an angle A of the table: from sin s and vers s =
// 1 - cos s to sin(A + s) and vers(A + s), with sin A and vers A from the table.
//
//	sin(A + s) = sin A - sin A vers s + sin s - vers A sin s
//	vers(A + s) = vers A + vers s - vers A vers s + sin A sin s
//
// Every term is in [0, 1), and the sums are too; fixedPoint192 arithmetic wraps, so the
// order is free.
func rotate(sinA, versA *fixedPoint192, sn, vs *fixedPoint192) {
	sa, va := *sinA, *versA
	m1 := fixedMultiply(&sa, vs)
	a := fixedSubtract(&sa, &m1)
	m2 := fixedMultiply(&va, sn)
	b := fixedSubtract(sn, &m2)
	s, _ := fixedAdd(&a, &b)
	c, _ := fixedAdd(&va, vs)
	m3 := fixedMultiply(&va, vs)
	c = fixedSubtract(&c, &m3)
	m4 := fixedMultiply(&sa, sn)
	v, _ := fixedAdd(&c, &m4)
	*sn = s
	*vs = v
}

// roundWords (C's roundWords) returns m / 2^sh times 10^e10, m three words, rounded: sh
// at least 0 is made at least 192 by three words below m. A negative sh (from a large tan
// or cot) leaves m / 2^sh a whole number, with no fraction bits to round by:
// fixedDecimal, which cannot take that shift, would decline it, below 10^34 as within any
// window of 0 and above it as more than 34 digits. It is declined here.
func roundWords(m fixedPoint192, sh int, e10 int, window int, neg bool, rounding round, ctxnull *context) (d128, bool) {
	if sh < 0 {
		return d128{}, false
	}
	var top int
	if m[2] != 0 {
		top = 128 + bits.Len64(m[2])
	} else if m[1] != 0 {
		top = 64 + bits.Len64(m[1])
	} else {
		top = bits.Len64(m[0])
	}
	guess := int(math.Floor(float64(top-sh-1) * 0.30102999566398120))
	w := [6]uint64{0, 0, 0, m[0], m[1], m[2]}
	z, aboveHalf, guess, ok := fixedDecimal(w[:], sh+192, guess, window)
	if !ok {
		return d128{}, false
	}
	return roundFixed(neg, z, aboveHalf, guess-33+e10, rounding, ctxnull), true
}

// fixedPointTrigPi (C's fixedPointTrigPi) returns fn of pi g for the g that
// widePrecisionTrigPi takes: for cos, at least 10^-18.
func fixedPointTrigPi(fn wideTrigPi, neg bool, n unsignedInt128, k int, a int, rounding round, ctxnull *context) (d128, bool) {
	sci := digitLen_u128(n.lo, n.hi) - k // g is below 10^sci
	if sci <= -40 {                      // the series' second term is below 10^-79 of the first
		if fn != const_WIDE_SIN_PI && fn != const_WIDE_TAN_PI { // not taken: see the caller
			return d128{}, false
		}
		// pi n / 2^a / 100, times 10^(2 - k), below 10^33 for fixedDecimal: sin a little
		// below, tan a little above
		v := wideDivw(4, wideScale(wideMul(4, wideLoad(4, &const_WIDE_PI, 2), wideOf128(4, n)), -a), 100)
		return trigRoundValue(v, 2-k, 130, neg, rounding, ctxnull)
	}
	var o [7]uint64
	sh := wordsDecimal(&o, n, -k) + a // g = o / 2^sh, o at least 2^255
	return trigPiOfWords(fn, neg, o[:], sh, 250, rounding, ctxnull)
}

// trigPiOfWords (C's trigPiOfWords) returns fn of pi g, g = o / 2^sh in (0, 1/4], o of
// len(o) words (at most 10) and at least 2^255, its relative error below 2^-rel.
func trigPiOfWords(fn wideTrigPi, neg bool, o []uint64, sh int, rel int, rounding round, ctxnull *context) (d128, bool) {
	// sin pi g = sn / 2^(192 + zs), vers pi g = vs / 2^192
	var sn, vs fixedPoint192
	var zs int
	top := len(o) - 1
	for o[top] == 0 {
		top--
	}
	nbits := 64*top + bits.Len64(o[top])     // g in [2^(nbits - 1 - sh), 2^(nbits - sh))
	zg := sh - nbits                         // g = G 2^-zg, G in [1/2, 1)
	if fn == const_WIDE_COS_PI && zg >= 61 { // 1 - (pi g)^2/2, below a tenth of a unit from 1
		return fixedNudge(neg, unsignedInt128{lo: 1}, 0, false, rounding, ctxnull), true
	}
	if zg >= 13 { // g below 2^-12: t = pi g = T 2^(2 - zg), T = (pi/4) G in [0.39, 0.79)
		var gw, t2 fixedPoint192
		wordsShiftRight(gw[:], o, nbits-192) // G's 192 bits, low by below 1
		t := fixedMultiply(&const_TRIG_PI_OVER_4, &gw)
		tt := fixedSquare(&t) // t^2 = tt 2^(4 - 2 zg), 2 zg - 4 at least 22
		wordsShiftRight(t2[:], tt[:], 2*zg-4)
		p, q := sinVersSeries(t2)
		sn = sinTimesSeries(t, t2, p)
		vs = fixedMultiply(&t2, &q)
		zs = zg - 2
	} else {
		// g = j/1024 + h, h below 2^-10, and s = pi h below 2^-8.3
		var f [4]uint64
		wordsShiftRight(f[:], o, sh-256) // g's 256 fraction bits
		j := f[3] >> 54
		h := fixedPoint192{f[1], f[2], f[3] & ((1 << 54) - 1)}
		h4 := fixedShiftLeft2(h)
		s := fixedMultiply(&const_TRIG_PI_OVER_4, &h4)
		s2 := fixedSquare(&s)
		p, q := sinVersSeries(s2)
		sn = sinTimesSeries(s, s2, p)
		vs = fixedMultiply(&s2, &q)
		rotate(&const_TRIG_SIN[j], &const_TRIG_VERS[j], &sn, &vs)
		zs = 0
	}
	// Error. Table: g's 192 bits are low by below 1 last bit (2^-192), so s is by below 1 +
	// pi/4 + 1; the series are low by below 4; the rotation adds 0.5 for each table value
	// and below 1 for each product: sin and vers are within 16 last bits, 2^-188, and sin is
	// at least sin(pi 2^-12), above 2^-10.4: within 2^-177.6 of it. Series: T is within 3 of
	// its last bits and T at least 0.39, so sin is within 2^-188 of it, vers within 2^-190.
	// cos = 1 - vers is at least cos(pi/4), above 2^-0.6: within 2^-187.4 of it. The
	// reciprocals are low by below 4 last bits of 1/2 and the products by 1: tan and cot are
	// within 2^-177.4 of them.
	// Windows: R - 114, R being 177 or 187. An error of g below 2^-rel of it adds below
	// 2^(1 - rel) to each result (sin pi g, cos pi g, tan pi g and cot pi g change by at most
	// 1.6 times as much as g, relatively, for g in (0, 1/4]): the windows are at most
	// rel - 116.
	cp := rel - 116
	if cp < 20 {
		return d128{}, false
	}
	// 1 - vers; for a g below about 2^-96 vers is 0 in 192 bits, and 1 - 2^-192 stands for 1
	c := fixedPoint192{^uint64(0), ^uint64(0), ^uint64(0)}
	if (vs[0] | vs[1] | vs[2]) != 0 {
		zero := fixedPoint192{}
		c = fixedSubtract(&zero, &vs)
	}
	switch fn {
	case const_WIDE_SIN_PI:
		return roundWords(sn, 192+zs, 0, min(cp, 62), neg, rounding, ctxnull)
	case const_WIDE_COS_PI:
		return roundWords(c, 192, 0, min(cp, 72), neg, rounding, ctxnull)
	case const_WIDE_TAN_PI: // sin / cos = 2 sin (1/(2 cos))
		hr := halfReciprocal(c)
		return roundWords(fixedMultiply(&sn, &hr), 191+zs, 0, min(cp, 62), neg, rounding, ctxnull)
	default: // cos / sin, sin normalized to [1/2, 1) by z
		z := 64 - bits.Len64(sn[2])
		hr := halfReciprocal(fixedShiftLeft(sn, z))
		return roundWords(fixedMultiply(&c, &hr), 191-z-zs, 0, min(cp, 62), neg, rounding, ctxnull)
	}
}

// fixedFractionOfTen (C's fixedFractionOfTen) returns c mod 10^k, and whether c / 10^k,
// rounded down, is odd: k from 1 to 34, c below 10^34.
func fixedFractionOfTen(c unsignedInt128, k int) (unsignedInt128, bool) {
	t := p10lo(min(k, 19))
	q, r := divideUnsigned128ByWord(c, t) // r is below t, so its low word is all of it
	if k <= 19 {
		return unsignedInt128{lo: r}, (q.lo & 1) != 0
	}
	u := p10lo(k - 19)
	q2 := q.lo / u // q is below 10^15
	hi, lo := bits.Mul64(q.lo-q2*u, t)
	var cy uint64
	lo, cy = bits.Add64(lo, r, 0)
	return unsignedInt128{lo: lo, hi: hi + cy}, (q2 & 1) != 0
}

// Ten-word numbers, least significant word first.

// words10ShiftLeft1 (C's w10_shl1).
func words10ShiftLeft1(r, a *[10]uint64) {
	for i := 9; i > 0; i-- {
		r[i] = (a[i] << 1) | (a[i-1] >> 63)
	}
	r[0] = a[0] << 1
}

// words10Less (C's w10_less).
func words10Less(a, b *[10]uint64) bool {
	for i := 9; i >= 0; i-- {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// words10Subtract (C's w10_sub).
func words10Subtract(r, a, b *[10]uint64) {
	var borrow uint64
	for i := 0; i < 10; i++ {
		r[i], borrow = bits.Sub64(a[i], b[i], borrow)
	}
}

// trigPiOfFraction (C's trigPiOfFraction) returns fn of pi g for g = G / (2^(512 + a)
// 10^k), G of ten words, whose error is below 2^(128 + a) of its last places: G scaled by
// 10^-k as wordsDecimal does (fixed_point_exp_log.go), its relative error then 2^-250
// more.
func trigPiOfFraction(fn wideTrigPi, neg bool, g *[10]uint64, a int, k int, rounding round, ctxnull *context) (d128, bool) {
	top := 9
	for top >= 0 && g[top] == 0 {
		top--
	}
	if top < 0 {
		return d128{}, false
	}
	nbits := 64*top + bits.Len64(g[top])
	if nbits < 256 { // too near a multiple of pi/2 for 192 bits
		return d128{}, false
	}
	rel := min(nbits-1-128-a, 250)
	var a4 [4]uint64
	wordsShiftRight(a4[:], g[:], nbits-256) // the top 256 bits, low by below 2^-255 of them
	if k == 0 {
		return trigPiOfWords(fn, neg, a4[:], 768+a-nbits, rel, rounding, ctxnull)
	}
	j := (15 + k) >> 4
	m := [1]uint64{p10lo(16*j - k)}
	var t5 [5]uint64
	var o [9]uint64
	wordsMultiply(t5[:], a4[:], m[:])
	wordsMultiply(o[:], t5[:], const_FIXED_P10[j][:])
	return trigPiOfWords(fn, neg, o[:], int(const_FIXED_P10_SHIFT[j])+768+a-nbits, rel, rounding, ctxnull)
}

// fixedPointTrig (C's fixedPointTrig) returns sin, cos or tan of x = (-1)^xneg c 10^q,
// |x| at least 10^-20 and, for q above 0, c 10^q below 2^128: |x| / pi with 512 bits of
// 1/pi, its integer part split off exactly and its fraction folded as fixedPointTrigPi's
// caller does, then the same kernels. The bits a fraction loses near a multiple of pi/2
// narrow the rounding window, so that a result it cannot decide goes to the
// wide-precision kernel (widePrecisionTrig).
func fixedPointTrig(fn wideTrig, xneg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	// |x| / pi = c 10^q / pi = y / (2^512 10^k): y low by below X 2^-512 of a unit, below
	// 2^128 last places.
	x := c
	for i := q; i > 0; i -= 19 {
		t := p10lo(min(i, 19))
		hi, lo := bits.Mul64(x.lo, t)
		x = unsignedInt128{lo: lo, hi: hi + x.hi*t}
	}
	k := 0
	if q < 0 {
		k = -q
	}
	var y [10]uint64
	xw := [2]uint64{x.lo, x.hi}
	wordsMultiply(y[:], const_TRIG_INV_PI[:], xw[:])
	if k > 34 { // |x| below 1/10: g = |x| / pi
		kn, neg := const_WIDE_TAN_PI, xneg
		switch fn {
		case const_WIDE_SIN:
			kn = const_WIDE_SIN_PI
		case const_WIDE_COS:
			kn, neg = const_WIDE_COS_PI, false
		}
		return trigPiOfFraction(kn, neg, &y, 0, k, rounding, ctxnull)
	}
	// |x| / pi = m + N / D, D = 10^k 2^512, m odd or even: the integer part of y, below
	// 2^112, split exactly by 10^k
	var odd bool
	yi, ri := unsignedInt128{lo: y[8], hi: y[9]}, unsignedInt128{}
	if k == 0 {
		odd = (y[8] & 1) != 0
	} else {
		ri, odd = fixedFractionOfTen(yi, k)
	}
	ten := powerOfTen128(k)
	n := [10]uint64{y[0], y[1], y[2], y[3], y[4], y[5], y[6], y[7], ri.lo, ri.hi}
	d := [10]uint64{0, 0, 0, 0, 0, 0, 0, 0, ten.lo, ten.hi}
	var n2, n4, g [10]uint64
	// sin pi (m + f) = (-1)^m sin pi f, cos likewise; tan has the period 1
	neg := xneg
	switch fn {
	case const_WIDE_SIN:
		neg = xneg != odd
	case const_WIDE_COS:
		neg = odd
	}
	words10ShiftLeft1(&n2, &n)
	if words10Less(&d, &n2) { // f above 1/2: sin pi (1 - f) = sin pi f, cos and tan change sign
		words10Subtract(&n, &d, &n)
		words10ShiftLeft1(&n2, &n)
		if fn != const_WIDE_SIN {
			neg = !neg
		}
	}
	words10ShiftLeft1(&n4, &n2)
	near := !words10Less(&d, &n4) // f at most 1/4
	var kn wideTrigPi
	switch fn {
	case const_WIDE_SIN:
		kn = const_WIDE_COS_PI
		if near {
			kn = const_WIDE_SIN_PI
		}
	case const_WIDE_COS:
		kn = const_WIDE_SIN_PI
		if near {
			kn = const_WIDE_COS_PI
		}
	default:
		kn = const_WIDE_COT_PI
		if near {
			kn = const_WIDE_TAN_PI
		}
	}
	if near {
		return trigPiOfFraction(kn, neg, &n, 0, k, rounding, ctxnull)
	}
	words10Subtract(&g, &d, &n2) // 1/2 - f, times 2
	return trigPiOfFraction(kn, neg, &g, 1, k, rounding, ctxnull)
}

// fixedPointTrigNearZero (C's fixedPointTrigNearZero) is fixedPointTrig for |x| from
// 10^-20 to below 10^-3, in a 4-word binary floating point and a window of 130 bits, for
// the short x whose series' first terms are exact in 34 digits and so leave the result
// too near a rounding boundary for fixedPointTrig.
func fixedPointTrigNearZero(fn wideTrig, xneg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	// The series in x itself, each 4-word step within 2^-252 of it: R above 244, so the
	// window can be 130, as for the hyperbolic functions near 0. It must be that wide for a
	// short x, whose first terms can be exact in 34 digits: cos 1E-15 = 1 - 5E-31 + 4.2E-62.
	x := widePow10(4, wideOf128(4, c), q)
	x2 := wideMul(4, x, x)
	var v wideFloat
	switch fn {
	case const_WIDE_SIN:
		v = wideMul(4, x, sinOverT(x2))
	case const_WIDE_COS:
		v = cosSeries(x2)
	default:
		v = wideDiv(4, wideMul(4, x, sinOverT(x2)), cosSeries(x2))
	}
	return trigRoundValue(v, 0, 130, fn != const_WIDE_COS && xneg, rounding, ctxnull)
}

// ---- The inverse functions: the angle of a point (x, y), from atan((2j + 1)/128) and one
// division.

// The terms of the arctangent series: for r below 2^-6.9 (the table's steps), 14 leave out
// below r^31/31 < 2^-216 of r; for t below 2^-11 (the small arguments), 9 leave out below
// t^20 < 2^-220.
const (
	const_ATAN_TABLE_TERMS = 14
	const_ATAN_SMALL_TERMS = 9
)

// atanSeries (C's atanSeries): atan r = r - r r^2 (1/3 - r^2/5 + ...), from r and r^2, low
// by below 4 last bits.
func atanSeries(r, r2 fixedPoint192, terms int) fixedPoint192 {
	p := const_TRIG_ODD_INV[terms]
	for k := terms - 1; k >= 1; k-- {
		t := fixedMultiply(&r2, &p)
		p = fixedSubtract(&const_TRIG_ODD_INV[k], &t)
	}
	return sinTimesSeries(r, r2, p)
}

// decimalToBinary (C's decimalToBinary) returns c 10^q, c nonzero and q from -80 to 76, as
// m 2^(e - 192), m's top bit set: within 2^-189 of it.
func decimalToBinary(c unsignedInt128, q int) (m fixedPoint192, e int) {
	if q < 0 { // c 10^q = p / 2^sh, p at least 2^255 (c at least 1, 10^q's words normalized)
		var p [7]uint64
		sh, top := wordsDecimal(&p, c, q), 6
		for p[top] == 0 {
			top--
		}
		nbits := 64*top + bits.Len64(p[top])
		wordsShiftRight(m[:], p[:], nbits-192)
		return m, nbits - sh
	}
	if q == 0 && c.hi == 0 && c.lo == 1 { // 1, as atan's x
		return fixedPoint192{0, 0, 1 << 63}, 1
	}
	var w [9]uint64 // the value is w / 2^192: three zero words, then c 10^q
	t := powerOfTen128(min(q, 38))
	cw, tw := [2]uint64{c.lo, c.hi}, [2]uint64{t.lo, t.hi}
	wordsMultiply(w[3:7], cw[:], tw[:])
	if q > 38 {
		u := [4]uint64{w[3], w[4], w[5], w[6]}
		t = powerOfTen128(q - 38)
		tw = [2]uint64{t.lo, t.hi}
		wordsMultiply(w[3:9], u[:], tw[:])
	}
	top := 8
	for w[top] == 0 {
		top--
	}
	nbits := 64*top + bits.Len64(w[top])
	wordsShiftRight(m[:], w[:], nbits-192)
	return m, nbits - 192
}

// atanOfTable (C's atanOfTable) returns atan(y/x) for y/x from 2^-12 to 1 (and a little
// beyond, from a rounded y or x), x in [1/4, 1/2) and y at most x, in 192 fraction bits:
// j from the doubles of y/x, c = (2j + 1)/128 and atan(y/x) = atan c + atan r, r = (y - c
// x)/(x + c y), |r| at most 1/128 and a little.
func atanOfTable(y, x fixedPoint192) fixedPoint192 {
	t := (float64(y[2]) + float64(y[1])*0x1p-64) / (float64(x[2]) + float64(x[1])*0x1p-64)
	j := uint(t * 64)
	if j > 63 {
		j = 63
	}
	c := fixedPoint192{0, 0, uint64(2*j+1) << 57}
	cx := fixedMultiply(&c, &x)
	num := fixedSubtract(&y, &cx)
	below := (num[2] >> 63) != 0 // y/x below c
	if below {
		zero := fixedPoint192{}
		num = fixedSubtract(&zero, &num)
	}
	cy := fixedMultiply(&c, &y)
	den, _ := fixedAdd(&x, &cy) // in [1/4, 1)
	s := 1
	if (den[2] >> 63) == 0 {
		den = fixedShiftLeft1(den)
		s = 2
	}
	hr := halfReciprocal(den)
	r := fixedShiftLeft(fixedMultiply(&num, &hr), s)
	a := atanSeries(r, fixedSquare(&r), const_ATAN_TABLE_TERMS)
	if below {
		return fixedSubtract(&const_TRIG_ATAN_MID[j], &a)
	}
	sum, _ := fixedAdd(&const_TRIG_ATAN_MID[j], &a)
	return sum
}

// angleRound (C's angleRound) returns the angle of the point (x, y) or, if left, (-x, y),
// x = xm 2^(ex - 192) and y = ym 2^(ey - 192) above 0, xm and ym with their top bits set,
// each within 2^-186 of it; in radians, or divided by pi if pi; times 10^e10, with the
// sign neg, rounded.
func angleRound(pi, neg, left bool, ym fixedPoint192, ey int, xm fixedPoint192, ex int, e10 int, rounding round, ctxnull *context) (d128, bool) {
	swap := ey > ex || (ey == ex && (ym[2] > xm[2] || (ym[2] == xm[2] && (ym[1] > xm[1] ||
		(ym[1] == xm[1] && ym[0] > xm[0])))))
	if swap { // the angle is pi/2 less atan(x/y)
		ym, xm = xm, ym
		ey, ex = ex, ey
	}
	d := ey - ex // y/x below 2^(d + 1)
	var zt int
	var phi fixedPoint192 // atan(y/x) = phi 2^-(192 + zt)
	if d <= -12 {         // below 2^-11: the series alone, on y/x normalized
		hr := halfReciprocal(xm)
		t := fixedMultiply(&ym, &hr) // ym / (2 xm) in (1/4, 1)
		s := 1
		if (t[2] >> 63) != 0 {
			s = 0
		}
		t = fixedShiftLeft(t, s)
		zt = s - d - 1 // y/x = t 2^-zt, zt at least 11
		phi = atanSeries(t, fixedShiftRight(fixedSquare(&t), 2*zt), const_ATAN_SMALL_TERMS)
	} else {
		phi = atanOfTable(fixedShiftRight(ym, 1-d), fixedShiftRight(xm, 1))
		zt = 0
	}
	var v fixedPoint192
	var sh int
	if !swap && !left {
		v = phi
		sh = 192 + zt
	} else { // 190 fraction bits: const_TRIG_PI_OVER_4 is pi in them
		pi190, p := const_TRIG_PI_OVER_4, fixedShiftRight(phi, zt+2)
		v = p
		if swap {
			h := fixedShiftRight(pi190, 1)
			v = fixedSubtract(&h, &p)
		}
		if left {
			v = fixedSubtract(&pi190, &v)
		}
		sh = 190
	}
	if pi { // 1/pi in 192 bits, low by below 1
		invPi := fixedPoint192{const_TRIG_INV_PI[5], const_TRIG_INV_PI[6], const_TRIG_INV_PI[7]}
		v = fixedMultiply(&v, &invPi)
	}
	// Error. y/x is within 2^-185 of it (each part within 2^-186), and atan changes
	// relatively less than its argument; the series and the reductions add below 8 last bits
	// of 2^-192 and of the table value, and phi is at least atan 2^-12 on the table: phi is
	// within 2^-172.9 of it. After a subtraction from pi/2 or pi, at least pi/4, below
	// 2^-185; the product by 1/pi adds 2^-189: R is at least 172, and the window, R - 114,
	// 56 leaves a margin.
	return roundWords(v, sh, e10, 56, neg, rounding, ctxnull)
}

// fixedPointAngle (C's fixedPointAngle) returns the angle of the point (xc, yc 10^q) or,
// if left, (-xc, yc 10^q), yc and xc nonzero, in radians or, if pi, in half-revolutions,
// times 10^e10, with the sign neg. q from -73 to 73.
func fixedPointAngle(pi, neg, left bool, yc, xc unsignedInt128, q int, e10 int, rounding round, ctxnull *context) (d128, bool) {
	ym, ey := decimalToBinary(yc, q)
	xm, ex := decimalToBinary(xc, 0)
	return angleRound(pi, neg, left, ym, ey, xm, ex, e10, rounding, ctxnull)
}

// halfRootReciprocal (C's halfRootReciprocal) returns 1/(2 sqrt v) for v in [1/4, 1), in
// (1/2, 1]: two Newton steps from a double, 53 -> 106 -> 212 bits, s += 2 s (1/4 - v s^2).
// Within 4 last bits.
func halfRootReciprocal(v fixedPoint192) fixedPoint192 {
	y := 0.5 / math.Sqrt(float64(v[2])*0x1p-64+float64(v[1])*0x1p-128)
	s := fixedPoint192{0, 0, ^uint64(0)}
	if y < 1 {
		s[2] = uint64(y * 0x1p64)
	}
	quarter := fixedPoint192{0, 0, 1 << 62}
	for i := 0; i < 2; i++ {
		ss := fixedSquare(&s)
		vs := fixedMultiply(&v, &ss)
		e := fixedSubtract(&vs, &quarter) // v s^2 - 1/4, small
		if (e[2] >> 63) != 0 {
			zero := fixedPoint192{}
			ne := fixedSubtract(&zero, &e)
			t := fixedShiftLeft1(fixedMultiply(&s, &ne))
			s, _ = fixedAdd(&s, &t)
		} else {
			t := fixedShiftLeft1(fixedMultiply(&s, &e))
			s = fixedSubtract(&s, &t)
		}
	}
	return s
}

// fixedPointArcSinCos (C's fixedPointArcSinCos) returns asin (or acos, if acos) of a =
// (-1)^neg c 10^q, |a| from 10^-74 to below 1, in radians or, if pi, in half-revolutions.
func fixedPointArcSinCos(acos, pi, neg bool, c unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	am, ea := decimalToBinary(c, q)
	// 1 - a^2 = vm 2^(ev - 192)
	var vm fixedPoint192
	var ev int
	if q+digitLen_u128(c.lo, c.hi) == 0 { // a from 1/10 to 1: (1 - a)(1 + a), 1 - a exact
		one := powerOfTen128(-q)
		um, eu := decimalToBinary(subtractUnsigned128(one, c), q)
		wm, ew := decimalToBinary(addUnsigned128(one, c), q)
		vm = fixedMultiply(&um, &wm)
		ev = eu + ew
		if (vm[2] >> 63) == 0 {
			vm = fixedShiftLeft1(vm)
			ev--
		}
	} else { // a below 1/10, a^2 below 1/100; for an a below about 2^-96, a^2 is 0 in 192
		// bits, and 1 - 2^-192 stands for 1
		a2 := fixedShiftRight(fixedSquare(&am), -2*ea)
		vm = fixedPoint192{^uint64(0), ^uint64(0), ^uint64(0)}
		if (a2[0] | a2[1] | a2[2]) != 0 {
			zero := fixedPoint192{}
			vm = fixedSubtract(&zero, &a2)
		}
		ev = 0
	}
	// its root, rm 2^(er - 192): v in [1/4, 1) times 2^(an even power)
	if (ev & 1) != 0 {
		vm = fixedShiftRight(vm, 1)
		ev++
	}
	hr := halfRootReciprocal(vm)
	rm := fixedShiftLeft1(fixedMultiply(&vm, &hr)) // 2 v / (2 sqrt v), in [1/2, 1)
	er := ev / 2
	if (rm[2] >> 63) == 0 { // only for a v of 1/4 less its last bits
		rm = fixedShiftLeft1(rm)
		er--
	}
	// asin a = atan2(a, root), acos a = atan2(root, a)
	if acos {
		return angleRound(pi, false, neg, rm, er, am, ea, 0, rounding, ctxnull)
	}
	return angleRound(pi, neg, false, am, ea, rm, er, 0, rounding, ctxnull)
}

// fixedPointArcNearZero (C's fixedPointArcNearZero) returns asin (if asin) or atan of t =
// (yc / xc) 10^q, |t| from 10^-41 to below 10^-3, with the sign neg, in a 4-word binary
// floating point and a window of 130 bits, for the short t that leave the result too near
// a rounding boundary for fixedPointAngle and fixedPointArcSinCos.
func fixedPointArcNearZero(asin, neg bool, yc, xc unsignedInt128, q int, rounding round, ctxnull *context) (d128, bool) {
	// As fixedPointTrigNearZero: the series in t = y/x itself, for a short t whose first
	// terms can be exact in 34 digits (asin 6E-16 = 6E-16 + 3.6E-47 + ...). t below 10^-3:
	// 13 terms leave out below t^28 < 2^-279 of it; each 4-word step is within 2^-252, so R
	// is above 244 and the window 130.
	t := wideDiv(4, widePow10(4, wideOf128(4, yc), q), wideOf128(4, xc))
	t2, one := wideMul(4, t, t), wideOf(4, 1)
	var s wideFloat
	if asin { // asin t = t (1 + t^2/6 (1 + 9 t^2/20 (1 + ...))), the ratios (2k - 1)^2 / (2k (2k + 1))
		s = one
		for k := uint64(13); k >= 1; k-- {
			s = wideAdd(4, one, wideDivw(4, wideMulw(4, wideMul(4, t2, s), (2*k-1)*(2*k-1)), (2*k)*(2*k+1)))
		}
	} else { // atan t = t (1 - t^2/3 + t^4/5 - ...)
		s = wideDivw(4, one, 27)
		for k := uint64(12); ; k-- {
			s = wideSub(4, wideDivw(4, one, 2*k+1), wideMul(4, t2, s))
			if k == 0 {
				break
			}
		}
	}
	return trigRoundValue(wideMul(4, t, s), 0, 130, neg, rounding, ctxnull)
}
