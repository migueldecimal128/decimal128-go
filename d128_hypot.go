// IEEE 754-2019 Section 9.2 hypot(x, y) = sqrt(x^2 + y^2), correctly rounded in every
// rounding direction (decimal128-c-libbid's method: the exact whole-number root of the
// exact sum of squares). An exact result takes the preferred exponent min(Q(x), Q(y)).
//
// Ported from decimal128-c (core/src/D128Hypot.c), which ported it from
// decimal128-c-libbid 7180e91 (src/bid128_hypot.c, d128bid_hypot): both operands as
// whole numbers of a common power of ten, below 10^54, their squares summed exactly,
// and the whole-number square root of the sum with whether it is exact. That decides
// every result, rounded once: correctly rounded in every rounding direction. An exact
// result takes the preferred exponent min(Q(x), Q(y)) (IEEE 754-2019 9.2.2), or as near
// to it as 34 digits allow.

package decimal128

import (
	"math"
	"math/bits"
)

func d128_hypot_tte(x, y d128) d128 {
	return d128_hypot_rnd_ctxnull(x, y, const_ROUND_TIES_TO_EVEN, nil)
}
func d128_hypot_rnd(x, y d128, rnd round) d128 { return d128_hypot_rnd_ctxnull(x, y, rnd, nil) }
func d128_hypot_ctx(x, y d128, ctx *context) d128 {
	return d128_hypot_rnd_ctxnull(x, y, ctx.round, ctx)
}

func d128_hypot_rnd_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_hypot_rnd_ctxnull(x, y, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isFNZ(x) && d128_isFNZ(y) {
		return hypotFnzFnz(x, y, rounding, ctxnull)
	}
	return hypotSpecial(x, y, ctxnull)
}

// hypotSpecial (C's hypotSpecial): NaNs, infinities and zeros (IEEE 754-2019 9.2.1):
// hypot(±inf, qNaN) and hypot(qNaN, ±inf) are +inf; a signaling NaN signals invalid;
// hypot(±0, ±0) is +0. A zero gives the other operand's magnitude, exactly.
func hypotSpecial(x, y d128, ctxnull *context) d128 {
	if d128_isNAN(x) || d128_isNAN(y) {
		if (d128_isINF(x) && d128_isQNAN(y)) || (d128_isQNAN(x) && d128_isINF(y)) {
			return const_D128_POS_INFINITY
		}
		return ctxNanOperand2_ctxnull(ctxnull, x, y)
	}
	if d128_isINF(x) || d128_isINF(y) {
		return const_D128_POS_INFINITY
	}
	// A zero: the other operand's magnitude, with the smaller of the two exponents, or as
	// near to it as 34 digits allow.
	qx, qy := d128_qExp(x), d128_qExp(y)
	low := min(qx, qy)
	if d128_isZER(x) && d128_isZER(y) {
		return d128_zero(false, low)
	}
	other := x
	if d128_isZER(x) {
		other = y
	}
	c := d128_u128(other)
	q := d128_qExp(other)
	pad := min(q-low, 34-digitLen_u128(uint64(c.dw0), uint64(c.dw1)))
	padded := unsignedInt128{lo: uint64(c.dw0), hi: uint64(c.dw1)}
	if pad > 0 {
		t := hypotTimesPow10(padded, pad)
		padded = unsignedInt128{lo: t[0], hi: t[1]}
	}
	return decimalFNZ_64x64(false, q-pad, int64(padded.lo), int64(padded.hi))
}

// hypotTimesPow10 (C's timesPow10) returns c * 10^k, below 2^256.
func hypotTimesPow10(c unsignedInt128, k int) [4]uint64 {
	var t [4]uint64
	var p [6]uint64
	t[0], t[1], t[2], t[3] = pow10_4(k)
	cw := [2]uint64{c.lo, c.hi}
	wordsMultiply(p[:], t[:], cw[:])
	return [4]uint64{p[0], p[1], p[2], p[3]}
}

