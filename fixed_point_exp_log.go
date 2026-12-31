// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// Fixed-point exp and ln, for pow (d128_pow_fixed_point.go) and the elementary
// functions (fixed_point_elementary.go). Words are least significant first. Products
// keep the high words and drop the rest, so each is low by less than one last bit.
// Ported from decimal128-c (core/include/FixedPointExpLog.h), which copied it from
// decimal128-c-libbid 7180e91 (src/bid_fixed.h and src/bid_explog.h); only expFixed
// differs: it returns the digits, the exponent and whether the fraction is above a half,
// which the caller rounds, instead of a BID value. ofDecimal_fixed64_256, unitOverTen_fixed128
// and divPow10_q128r64_128 are decimal128-c's.
//
// In Go: C's unsigned __int128 values are unsignedInt128 (two words), and its
// wraparound arithmetic on them is spelled out with math/bits; a fixed192 (C's Fixed192)
// is an array of three words.

package decimal128

import "math/bits"

// A 128-bit fraction: the value is n / 2^128. The same type as unsignedInt128, which stays
// the name for whole numbers (coefficients, powers of ten).
type fixed128 = unsignedInt128

// A fixed192 (C's Fixed192) has 192 fraction bits unless said otherwise.
type fixed192 = [3]uint64

// mulAdd_128_64x64 returns a * b + x + y, which always fits in 128 bits, as (hi, lo).
func mulAdd_128_64x64(a, b, x, y uint64) (hi, lo uint64) {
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

// top128_fixed192 (C's top128_fixed192) returns the top two words of p.
func top128_fixed192(p *fixed192) fixed128 { return unsignedInt128{lo: p[1], hi: p[2]} }

// of128_fixed192 (C's of128_fixed192) returns a in the top two words.
func of128_fixed192(a unsignedInt128) fixed192 { return fixed192{0, a.lo, a.hi} }

// add_fixed192 (C's add_fixed192) returns a + b and the carry out.
func add_fixed192(a, b *fixed192) (fixed192, uint64) {
	var r fixed192
	var c uint64
	r[0], c = bits.Add64(a[0], b[0], 0)
	r[1], c = bits.Add64(a[1], b[1], c)
	r[2], c = bits.Add64(a[2], b[2], c)
	return r, c
}

// sub_fixed192 (C's sub_fixed192) returns a - b, modulo 2^192.
func sub_fixed192(a, b *fixed192) fixed192 {
	var r fixed192
	var c uint64
	r[0], c = bits.Sub64(a[0], b[0], 0)
	r[1], c = bits.Sub64(a[1], b[1], c)
	r[2], _ = bits.Sub64(a[2], b[2], c)
	return r
}

// mul_fixed192 (C's mul_fixed192) returns the high 192 bits of a * b.
func mul_fixed192(a, b *fixed192) fixed192 {
	t, _ := bits.Mul64(a[0], b[0])
	c, r1 := mulAdd_128_64x64(a[0], b[1], t, 0)
	r3, r2 := mulAdd_128_64x64(a[0], b[2], c, 0)
	c, _ = mulAdd_128_64x64(a[1], b[0], r1, 0)
	c, r2 = mulAdd_128_64x64(a[1], b[1], r2, c)
	r4, r3 := mulAdd_128_64x64(a[1], b[2], r3, c)
	c, _ = mulAdd_128_64x64(a[2], b[0], r2, 0)
	c, r3 = mulAdd_128_64x64(a[2], b[1], r3, c)
	hi, lo := mulAdd_128_64x64(a[2], b[2], r4, c)
	return fixed192{r3, lo, hi}
}

// sqr_fixed192 (C's sqr_fixed192) returns the high 192 bits of a * a: the products of two
// different words, doubled, and the squares of the words.
func sqr_fixed192(a *fixed192) fixed192 {
	h, c1 := bits.Mul64(a[0], a[1])
	h, c2 := mulAdd_128_64x64(a[0], a[2], h, 0)
	c4, c3 := mulAdd_128_64x64(a[1], a[2], h, 0)
	s0h, _ := bits.Mul64(a[0], a[0])
	s1h, s1l := bits.Mul64(a[1], a[1])
	s2h, s2l := bits.Mul64(a[2], a[2])
	var r fixed192
	_, c := bits.Add64(c1<<1, s0h, 0)
	_, c = bits.Add64((c2<<1)|(c1>>63), s1l, c)
	r[0], c = bits.Add64((c3<<1)|(c2>>63), s1h, c)
	r[1], c = bits.Add64((c4<<1)|(c3>>63), s2l, c)
	r[2] = s2h + (c4 >> 63) + c
	return r
}

// mul_fixed128 (C's mul_fixed128) returns the high 128 bits of a * b.
func mul_fixed128(a, b fixed128) fixed128 {
	xh, xl := bits.Mul64(a.lo, b.hi)
	yh, yl := bits.Mul64(a.hi, b.lo)
	ph, _ := bits.Mul64(a.lo, b.lo)
	// m = ph + xl + yl, below 3 * 2^64
	m0, c0 := bits.Add64(ph, xl, 0)
	_, c1 := bits.Add64(m0, yl, 0)
	mHi := c0 + c1
	hi, lo := bits.Mul64(a.hi, b.hi)
	r := unsignedInt128{lo, hi}
	r = add128Wrapping(r, unsignedInt128{lo: xh})
	r = add128Wrapping(r, unsignedInt128{lo: yh})
	return add128Wrapping(r, unsignedInt128{lo: mHi})
}

// mul_u64Array (C's mul_u64Array) sets r[0 : len(a)+len(b)] to a * b.
func mul_u64Array(r, a, b []uint64) {
	r = r[:len(a)+len(b)]
	clear(r)
	for i, ai := range a {
		var c uint64
		for j, bj := range b {
			c, r[i+j] = mulAdd_128_64x64(ai, bj, r[i+j], c)
		}
		r[i+len(b)] = c
	}
}

// sqr_u64Array (C's sqr_u64Array) sets r[0 : 2 len(a)] to a * a, as mul_u64Array(r, a, a)
// gives it: the products of two different words once, doubled, then the squares of the
// words.
func sqr_u64Array(r, a []uint64) {
	n := len(a)
	r = r[:2*n]
	clear(r)
	for i := 0; i < n; i++ {
		var c uint64
		for j := i + 1; j < n; j++ {
			c, r[i+j] = mulAdd_128_64x64(a[i], a[j], r[i+j], c)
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

// shr_u64Array (C's shr_u64Array) sets r to a >> s, s >= 0.
func shr_u64Array(r, a []uint64, s int) {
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

// neg_u64Array (C's neg_u64Array) sets a to -a, modulo 2^(64 len(a)).
func neg_u64Array(a []uint64) {
	var b uint64
	for i := range a {
		a[i], b = bits.Sub64(0, a[i], b)
	}
}

// ofDecimal_u64Array (C's ofDecimal_u64Array) sets p to c * 10^q, for c < 10^34 and -80 <= q < 0,
// as p / 2^(the return value).
func ofDecimal_u64Array(p *[7]uint64, c unsignedInt128, q int) int {
	j := (15 - q) >> 4
	m := p10lo(16*j + q)
	var cw [3]uint64
	var t uint64
	t, cw[0] = bits.Mul64(c.lo, m)
	cw[2], cw[1] = mulAdd_128_64x64(c.hi, m, t, 0)
	mul_u64Array(p[:], cw[:], const_FIXED_P10[j][:])
	return int(const_FIXED_P10_SHIFT[j])
}

// ofDecimal_fixed64_256 (C's ofDecimal_fixed64_256) sets o to c * 10^q with 256 fraction bits and an integer word,
// for c * 10^q below 2^64 and q at least -80: exact for q >= 0, else low by less than a
// last bit.
func ofDecimal_fixed64_256(o *[5]uint64, c unsignedInt128, q int) {
	if q >= 0 {
		o[0], o[1], o[2], o[3] = 0, 0, 0, 0
		o[4] = c.lo * p10lo(q)
		return
	}
	var p [7]uint64
	sh := ofDecimal_u64Array(&p, c, q)
	shr_u64Array(o[:], p[:], sh-256)
}

// divPow10_q128r64_128 (C's divPow10_q128r64_128) returns the quotient and
// remainder of a by 10^k, k from 0 to 19: reciprocal multiplies, no divide.
func divPow10_q128r64_128(a unsignedInt128, k int) (unsignedInt128, uint64) {
	hi, r := udiv128Pow10(0, a.hi, k)
	lo, r := udiv128Pow10(r, a.lo, k)
	return unsignedInt128{lo, hi}, r
}

// unitOverTen_fixed128 (C's unitOverTen_fixed128) returns floor((2^128 - 1) / 10^m), m from 1
// to 38: 10^-m in 128 fraction bits, low by less than a bit.
func unitOverTen_fixed128(m int) fixed128 {
	a := unsignedInt128{lo: ^uint64(0), hi: ^uint64(0)}
	if m > 19 {
		a, _ = divPow10_q128r64_128(a, 19)
		m -= 19
	}
	a, _ = divPow10_q128r64_128(a, m)
	return a
}

// expCore (C's expCore) returns e^x for |x| = o, at most 14200, as y 10^k: y has 188
// fraction bits, its error is below 6 of the last, and it is 1 or a last bit less, to
// 10. ok is false, never in practice, when r is not below ln 10 as computed. o's
// fraction words are overwritten.
func expCore(o *[5]uint64, neg bool) (y fixed192, kOut int, ok bool) {
	f := o[:4]
	whole := int64(o[4])
	if neg { // x, rounded down
		whole = -whole
		if f[0]|f[1]|f[2]|f[3] != 0 {
			whole--
		}
		neg_u64Array(f)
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
	mul_u64Array(kl[:], akWords[:], const_FIXED_LN10[:])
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
	s := fixed192{r[1], r[2], r[3] & (1<<56 - 1)}
	// e = e^s - 1 = s + s^2 (1/2! + s/3! + ... + s^18/20!). The high terms need 128 bits.
	s2, h := unsignedInt128{lo: s[1], hi: s[2]}, top128_fixed192(&const_FIXED_FACT[20])
	for n := 19; n >= 9; n-- {
		h = add128Wrapping(top128_fixed192(&const_FIXED_FACT[n]), mul_fixed128(h, s2))
	}
	p := of128_fixed192(h)
	for n := 8; n >= 2; n-- {
		ps := mul_fixed192(&p, &s)
		p, _ = add_fixed192(&const_FIXED_FACT[n], &ps)
	}
	ss := sqr_fixed192(&s)
	ssp := mul_fixed192(&ss, &p)
	e, _ := add_fixed192(&s, &ssp)
	// Last bits of error, all told: e below 2.7, m below 4.5 (2^-192); a below 1.9, and y
	// below 6 (2^-188). Times 10^33, that is below 2^-75 of a unit in the last place.
	m := const_EXP_T3[i3]
	me := mul_fixed192(&m, &e)
	m, _ = add_fixed192(&m, &e)
	m, _ = add_fixed192(&m, &me)
	a := const_EXP_T1[i1]
	at := mul_fixed192(&a, &const_EXP_T2[i2])
	a, _ = add_fixed192(&a, &at)
	am := mul_fixed192(&a, &m)
	y, _ = add_fixed192(&a, &am)
	return y, int(k), true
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
	mul_u64Array(w[:], y[:], ten[:])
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
			one = unitOverTen_fixed128(k - 33)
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
func addFraction(s *[4]uint64, f *fixed192) {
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
	mul_u64Array(p[:], aWords[:], f[:])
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
func shrink(v *fixed192, a uint64, bits uint) {
	var w [4]uint64
	aWords := [1]uint64{a}
	mul_u64Array(w[:], aWords[:], v[:])
	w[3] += a
	for i := 0; i < 3; i++ {
		v[i] = w[i]>>bits | w[i+1]<<(64-bits)
	}
}

// lnCore (C's lnCore) sets s += ln(1 + v), to within 3 last bits. It overwrites v.
func lnCore(v *fixed192, s *[4]uint64) {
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
	z2, h := unsignedInt128{lo: z[1], hi: z[2]}, top128_fixed192(&const_FIXED_INV[25])
	for n := 24; n >= 9; n-- {
		h = subtractUnsigned128(top128_fixed192(&const_FIXED_INV[n]), mul_fixed128(h, z2))
	}
	p := of128_fixed192(h)
	for n := 8; n >= 2; n-- {
		pz := mul_fixed192(&p, &z)
		p = sub_fixed192(&const_FIXED_INV[n], &pz)
	}
	zz := sqr_fixed192(&z)
	zzp := mul_fixed192(&zz, &p)
	l := sub_fixed192(&z, &zzp)
	addFraction(s, &l)
}

// lnNear1 (C's lnNear1) sets m to |ln(1 + d * 10^q)| or, when neg, |ln(1 - d * 10^q)|,
// as m / 2^(the return value), for d * 10^q below 2^-16. The error is below 2^-187 of
// it.
func lnNear1(m *[4]uint64, d unsignedInt128, q int, neg bool) int {
	var p [7]uint64
	sh, top := ofDecimal_u64Array(&p, d, q), 6
	for p[top] == 0 {
		top--
	}
	cut := 64*top + bits.Len64(p[top]) - 192
	var z, f fixed192 // |x - 1| = z / 2^(192 + g), and the same as a fraction
	shr_u64Array(z[:], p[:], cut)
	g := sh - cut - 192
	shr_u64Array(f[:], z[:], g)
	h := const_FIXED_INV[13]
	var carry uint64
	for n := 12; n >= 2; n-- {
		t := mul_fixed192(&h, &f)
		if neg {
			h, carry = add_fixed192(&const_FIXED_INV[n], &t)
		} else {
			h = sub_fixed192(&const_FIXED_INV[n], &t)
		}
	}
	fh := mul_fixed192(&f, &h)
	t := mul_fixed192(&z, &fh)
	carry = 0
	var y fixed192
	if neg {
		y, carry = add_fixed192(&z, &t)
	} else {
		y = sub_fixed192(&z, &t)
	}
	m[0], m[1], m[2], m[3] = y[0], y[1], y[2], carry
	return 192 + g
}
