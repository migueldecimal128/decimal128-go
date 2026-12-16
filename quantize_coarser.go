// Quantize to a coarser quantum, from an exact division by a power of ten.

package decimal128

import "math/bits"

// quantizeCoarser_ctxnull returns quantize(x, y) for a finite x and a finite y
// whose exponent qTarget is d places above x's, 1 <= d <= 34: the coefficient
// loses its d lowest digits and is rounded in the direction (any but
// ROUND_05_UP), and the result takes y's exponent and x's sign.
//
// A one-word coefficient with d <= 19 is divided as the one-word entry divides
// it, every other by the exact 128-bit reciprocal division.
//
// Nothing else can happen. The quotient is below 10^(34-d) <= 10^33, so the
// rounded coefficient is below 10^34 and needs no trimming, and qTarget is the
// exponent of a valid operand, so the result cannot overflow or underflow:
// no digit count, no residue merge and no finalize. A zero x gives the zero
// of x's sign at qTarget, as the general body does. Inexact is signaled on
// ctxnull when the discarded digits are not zero.
//
// The remainder is exact, so the residue is decided by one comparison with
// half of 10^d (10^d is even), and the direction by the same ulpBias table as
// every other rounding.
func quantizeCoarser_ctxnull(x d128, qTarget, d int, rounding round, ctxnull *context) d128 {
	sign := d128_signFlag(x)
	c0, c1 := uint64(x.ubdLo64), uint64(d128_hi49(x))
	var q0, q1, r0, r1, h0, h1 uint64
	if c1 == 0 && d <= 19 {
		// One word: the one-word entry's reciprocal multiply.
		p := uint64(pow10_128_dw0(d))
		hi, _ := bits.Mul64(c0>>uint(d), recip5_64_m(d))
		q0 = hi >> recip5_64_s(d)
		r0 = c0 - q0*p
		h0 = p >> 1
	} else {
		q0, q1, r0, r1 = divPow10Recip_128(c0, c1, d)
		p0, p1 := uint64(pow10_128_dw0(d)), uint64(pow10_128_dw1(d))
		h0, h1 = p0>>1|p1<<63, p1>>1
	}
	// res = (round << 1) | sticky: round is r >= half; sticky is whether
	// r - half (when round) or r (otherwise) is nonzero.
	s0, b := bits.Sub64(r0, h0, 0)
	s1, b := bits.Sub64(r1, h1, b)
	res := const_RESIDUE_EXACT
	if b == 0 {
		res = const_RESIDUE_HALF
		r0, r1 = s0, s1
	}
	if r0|r1 != 0 {
		res |= const_RESIDUE_LT_HALF
	}
	up := uint64(ulpBias(forMagnitude(rounding, sign), q0&1 != 0, res))
	var carry uint64
	q0, carry = bits.Add64(q0, up, 0)
	q1 += carry
	z := d128Pack(sign, qTarget, int64(q0), int64(q1))
	if res != const_RESIDUE_EXACT && ctxnull != nil {
		return ctxSignalInexact_ctxnull(ctxnull, z)
	}
	return z
}

