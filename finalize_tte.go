// The reciprocals of 10^j, j in [1, 76] (recip10_128_m / recip10_128_s, in
// PrimitiveTables), for the ties-to-even roundings that divide a wide value by a power of
// ten in one multiply (d128_multiply_tte, d128_add_tte, d128_fma_tte;
// GoUbdKernelGapWorkOrder.md L1, L5, FMA).
//
// The division by d = 10^j (1 <= j <= 76) is by a reciprocal. With l = bitLen(d) - 1,
// s = max(l - 6, 0) and m = floor(2^(128+s) / d), for a dividend p < d * 2^120 and
// a = floor(p / 2^s), the estimate qe = floor(a * m / 2^128) is q = floor(p / d) or
// q - 1:
//   - a < 2^127: for s = l - 6, a < d * 2^(120-s) < 2^(l+1+120-l+6); for s = 0,
//     d <= 100 < 2^7 and a = p < 2^127.
//   - m < 2^125, since m <= 2^(128+s) / 2^l.
//   - qe <= p / d, since a <= p / 2^s and m <= 2^(128+s) / d.
//   - p / d - a * m / 2^128 < (a + m + 1) / 2^128 < 1, so q < qe + 2.
// For j <= 34 the remainder p - qe * d is in [0, 2d), below 2^128 (2 * 10^34 < 2^115),
// so it is exact from the low 128 bits alone, and one comparison with d corrects qe.
// Past j = 34 (divRemPow10_256) the divisor and the remainder take four words; the
// bound on m and the proof are unchanged. The quotients here are below
// 10^34 + 1 < 2^120, inside the bound.
//
// mul64/add64/sub64 are Go's bits.Mul64/Add64/Sub64, so the ties-to-even kernels read
// as the Go reference does.
//
// In Go: the helpers are plain functions. The inliner (budget 80) inlines the word
// helpers, which are bits' intrinsics, and leaves pow10_4, the digit lengths and the
// two divisions as calls.

package decimal128

import "math/bits"

// a * b as (hi, lo): Go's bits.Mul64.
func mul64(a, b uint64) (hi, lo uint64) {
	return bits.Mul64(a, b)
}

// a + b + c and its carry: Go's bits.Add64, c in {0, 1}.
func add64(a, b, c uint64) (v, carry uint64) {
	return bits.Add64(a, b, c)
}

// a - b - c and its borrow: Go's bits.Sub64, c in {0, 1}.
func sub64(a, b, c uint64) (v, borrow uint64) {
	return bits.Sub64(a, b, c)
}

// The number of significant bits of w (0 for 0): Go's bits.Len64.
func bitLen_u64(w uint64) int {
	return bits.Len64(w)
}

func p10lo(p int) uint64 { return uint64(pow10_128_dw0(p)) }
func p10hi(p int) uint64 { return uint64(pow10_128_dw1(p)) }

// pow10_4 returns 10^t, t in [0, 77], as four words.
func pow10_4(t int) (w0, w1, w2, w3 uint64) {
	if t <= 38 {
		return p10lo(t), p10hi(t), 0, 0
	}
	return uint64(pow10_256_dw0(t - 39)), uint64(pow10_256_dw1(t - 39)), uint64(pow10_256_dw2(t - 39)), uint64(pow10_256_dw3(t - 39))
}

// digitLen_u128 is the number of decimal digits of (hi:lo) (0 for 0): the
// estimate from the bit length is the count or one short, and it is short exactly
// when the value less 10^t does not borrow. No data-dependent branch.
func digitLen_u128(lo, hi uint64) int {
	var n int
	if hi != 0 {
		n = 64 + bitLen_u64(hi)
	} else {
		n = bitLen_u64(lo)
	}
	t := (n * 1233) >> 12
	_, b0 := sub64(lo, p10lo(t), 0)
	_, b1 := sub64(hi, p10hi(t), b0)
	return t + 1 - int(b1)
}

// digitLen_u256 is the number of decimal digits of (p3:p2:p1:p0), at most 77 (0 for
// 0): the estimate from the bit length is the count or one short, and it is short
// exactly when the value less 10^t does not borrow. The bit length is taken by
// selects: the values of one band vary in which word is the top one.
func digitLen_u256(p0, p1, p2, p3 uint64) int {
	n := bitLen_u64(p0)
	if p1 != 0 {
		n = 64 + bitLen_u64(p1)
	}
	if p2 != 0 {
		n = 128 + bitLen_u64(p2)
	}
	if p3 != 0 {
		n = 192 + bitLen_u64(p3)
	}
	t := (n * 1233) >> 12
	w0, w1, w2, w3 := pow10_4(t)
	_, b := sub64(p0, w0, 0)
	_, b = sub64(p1, w1, b)
	_, b = sub64(p2, w2, b)
	_, b = sub64(p3, w3, b)
	return t + 1 - int(b)
}