// hypotRootExact (C's rootExact) sets r = floor(sqrt(n)), of at most 188 bits, and
// reports whether it is exact.
func hypotRootExact(r *[3]uint64, n *[6]uint64) bool {
	top := 5
	for n[top] == 0 {
		top--
	}
	sh := (384 - 64*top - bitLen_u64(n[top])) &^ 1 // n 2^sh / 2^384 is in [1/4, 1)
	var m [6]uint64
	ws, bs := sh>>6, uint(sh&63)
	for i := 5; i >= 0; i-- {
		var hi, lo uint64
		if i >= ws {
			hi = n[i-ws]
		}
		if i-1 >= ws {
			lo = n[i-ws-1]
		}
		if bs == 0 {
			m[i] = hi
		} else {
			m[i] = (hi << bs) | (lo >> (64 - bs))
		}
	}
	a := fixedPoint192{m[3], m[4], m[5]}
	// q = 1 / (2 sqrt a), in (1/2, 1]: from 50 bits by two Newton steps
	d := 0.5 / math.Sqrt(float64(a[2])*0x1p-64)
	q := fixedPoint192{0, 0, ^uint64(0)}
	if !(d >= 0.99999999999999) {
		q[2] = uint64(d * 0x1p64)
	}
	quarter := fixedPoint192{0, 0, uint64(1) << 62}
	for i := 0; i < 2; i++ {
		qq := fixedMultiply(&q, &q)
		u := fixedMultiply(&qq, &a) // near 1/4
		low := u[2] < quarter[2]
		var t fixedPoint192
		if low {
			t = fixedSubtract(&quarter, &u)
		} else {
			t = fixedSubtract(&u, &quarter)
		}
		t = fixedMultiply(&t, &q)
		t, _ = fixedAdd(&t, &t)
		if low {
			q, _ = fixedAdd(&q, &t)
		} else {
			q = fixedSubtract(&q, &t)
		}
	}
	s := fixedMultiply(&a, &q) // sqrt(a) / 2, low by a few last bits
	wordsShiftRight(r[:], s[:], sh/2-1)
	var p [6]uint64
	for { // r is right, or off by one
		wordsMultiply(p[:], r[:], r[:])
		var b, any uint64
		var e [6]uint64
		for i := 0; i < 6; i++ {
			e[i], b = bits.Sub64(n[i], p[i], b)
			any |= e[i]
		}
		if b != 0 {
			r[0], b = bits.Sub64(r[0], 1, 0)
			r[1], b = bits.Sub64(r[1], 0, b)
			r[2] -= b
			continue
		}
		if any == 0 {
			return true
		}
		two := [3]uint64{r[0] << 1, (r[1] << 1) | (r[0] >> 63), (r[2] << 1) | (r[1] >> 63)}
		if (e[5] | e[4] | e[3]) == 0 {
			var more bool
			switch {
			case e[2] != two[2]:
				more = e[2] > two[2]
			case e[1] != two[1]:
				more = e[1] > two[1]
			default:
				more = e[0] > two[0]
			}
			if !more {
				return false
			}
		}
		r[0], b = bits.Add64(r[0], 1, 0)
		r[1], b = bits.Add64(r[1], 0, b)
		r[2] += b
	}
}

// hypotResult (C's hypotResult) returns z * 10^e, and residue for what follows it,
// rounded.
func hypotResult(z unsignedInt128, e int, res residue, rounding round, ctxnull *context) d128 {
	return finalize_128_ctxnull(false, e, u128{int64(z.lo), int64(z.hi)}, res, rounding, ctxnull)
}

func hypotFnzFnz(x, y d128, rounding round, ctxnull *context) d128 {
	cx, cy := d128_u128(x), d128_u128(y)
	a := unsignedInt128{lo: uint64(cx.dw0), hi: uint64(cx.dw1)}
	b := unsignedInt128{lo: uint64(cy.dw0), hi: uint64(cy.dw1)}
	qa, qb := d128_qExp(x), d128_qExp(y)
	// The power of ten just above each operand's first digit.
	sa := qa + digitLen_u128(a.lo, a.hi)
	sb := qb + digitLen_u128(b.lo, b.hi)
	if sa < sb {
		a, b = b, a
		qa, qb = qb, qa
		sa, sb = sb, sa
	}
	if sa-sb >= 20 { // a, and a relative 10^-38 at most
		k := 34 - (sa - qa)
		t := hypotTimesPow10(a, k)
		return hypotResult(unsignedInt128{lo: t[0], hi: t[1]}, qa-k, const_RESIDUE_LT_HALF, rounding, ctxnull)
	}
	// Both as whole numbers of 10^e, below 10^54, with at least 36 digits in the larger.
	low := min(qa, qb)
	e := low
	if sa-e < 36 {
		e = sa - 36
	}
	u := hypotTimesPow10(a, qa-e)
	v := hypotTimesPow10(b, qb-e)
	var p, s [6]uint64
	var r [3]uint64
	wordsMultiply(p[:], u[:3], u[:3])
	wordsMultiply(s[:], v[:3], v[:3])
	var c uint64
	for i := 0; i < 6; i++ {
		s[i], c = bits.Add64(p[i], s[i], c)
	}
	exact := hypotRootExact(&r, &s)
	drop := sa - e - 36 // the root has sa - e or sa - e + 1 digits; keep 36 or 37
	if exact && drop == 0 {
		// Back to the exponent 10^low, or as near as 34 digits allow
		z := unsignedInt128{lo: r[0], hi: r[1]}
		for e < low {
			q10, rem := divideUnsigned128ByWord(z, 10)
			if rem != 0 {
				break
			}
			z = q10
			e++
		}
		return hypotResult(z, e, const_RESIDUE_EXACT, rounding, ctxnull)
	}
	var sticky uint64
	if !exact {
		sticky = 1
	}
	for ; drop > 0; drop -= 18 {
		step := min(drop, 18)
		t := p10lo(step)
		var rem uint64
		for i := 2; i >= 0; i-- {
			r[i], rem = bits.Div64(rem, r[i], t)
		}
		sticky |= rem
		e += step
	}
	res := const_RESIDUE_EXACT
	if sticky != 0 {
		res = const_RESIDUE_LT_HALF
	}
	return hypotResult(unsignedInt128{lo: r[0], hi: r[1]}, e, res, rounding, ctxnull)
}
