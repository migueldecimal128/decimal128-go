// Fixed-point exp and ln, for pow (d128_pow_fixed_point.go) and the elementary
// functions (fixed_point_elementary.go). Words are least significant first. Products
// keep the high words and drop the rest, so each is low by less than one last bit.
// Ported from decimal128-c (core/include/FixedPointExpLog.h), which copied it from
// decimal128-c-libbid 7180e91 (src/bid_fixed.h and src/bid_explog.h); only expFixed
// differs: it returns the digits, the exponent and whether the fraction is above a half,
// which the caller rounds, instead of a BID value. toFixed and fixedUnitOverTen (and
// C's u128_divPow10, which is divideUnsigned128ByPowerOfTenWord here) are decimal128-c's.
//
// In Go: C's unsigned __int128 values are unsignedInt128 (two words), and its
// wraparound arithmetic on them is spelled out with math/bits; a fixedPoint192 (C's F3)
// is an array of three words.

package decimal128

import "math/bits"

// A fixedPoint192 (C's F3) has 192 fraction bits unless said otherwise.
type fixedPoint192 = [3]uint64

// multiplyAddAdd returns a * b + x + y, which always fits in 128 bits, as (hi, lo).
func multiplyAddAdd(a, b, x, y uint64) (hi, lo uint64) {
	hi, lo = bits.Mul64(a, b)
	var c uint64
	lo, c = bits.Add64(lo, x, 0)
	hi += c
	lo, c = bits.Add64(lo, y, 0)
	hi += c
	return hi, lo
}

// add128Wrapping returns a + b modulo 2^128.
func add128Wrapping(a, b unsignedInt128) unsignedInt128 {
	lo, c := bits.Add64(a.lo, b.lo, 0)
	hi, _ := bits.Add64(a.hi, b.hi, c)
	return unsignedInt128{lo, hi}
}

// isBelow128 reports a < b.
func isBelow128(a, b unsignedInt128) bool {
	return a.hi < b.hi || (a.hi == b.hi && a.lo < b.lo)
}

// powerOfTwo128 returns 2^k, k in [0, 127].
func powerOfTwo128(k int) unsignedInt128 {
	if k >= 64 {
		return unsignedInt128{hi: 1 << uint(k-64)}
	}
	return unsignedInt128{lo: 1 << uint(k)}
}

// fixedTop (C's f3_top) returns the top two words of p.
func fixedTop(p *fixedPoint192) unsignedInt128 { return unsignedInt128{lo: p[1], hi: p[2]} }

// fixedOf (C's f3_of) returns a in the top two words.
func fixedOf(a unsignedInt128) fixedPoint192 { return fixedPoint192{0, a.lo, a.hi} }

// fixedAdd (C's f3_add) returns a + b and the carry out.
func fixedAdd(a, b *fixedPoint192) (fixedPoint192, uint64) {
	var r fixedPoint192
	var c uint64
	r[0], c = bits.Add64(a[0], b[0], 0)
	r[1], c = bits.Add64(a[1], b[1], c)
	r[2], c = bits.Add64(a[2], b[2], c)
	return r, c
}

// fixedSubtract (C's f3_sub) returns a - b, modulo 2^192.
func fixedSubtract(a, b *fixedPoint192) fixedPoint192 {
	var r fixedPoint192
	var c uint64
	r[0], c = bits.Sub64(a[0], b[0], 0)
	r[1], c = bits.Sub64(a[1], b[1], c)
	r[2], _ = bits.Sub64(a[2], b[2], c)
	return r
}

// fixedMultiply (C's f3_mul) returns the high 192 bits of a * b.
func fixedMultiply(a, b *fixedPoint192) fixedPoint192 {
	t, _ := bits.Mul64(a[0], b[0])
	c, r1 := multiplyAddAdd(a[0], b[1], t, 0)
	r3, r2 := multiplyAddAdd(a[0], b[2], c, 0)
	c, _ = multiplyAddAdd(a[1], b[0], r1, 0)
	c, r2 = multiplyAddAdd(a[1], b[1], r2, c)
	r4, r3 := multiplyAddAdd(a[1], b[2], r3, c)
	c, _ = multiplyAddAdd(a[2], b[0], r2, 0)
	c, r3 = multiplyAddAdd(a[2], b[1], r3, c)
	hi, lo := multiplyAddAdd(a[2], b[2], r4, c)
	return fixedPoint192{r3, lo, hi}
}