// divRemPow10_recip128 returns (hi:lo) / 10^j and its remainder, for j in [1, 34]
// and a quotient below 2^120, by the reciprocal above and one correction.
func divRemPow10_recip128(lo, hi uint64, j int) (q0, q1, r0, r1 uint64) {
	d0, d1 := p10lo(j), p10hi(j)
	s := uint(recip10_128_s(j & 63))
	sh := s & 63
	a0, a1 := lo>>sh|hi<<(64-sh), hi>>sh
	if s >= 64 {
		a0, a1 = hi>>sh, 0
	}
	m0 := recip10_128_m((j << 1) & 127)
	m1 := recip10_128_m(((j << 1) | 1) & 127)
	h00, _ := mul64(a0, m0)
	h01, l01 := mul64(a0, m1)
	h10, l10 := mul64(a1, m0)
	h11, l11 := mul64(a1, m1)
	mid, c1 := add64(h00, l01, 0)
	_, c2 := add64(mid, l10, 0)
	q0, c1 = add64(h01, h10, c1)
	q0, c2 = add64(q0, l11, c2)
	q1 = h11 + c1 + c2
	rh, rl := mul64(q0, d0)
	rh += q0*d1 + q1*d0
	var c uint64
	r0, c = sub64(lo, rl, 0)
	r1, _ = sub64(hi, rh, c)
	_, lt := sub64(r0, d0, 0)
	_, lt = sub64(r1, d1, lt)
	ge := lt ^ 1 // 1 when the remainder reaches d
	q0, c = add64(q0, ge, 0)
	q1 += c
	r0, c = sub64(r0, d0&-ge, 0)
	r1, _ = sub64(r1, d1&-ge, c)
	return
}

// divRemPow10_256 returns (p3:p2:p1:p0) / 10^j and the remainder, for j in [1, 76]
// and a quotient below 2^120: the reciprocal above, with the divisor and the
// remainder in four words, and one correction.
func divRemPow10_256(p0, p1, p2, p3 uint64, j int) (q0, q1, r0, r1, r2, r3 uint64) {
	d0, d1, d2, d3 := pow10_4(j)
	// a = p >> s, below 2^127: words w and w + 1 of p shifted by sh (s < 248,
	// so w <= 3; the words past p3 are zero).
	s := uint(recip10_128_s(j & 127))
	w, sh := s>>6, s&63
	var uw0, uw1, uw2 uint64
	if w == 0 {
		uw0, uw1, uw2 = p0, p1, p2
	} else if w == 1 {
		uw0, uw1, uw2 = p1, p2, p3
	} else if w == 2 {
		uw0, uw1 = p2, p3
	} else {
		uw0 = p3
	}
	a0 := uw0>>sh | uw1<<(64-sh)
	a1 := uw1>>sh | uw2<<(64-sh)
	m0 := recip10_128_m((j << 1) & 255)
	m1 := recip10_128_m(((j << 1) | 1) & 255)
	h00, _ := mul64(a0, m0)
	h01, l01 := mul64(a0, m1)
	h10, l10 := mul64(a1, m0)
	h11, l11 := mul64(a1, m1)
	mid, c1 := add64(h00, l01, 0)
	_, c2 := add64(mid, l10, 0)
	q0, c1 = add64(h01, h10, c1)
	q0, c2 = add64(q0, l11, c2)
	q1 = h11 + c1 + c2
	// r = p - q * d, modulo 2^256.
	t1, t0 := mul64(q0, d0)
	g1, f1 := mul64(q0, d1)
	g2, f2 := mul64(q0, d2)
	e1, k1 := mul64(q1, d0)
	e2, k2 := mul64(q1, d1)
	var c uint64
	x1, c := add64(t1, f1, 0)
	x2, c3 := add64(g1, f2, c)
	x3 := g2 + q0*d3 + c3
	x1, c = add64(x1, k1, 0)
	x2, c3 = add64(x2, e1, c)
	x3 += c3
	x2, c = add64(x2, k2, 0)
	x3 += e2 + q1*d2 + c
	r0, c = sub64(p0, t0, 0)
	r1, c = sub64(p1, x1, c)
	r2, c = sub64(p2, x2, c)
	r3, _ = sub64(p3, x3, c)
	_, lt := sub64(r0, d0, 0)
	_, lt = sub64(r1, d1, lt)
	_, lt = sub64(r2, d2, lt)
	_, lt = sub64(r3, d3, lt)
	ge := lt ^ 1 // 1 when the remainder reaches d
	q0, c = add64(q0, ge, 0)
	q1 += c
	r0, c = sub64(r0, d0&-ge, 0)
	r1, c = sub64(r1, d1&-ge, c)
	r2, c = sub64(r2, d2&-ge, c)
	r3, _ = sub64(r3, d3&-ge, c)
	return
}