// divPow10Recip_128 returns q = floor(c / 10^k) and r = c mod 10^k, exactly,
// for a 128-bit c (words c0 low, c1 high) and 0 <= k <= 38.
//
// With the reciprocal m_k = floor((2^128 - 1) / 10^k) (const_RECIP10_128), the
// estimate floor(c * m_k / 2^128) is q or q - 1, so one comparison of the
// candidate remainder with 10^k corrects it. For k >= 20, m_k fits one word and
// the quotient does too (below 2^128/10^20 < 2^62); for k <= 19, 10^k fits one
// word and so does the remainder.
func divPow10Recip_128(c0, c1 uint64, k int) (q0, q1, r0, r1 uint64) {
	m0, m1 := const_RECIP10_128[2*k], const_RECIP10_128[2*k+1]
	d0, d1 := uint64(pow10_128_dw0(k)), uint64(pow10_128_dw1(k))
	if m1 == 0 {
		h0, _ := bits.Mul64(c0, m0)
		h1, l1 := bits.Mul64(c1, m0)
		_, carry := bits.Add64(l1, h0, 0)
		q0 = h1 + carry
		ph, pl := bits.Mul64(q0, d0)
		ph += q0 * d1
		var b uint64
		r0, b = bits.Sub64(c0, pl, 0)
		r1, _ = bits.Sub64(c1, ph, b)
		if r1 > d1 || r1 == d1 && r0 >= d0 {
			q0++
			r0, b = bits.Sub64(r0, d0, 0)
			r1, _ = bits.Sub64(r1, d1, b)
		}
		return q0, 0, r0, r1
	}
	h00, _ := bits.Mul64(c0, m0)
	h01, l01 := bits.Mul64(c0, m1)
	h10, l10 := bits.Mul64(c1, m0)
	h11, l11 := bits.Mul64(c1, m1)
	t, k1 := bits.Add64(h00, l01, 0)
	_, k2 := bits.Add64(t, l10, 0)
	q0, k1 = bits.Add64(l11, h01, k1)
	q1 = h11 + k1
	q0, k2 = bits.Add64(q0, h10, k2)
	q1 += k2
	ph, pl := bits.Mul64(q0, d0)
	ph += q1 * d0
	var b uint64
	r0, b = bits.Sub64(c0, pl, 0)
	rh, _ := bits.Sub64(c1, ph, b)
	if rh != 0 || r0 >= d0 {
		var carry uint64
		q0, carry = bits.Add64(q0, 1, 0)
		q1 += carry
		r0 -= d0
	}
	return q0, q1, r0, 0
}

// const_RECIP10_128[2k], [2k+1]: the low and high words of
// floor((2^128 - 1) / 10^k), 0 <= k <= 38. TestRecip10Table recomputes them.
var const_RECIP10_128 = [78]uint64{
	0xffffffffffffffff, 0xffffffffffffffff, // k = 0
	0x9999999999999999, 0x1999999999999999, // k = 1
	0x28f5c28f5c28f5c2, 0x28f5c28f5c28f5c, // k = 2
	0x9db22d0e56041893, 0x4189374bc6a7ef, // k = 3
	0x295e9e1b089a0275, 0x68db8bac710cb, // k = 4
	0x84230fcf80dc3372, 0xa7c5ac471b47, // k = 5
	0x8d36b4c7f3493858, 0x10c6f7a0b5ed, // k = 6
	0xf485787a6520ec08, 0x1ad7f29abca, // k = 7
	0x1873bf3f70834acd, 0x2af31dc461, // k = 8
	0xb5a52cb98b405447, 0x44b82fa09, // k = 9
	0x5ef6eadf5ab9a207, 0x6df37f67, // k = 10
	0xbcb24aafef78f69a, 0xafebff0, // k = 11
	0x12dea11197f27f0f, 0x1197998, // k = 12
	0x68497681c2650cb4, 0x1c25c2, // k = 13
	0x70d42573603d4e12, 0x2d093, // k = 14
	0xbe7b9d58566c87ce, 0x480e, // k = 15
	0xaca5f6226f0ada61, 0x734, // k = 16
	0x77aa3236a4b44909, 0xb8, // k = 17
	0x725dd1d243aba0e7, 0x12, // k = 18
	0xd83c94fb6d2ac34a, 0x1, // k = 19
	0x2f394219248446ba, 0x0, // k = 20
	0x4b8ed0283a6d3df, 0x0, // k = 21
	0x78e480405d7b96, 0x0, // k = 22
	0xc16d9a0095928, 0x0, // k = 23
	0x1357c299a88ea, 0x0, // k = 24
	0x1ef2d0f5da7d, 0x0, // k = 25
	0x318481895d9, 0x0, // k = 26
	0x4f3a68dbc8, 0x0, // k = 27
	0x7ec3daf94, 0x0, // k = 28
	0xcad2f7f5, 0x0, // k = 29
	0x14484bfe, 0x0, // k = 30
	0x2073acc, 0x0, // k = 31
	0x33ec47, 0x0, // k = 32
	0x5313a, 0x0, // k = 33
	0x84ec, 0x0, // k = 34
	0xd4a, 0x0, // k = 35
	0x154, 0x0, // k = 36
	0x22, 0x0, // k = 37
	0x3, 0x0, // k = 38
}