// fixedSquare (C's f3_sqr) returns the high 192 bits of a * a: the products of two
// different words, doubled, and the squares of the words.
func fixedSquare(a *fixedPoint192) fixedPoint192 {
	h, c1 := bits.Mul64(a[0], a[1])
	h, c2 := multiplyAddAdd(a[0], a[2], h, 0)
	c4, c3 := multiplyAddAdd(a[1], a[2], h, 0)
	s0h, _ := bits.Mul64(a[0], a[0])
	s1h, s1l := bits.Mul64(a[1], a[1])
	s2h, s2l := bits.Mul64(a[2], a[2])
	var r fixedPoint192
	_, c := bits.Add64(c1<<1, s0h, 0)
	_, c = bits.Add64((c2<<1)|(c1>>63), s1l, c)
	r[0], c = bits.Add64((c3<<1)|(c2>>63), s1h, c)
	r[1], c = bits.Add64((c4<<1)|(c3>>63), s2l, c)
	r[2] = s2h + (c4 >> 63) + c
	return r
}

// multiplyHigh128 (C's mulhi128) returns the high 128 bits of a * b.
func multiplyHigh128(a, b unsignedInt128) unsignedInt128 {
	xh, xl := bits.Mul64(a.lo, b.hi)
	yh, yl := bits.Mul64(a.hi, b.lo)
	ph, _ := bits.Mul64(a.lo, b.lo)
	// m = ph + xl + yl, below 3 * 2^64
	m0, c0 := bits.Add64(ph, xl, 0)
	_, c1 := bits.Add64(m0, yl, 0)
	mHigh := c0 + c1
	hi, lo := bits.Mul64(a.hi, b.hi)
	r := unsignedInt128{lo, hi}
	r = add128Wrapping(r, unsignedInt128{lo: xh})
	r = add128Wrapping(r, unsignedInt128{lo: yh})
	return add128Wrapping(r, unsignedInt128{lo: mHigh})
}

// wordsMultiply (C's words_mul) sets r[0 : len(a)+len(b)] to a * b.
func wordsMultiply(r, a, b []uint64) {
	r = r[:len(a)+len(b)]
	clear(r)
	for i, ai := range a {
		var c uint64
		for j, bj := range b {
			c, r[i+j] = multiplyAddAdd(ai, bj, r[i+j], c)
		}
		r[i+len(b)] = c
	}
}

// wordsSquare (C's words_sqr) sets r[0 : 2 len(a)] to a * a, as wordsMultiply(r, a, a)
// gives it: the products of two different words once, doubled, then the squares of the
// words.
func wordsSquare(r, a []uint64) {
	n := len(a)
	r = r[:2*n]
	clear(r)
	for i := 0; i < n; i++ {
		var c uint64
		for j := i + 1; j < n; j++ {
			c, r[i+j] = multiplyAddAdd(a[i], a[j], r[i+j], c)
		}
		r[i+n] = c
	}
	var top, c uint64
	for i := range r {
		w := r[i]
		r[i] = (w << 1) | top
		top = w >> 63
	}
	for i := 0; i < n; i++ {
		hi, lo := bits.Mul64(a[i], a[i])
		r[2*i], c = bits.Add64(r[2*i], lo, c)
		r[2*i+1], c = bits.Add64(r[2*i+1], hi, c)
	}
}

// wordsShiftRight (C's words_shr) sets r to a >> s, s >= 0.
func wordsShiftRight(r, a []uint64, s int) {
	ws, bs := s>>6, uint(s&63)
	na := len(a)
	for i := range r {
		var lo, hi uint64
		if i+ws < na {
			lo = a[i+ws]
		}
		if i+ws+1 < na {
			hi = a[i+ws+1]
		}
		if bs == 0 {
			r[i] = lo
		} else {
			r[i] = lo>>bs | hi<<(64-bs)
		}
	}
}

// wordsNegate (C's words_negate) sets a to -a, modulo 2^(64 len(a)).
func wordsNegate(a []uint64) {
	var b uint64
	for i := range a {
		a[i], b = bits.Sub64(0, a[i], b)
	}
}

// wordsDecimal (C's words_decimal) sets p to c * 10^q, for c < 10^34 and -80 <= q < 0,
// as p / 2^(the return value).
func wordsDecimal(p *[7]uint64, c unsignedInt128, q int) int {
	j := (15 - q) >> 4
	m := p10lo(16*j + q)
	var cw [3]uint64
	var t uint64
	t, cw[0] = bits.Mul64(c.lo, m)
	cw[2], cw[1] = multiplyAddAdd(c.hi, m, t, 0)
	wordsMultiply(p[:], cw[:], const_FIXED_P10[j][:])
	return int(const_FIXED_P10_SHIFT[j])
}

// expCore (C's expCore) returns e^x for |x| = o, at most 14200, as y 10^k: y has 188
// fraction bits, its error is below 6 of the last, and it is 1 or a last bit less, to
// 10. ok is false, never in practice, when r is not below ln 10 as computed. o's
// fraction words are overwritten.
func expCore(o *[5]uint64, neg bool) (y fixedPoint192, kOut int, ok bool) {
	f := o[:4]
	whole := int64(o[4])
	if neg { // x, rounded down
		whole = -whole
		if f[0]|f[1]|f[2]|f[3] != 0 {
			whole--
		}
		wordsNegate(f)
	}
	// k, then r in [0, ln 10). The estimate of k is off by at most 1.
	t := (float64(whole) + float64(f[3])*0x1p-64) * 0.43429448190325182765
	k := int64(t)
	if float64(k) > t {
		k--
	}
	ak := uint64(k)
	if k < 0 {
		ak = -ak
	}
	var kl [5]uint64
	var r [4]uint64
	var b uint64
	akWords := [1]uint64{ak}
	wordsMultiply(kl[:], akWords[:], const_FIXED_LN10[:])
	ki := int64(2*ak + kl[4])
	if k >= 0 {
		for i := 0; i < 4; i++ {
			r[i], b = bits.Sub64(f[i], kl[i], b)
		}
		whole -= ki + int64(b)
	} else {
		for i := 0; i < 4; i++ {
			r[i], b = bits.Add64(f[i], kl[i], b)
		}
		whole += ki + int64(b)
	}
	if whole < 0 {
		k--
		b = 0
		for i := 0; i < 4; i++ {
			r[i], b = bits.Add64(r[i], const_FIXED_LN10[i], b)
		}
		whole += 2 + int64(b)
	} else if whole > 2 || (whole == 2 && r[3] > const_FIXED_LN10[3]) {
		k++
		b = 0
		for i := 0; i < 4; i++ {
			r[i], b = bits.Sub64(r[i], const_FIXED_LN10[i], b)
		}
		whole -= 2 + int64(b)
	}
	// r = i1/4 + i2/32 + i3/256 + s, the s < 2^-8 being low by at most 1.1 last bits
	i1 := uint32(whole)<<2 | uint32(r[3]>>62)
	i2, i3 := uint32(r[3]>>59)&7, uint32(r[3]>>56)&7
	if i1 > 9 {
		return y, 0, false
	}
	s := fixedPoint192{r[1], r[2], r[3] & (1<<56 - 1)}
	// e = e^s - 1 = s + s^2 (1/2! + s/3! + ... + s^18/20!). The high terms need 128 bits.
	s2, h := unsignedInt128{lo: s[1], hi: s[2]}, fixedTop(&const_FIXED_FACT[20])
	for n := 19; n >= 9; n-- {
		h = add128Wrapping(fixedTop(&const_FIXED_FACT[n]), multiplyHigh128(h, s2))
	}
	p := fixedOf(h)
	for n := 8; n >= 2; n-- {
		ps := fixedMultiply(&p, &s)
		p, _ = fixedAdd(&const_FIXED_FACT[n], &ps)
	}
	ss := fixedSquare(&s)
	ssp := fixedMultiply(&ss, &p)
	e, _ := fixedAdd(&s, &ssp)
	// Last bits of error, all told: e below 2.7, m below 4.5 (2^-192); a below 1.9, and y
	// below 6 (2^-188). Times 10^33, that is below 2^-75 of a unit in the last place.
	m := const_EXP_T3[i3]
	me := fixedMultiply(&m, &e)
	m, _ = fixedAdd(&m, &e)
	m, _ = fixedAdd(&m, &me)
	a := const_EXP_T1[i1]
	at := fixedMultiply(&a, &const_EXP_T2[i2])
	a, _ = fixedAdd(&a, &at)
	am := fixedMultiply(&a, &m)
	y, _ = fixedAdd(&a, &am)
	return y, int(k), true
}

// toFixed (C's toFixed) sets o to c * 10^q with 256 fraction bits and an integer word,
// for c * 10^q below 2^64 and q at least -80: exact for q >= 0, else low by less than a
// last bit.
func toFixed(o *[5]uint64, c unsignedInt128, q int) {
	if q >= 0 {
		o[0], o[1], o[2], o[3] = 0, 0, 0, 0
		o[4] = c.lo * p10lo(q)
		return
	}
	var p [7]uint64
	sh := wordsDecimal(&p, c, q)
	wordsShiftRight(o[:], p[:], sh-256)
}

// fixedUnitOverTen (C's fixed_unitOverTen) returns floor((2^128 - 1) / 10^m), m from 1
// to 38: 10^-m in 128 fraction bits, low by less than a bit.
func fixedUnitOverTen(m int) unsignedInt128 {
	a := unsignedInt128{lo: ^uint64(0), hi: ^uint64(0)}
	if m > 19 {
		a, _ = divideUnsigned128ByPowerOfTenWord(a, 19)
		m -= 19
	}
	a, _ = divideUnsigned128ByPowerOfTenWord(a, m)
	return a
}

// expFixed (C's expFixed) returns the same times 10^n or, when less1, minus 1, as its 34
// digits z * 10^e10 and whether the fraction after z is above a half; the error is below
// 2^-window of a unit. With less1 the result must be at least 10^33 (x at least 77). ok
// is false when that does not decide the rounding, or near the ends of the range.
func expFixed(o *[5]uint64, neg bool, n int, less1 bool, window int) (z unsignedInt128, aboveHalf bool, e10 int, ok bool) {
	y, k, ok := expCore(o, neg)
	if !ok {
		return z, false, 0, false
	}
	ten := [2]uint64{p10lo(33), p10hi(33)}
	var w [5]uint64
	wordsMultiply(w[:], y[:], ten[:])
	z = unsignedInt128{lo: (w[2] >> 60) | (w[3] << 4), hi: (w[3] >> 60) | (w[4] << 4)}
	fr := unsignedInt128{lo: (w[1] << 4) | (w[0] >> 60), hi: (w[2] << 4) | (w[1] >> 60)}
	if less1 {
		if k < 33 {
			return z, false, 0, false
		}
		// 1 is 10^(33 - k) of a unit: the whole unit at k = 33, a fraction of 128 bits
		// up to k = 71, and beyond that below the error.
		var one unsignedInt128
		if k == 33 {
			z = subtractUnsigned128(z, unsignedInt128{lo: 1})
		} else if k-33 <= 38 {
			one = fixedUnitOverTen(k - 33)
		}
		if isBelow128(fr, one) {
			z = subtractUnsigned128(z, unsignedInt128{lo: 1})
		}
		fr = subtractUnsigned128(fr, one)
	}
	gap, half := powerOfTwo128(128-window), powerOfTwo128(127)
	twoGap := add128Wrapping(gap, gap)
	if isBelow128(add128Wrapping(fr, gap), twoGap) ||
		isBelow128(add128Wrapping(subtractUnsigned128(fr, half), gap), twoGap) {
		return z, false, 0, false
	}
	// The last exponent in range is left out, for rounding up to the next.
	e10 = k + n - 33
	if isBelow128(z, powerOfTen128(33)) || !isBelow128(z, powerOfTen128(34)) || e10 < -6176 || e10 > 6110 {
		return z, false, 0, false
	}
	return z, !isBelow128(fr, half), e10, true
}

// addFraction (C's addFraction) sets s += f.
func addFraction(s *[4]uint64, f *fixedPoint192) {
	var b uint64
	for i := 0; i < 3; i++ {
		s[i], b = bits.Add64(s[i], f[i], b)
	}
	s[3] += b
}

// addMultiple (C's addMultiple) sets s += k (whole + f / 2^256), to within a last bit.
func addMultiple(s *[4]uint64, f *[4]uint64, whole uint64, k int) {
	a := uint64(k)
	if k < 0 {
		a = -a
	}
	var p [5]uint64
	aWords := [1]uint64{a}
	wordsMultiply(p[:], aWords[:], f[:])
	p[4] += whole * a
	var b uint64
	if k >= 0 {
		for i := 0; i < 4; i++ {
			s[i], b = bits.Add64(s[i], p[i+1], b)
		}
	} else {
		for i := 0; i < 4; i++ {
			s[i], b = bits.Sub64(s[i], p[i+1], b)
		}
	}
}

// shrink (C's shrink) sets v = (1 + v) a / 2^bits - 1, exactly, with a / 2^bits just
// above 1 / (1 + v).
func shrink(v *fixedPoint192, a uint64, shift uint) {
	var w [4]uint64
	aWords := [1]uint64{a}
	wordsMultiply(w[:], aWords[:], v[:])
	w[3] += a
	for i := 0; i < 3; i++ {
		v[i] = w[i]>>shift | w[i+1]<<(64-shift)
	}
}

// lnCore (C's lnCore) sets s += ln(1 + v), to within 3 last bits. It overwrites v.
func lnCore(v *fixedPoint192, s *[4]uint64) {
	i := v[2] >> 61
	addFraction(s, &const_LOG_T1[i])
	shrink(v, uint64(const_LOG_A1[i]), 6)
	i = v[2] >> 58
	addFraction(s, &const_LOG_T2[i])
	shrink(v, uint64(const_LOG_A2[i]), 9)
	i = v[2] >> 55
	addFraction(s, &const_LOG_T3[i])
	shrink(v, uint64(const_LOG_A3[i]), 12)
	// ln(1 + z) = z - z^2 (1/2 - z/3 + ... - z^23/25). The high terms need 128 bits.
	z := *v
	z2, h := unsignedInt128{lo: z[1], hi: z[2]}, fixedTop(&const_FIXED_INV[25])
	for n := 24; n >= 9; n-- {
		h = subtractUnsigned128(fixedTop(&const_FIXED_INV[n]), multiplyHigh128(h, z2))
	}
	p := fixedOf(h)
	for n := 8; n >= 2; n-- {
		pz := fixedMultiply(&p, &z)
		p = fixedSubtract(&const_FIXED_INV[n], &pz)
	}
	zz := fixedSquare(&z)
	zzp := fixedMultiply(&zz, &p)
	l := fixedSubtract(&z, &zzp)
	addFraction(s, &l)
}

// lnNear1 (C's lnNear1) sets m to |ln(1 + d * 10^q)| or, when neg, |ln(1 - d * 10^q)|,
// as m / 2^(the return value), for d * 10^q below 2^-16. The error is below 2^-187 of
// it.
func lnNear1(d unsignedInt128, q int, neg bool, m *[4]uint64) int {
	var p [7]uint64
	sh, top := wordsDecimal(&p, d, q), 6
	for p[top] == 0 {
		top--
	}
	cut := 64*top + bits.Len64(p[top]) - 192
	var z, f fixedPoint192 // |x - 1| = z / 2^(192 + g), and the same as a fraction
	wordsShiftRight(z[:], p[:], cut)
	g := sh - cut - 192
	wordsShiftRight(f[:], z[:], g)
	h := const_FIXED_INV[13]
	var carry uint64
	for n := 12; n >= 2; n-- {
		t := fixedMultiply(&h, &f)
		if neg {
			h, carry = fixedAdd(&const_FIXED_INV[n], &t)
		} else {
			h = fixedSubtract(&const_FIXED_INV[n], &t)
		}
	}
	fh := fixedMultiply(&f, &h)
	t := fixedMultiply(&z, &fh)
	carry = 0
	var y fixedPoint192
	if neg {
		y, carry = fixedAdd(&z, &t)
	} else {
		y = fixedSubtract(&z, &t)
	}
	m[0], m[1], m[2], m[3] = y[0], y[1], y[2], carry
	return 192 + g
}
