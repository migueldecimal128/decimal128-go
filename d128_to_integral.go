// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// IEEE 754-2019 Section 5.3.1 roundToIntegral{*} and Section 5.4.1 convertToInteger{*}
// for int64 and uint64, plus the range predicates fitsInt64 / fitsUInt64.
// roundToIntegral comes in all five directions, each as a quiet form (no flags), a
// _ctx form, and a SignalInexact form that raises inexact when the result differs from
// the operand; in the shared body, suppressInexact tells them apart. The int64
// out-of-range / non-finite sentinel is math.MinInt64 (the Intel bid128_to_int64_*
// convention).

package decimal128

import (
	"math"
	"math/bits"
)

const minInt64 int64 = -1 << 63

// --- roundToIntegral{Rule} (value form; no inexact signal) ---

// Returns the integral value with the same sign as `x`, rounded
// using `tiesToEven`. Equivalent to `roundToIntegral_rnd(.ROUND_TIES_TO_EVEN)`.
//
// IEEE 754-2019 Section 5.3.1 `roundToIntegralTiesToEven`.
func d128_roundToIntegral(x d128) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TIES_TO_EVEN, nil, true)
}

// d128_roundToIntegral_rnd returns the integral value with the same sign as `x`, rounded
// in the given direction. No exception flags are raised.
//
// This is the "value" form of IEEE 754-2019 Section 5.3.1
// `roundToIntegralTiesToEven` etc.; the "exact" form (which signals
// `inexact`) is available on `Context`.
func d128_roundToIntegral_rnd(x d128, rounding round) d128 {
	return roundToIntegral128_ctxnull(x, rounding, nil, true)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralTiesToEven`.
func d128_roundToIntegralTiesToEven(x d128) d128 {
	return d128_roundToIntegral_rnd(x, const_ROUND_TIES_TO_EVEN)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralTiesToAway`.
func d128_roundToIntegralTiesToAway(x d128) d128 {
	return d128_roundToIntegral_rnd(x, const_ROUND_TIES_TO_AWAY)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralTowardZero`.
func d128_roundToIntegralTowardZero(x d128) d128 {
	return d128_roundToIntegral_rnd(x, const_ROUND_TOWARD_ZERO)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralTowardPositive`.
func d128_roundToIntegralTowardPositive(x d128) d128 {
	return d128_roundToIntegral_rnd(x, const_ROUND_TOWARD_POSITIVE)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralTowardNegative`.
func d128_roundToIntegralTowardNegative(x d128) d128 {
	return d128_roundToIntegral_rnd(x, const_ROUND_TOWARD_NEGATIVE)
}

func d128_roundToIntegralTiesToEven_ctx(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TIES_TO_EVEN, ctx, true)
}
func d128_roundToIntegralTiesToAway_ctx(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TIES_TO_AWAY, ctx, true)
}
func d128_roundToIntegralTowardZero_ctx(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_ZERO, ctx, true)
}
func d128_roundToIntegralTowardPositive_ctx(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_POSITIVE, ctx, true)
}
func d128_roundToIntegralTowardNegative_ctx(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, ctx, true)
}

// --- roundToIntegralExact (SignalInexact form) ---

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact` under `tiesToEven`,
// exposed here as `roundToIntegralTiesToEvenSignalInexact`.
func d128_roundToIntegralTiesToEvenSignalInexact_ctxnull(x d128, ctxnull *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TIES_TO_EVEN, ctxnull, false)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact` under `tiesToAway`,
// exposed here as `roundToIntegralTiesToAwaySignalInexact`.
func d128_roundToIntegralTiesToAwaySignalInexact_ctxnull(x d128, ctxnull *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TIES_TO_AWAY, ctxnull, false)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact` under `towardZero`,
// exposed here as `roundToIntegralTowardZeroSignalInexact`.
func d128_roundToIntegralTowardZeroSignalInexact_ctxnull(x d128, ctxnull *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_ZERO, ctxnull, false)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact` under `towardPositive`,
// exposed here as `roundToIntegralTowardPositiveSignalInexact`.
func d128_roundToIntegralTowardPositiveSignalInexact_ctxnull(x d128, ctxnull *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_POSITIVE, ctxnull, false)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact` under `towardNegative`,
// exposed here as `roundToIntegralTowardNegativeSignalInexact`.
func d128_roundToIntegralTowardNegativeSignalInexact_ctxnull(x d128, ctxnull *context) d128 {
	return roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, ctxnull, false)
}

// IEEE 754-2019 Section 5.3.1 `roundToIntegralExact`, exposed here as
// `roundToIntegralSignalInexact`. Rounds to integral using the
// supplied context's ambient rounding direction and signals
// `inexact` when the result differs from `x`.
func d128_roundToIntegralSignalInexact(x d128, ctx *context) d128 {
	return roundToIntegral128_ctxnull(x, ctx.round, ctx, false)
}

// Round `x` to an integral value in the given direction.
//
// - Parameters:
//   - x: The operand. May be any `D128` (finite, zero, infinity, NaN).
//   - rounding: The rounding direction to apply.
//   - ctx: If non-nil, flags are signaled into `ctx.flags`.
//     If nil, no flags are signaled (Quiet).
//   - suppressInexact: If `true`, the `inexact` flag is not raised even
//     when rounding discards non-zero fractional digits. Matches the
//     IEEE 754-2019 Section 5.3.1 distinction between `roundToIntegral{Rule}`
//     (no inexact signal) and the `Exact` variants (signals inexact).
//
// - Returns: The rounded integral value, preserving the sign of `x`.
//
// NaN propagation honors signaling NaNs: when `ctx` is provided, an sNaN
// operand raises `invalidOperation` and the quieted NaN is returned;
// under Quiet, the same quieting happens but no flag is set.
//
// Non-finite inputs and inputs that are already integral (`qExp >= 0`)
// are returned unchanged.
func roundToIntegral128_ctxnull(x d128, rounding round, ctxnull *context, suppressInexact bool) d128 {
	if z, ok := roundToIntegralDirect(x, rounding, ctxnull, suppressInexact); ok {
		return z
	}
	return roundToIntegralGeneral(x, rounding, ctxnull, suppressInexact)
}

// floor(2^128 / 10^k) for k in [20, 34]: one word.
var const_RTI_RECIP10_WIDE = [16]uint64{
	0x2f394219248446ba,
	0x04b8ed0283a6d3df,
	0x0078e480405d7b96,
	0x000c16d9a0095928,
	0x0001357c299a88ea,
	0x00001ef2d0f5da7d,
	0x00000318481895d9,
	0x0000004f3a68dbc8,
	0x00000007ec3daf94,
	0x00000000cad2f7f5,
	0x0000000014484bfe,
	0x0000000002073acc,
	0x000000000033ec47,
	0x000000000005313a,
	0x00000000000084ec,
}

// The direct path: a finite x with k = -qExp fraction digits is divided by 10^k once,
// and the quotient rounded by comparing the remainder with half of 10^k. No digit
// count and no general finalize: the result is at exponent 0 and below 10^33 + 1, so
// it never overflows or needs a second rounding. A one-word coefficient with k <= 19
// divides by the reciprocal multiply of the inline quantize (recip5_64); a two-word
// one with k <= 34 by one word of floor(2^128 / 10^k) (k >= 20) or by
// divRemPow10_recip128. Past those, the coefficient (below 2^64 or 10^34) is under
// half of 10^k, so the quotient is 0 and only the directed roundings can make it 1.
// An integral finite x is returned unchanged. Round05Up and the specials are not
// taken here: roundToIntegralGeneral takes them.
func roundToIntegralDirect(x d128, rounding round, ctxnull *context, suppressInexact bool) (d128, bool) {
	if !d128_isFinite(x) {
		return x, false
	}
	qExp := d128_qExp(x)
	if qExp >= 0 {
		return x, true
	}
	k := -qExp
	sign := d128_signFlag(x)
	c0, c1 := uint64(x.ubdLo64), uint64(d128_hi49(x))
	var q0, q1 uint64
	above, half := false, false // the remainder against half of 10^k
	nz := (c0 | c1) != 0        // the remainder is nonzero
	if c1 == 0 && k <= 19 {
		d := p10lo(k)
		hi, _ := bits.Mul64(c0>>(uint(k)&63), recip5_64_m(k))
		q0 = hi >> recip5_64_s(k)
		r := c0 - q0*d
		above = r > d>>1
		half = r == d>>1
		nz = r != 0
	} else if c1 != 0 && k <= 34 {
		var r0, r1 uint64
		d0, d1 := p10lo(k), p10hi(k)
		if k >= 20 {
			// m = floor(2^128 / 10^k) is one word, the quotient below 2^128 / 10^20
			// < 2^62, and the estimate floor(c * m / 2^128) is the quotient or one
			// less (c < 2^113, so c * (2^128 / 10^k - m) < 2^128): one correction.
			m := const_RTI_RECIP10_WIDE[(k-20)&15]
			h00, _ := mul64(c0, m)
			h10, l10 := mul64(c1, m)
			_, carry := add64(l10, h00, 0)
			q0 = h10 + carry
			ph, pl := mul64(q0, d0)
			ph += q0 * d1
			var b uint64
			r0, b = sub64(c0, pl, 0)
			r1, _ = sub64(c1, ph, b)
			_, lt := sub64(r0, d0, 0)
			_, lt = sub64(r1, d1, lt)
			ge := lt ^ 1 // 1 when the remainder reaches 10^k
			q0 += ge
			r0, b = sub64(r0, d0&-ge, 0)
			r1, _ = sub64(r1, d1&-ge, b)
		} else {
			q0, q1, r0, r1 = divRemPow10_recip128(c0, c1, k)
		}
		h0, h1 := d0>>1|d1<<63, d1>>1
		above = r1 > h1 || (r1 == h1 && r0 > h0)
		half = r1 == h1 && r0 == h0
		nz = (r0 | r1) != 0
	}
	var up bool
	switch rounding {
	case const_ROUND_TIES_TO_EVEN:
		up = above || (half && q0&1 != 0)
	case const_ROUND_TIES_TO_AWAY:
		up = above || half
	case const_ROUND_TOWARD_ZERO:
		up = false
	case const_ROUND_TOWARD_POSITIVE:
		up = nz && !sign
	case const_ROUND_TOWARD_NEGATIVE:
		up = nz && sign
	case const_ROUND_AWAY_FROM_ZERO:
		up = nz
	default:
		return x, false
	}
	var c uint64
	q0, c = add64(q0, b2u(up), 0)
	q1 += c
	if nz && !suppressInexact && ctxnull != nil {
		ctxnull.flags.set(const_INEXACT)
	}
	return d128Pack(sign, 0, int64(q0), int64(q1)), true
}

// The rest: Round05Up and the specials (the direct path takes every finite x in the
// other directions).
func roundToIntegralGeneral(x d128, rounding round, ctxnull *context, suppressInexact bool) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go). The
		// fix needs the inexact flag even when the caller suppresses it.
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := roundToIntegral128_ctxnull(x, const_ROUND_TOWARD_ZERO, tz, false)
		r := round05Up_fromTowardZero(t, tz.flags.isSet(const_INEXACT))
		if suppressInexact {
			tz.flags.clear(const_INEXACT)
		}
		round05Up_mergeFlags_ctxnull(tz.flags, ctxnull)
		return r
	}
	if d128_isNaN(x) {
		return ctxNanOperand1_ctxnull(ctxnull, x)
	}
	if !d128_isFinite(x) || d128_qExp(x) >= 0 {
		return x
	}
	xSign := d128_signFlag(x)
	if d128_isZero(x) {
		return d128_zero(xSign, 0)
	}
	xDigitLen := d128_digitLen(x)
	fracDigitLen := -d128_qExp(x)

	// Case A: all digits fractional (|x| < 1) → 0 or ±1.
	if fracDigitLen >= xDigitLen {
		var res residue
		if fracDigitLen > xDigitLen {
			res = const_RESIDUE_LT_HALF
		} else {
			xU128 := d128_u128(x)
			res = residueFromDecadeWithDigitLen_128(xU128.dw0, xU128.dw1, xDigitLen)
			verify("", func() bool { return res != const_RESIDUE_EXACT })
		}
		var z d128
		if needsRoundUp(rounding, xSign, false, res) {
			z = decimalFNZ_64x64(xSign, 0, 1, 0)
		} else {
			z = d128_zero(xSign, 0)
		}
		if !suppressInexact && ctxnull != nil {
			return ctxSignalInexact_ctxnull(ctxnull, z)
		}
		return z
	}

	// Case B: mixed integral/fractional — scale to qExp 0, finalize rounds.
	qr := div_128_pow10_q128res(d128_u128(x), fracDigitLen)
	coeff := fromLoHi_128_64x64(qr.quotDw0, qr.quotDw1)
	ctxForFinalize := ctxnull
	if suppressInexact {
		ctxForFinalize = nil
	}
	return finalize_128_ctxnull(xSign, 0, coeff, qr.residue, rounding, ctxForFinalize)
}

// --- convertToInteger64 ---

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTiesToEven`.
func d128_toInt64TiesToEven_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TIES_TO_EVEN, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTiesToAway`.
func d128_toInt64TiesToAway_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TIES_TO_AWAY, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardZero`.
func d128_toInt64TowardZero_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_ZERO, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardPositive`.
func d128_toInt64TowardPositive_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_POSITIVE, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardNegative`.
func d128_toInt64TowardNegative_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTiesToEven`.
func d128_toInt64TiesToEvenSignalInexact_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TIES_TO_EVEN, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTiesToAway`.
func d128_toInt64TiesToAwaySignalInexact_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TIES_TO_AWAY, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardZero`.
func d128_toInt64TowardZeroSignalInexact_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_ZERO, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardPositive`.
func d128_toInt64TowardPositiveSignalInexact_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_POSITIVE, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardNegative`.
func d128_toInt64TowardNegativeSignalInexact_ctxnull(x d128, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, false, ctxnull)
}

// d128_toInt64_rnd_ctxnull is `convertToInteger` (signed) in any rounding direction,
// including the GDAS extensions that have no IEEE 754 named operation (round-up,
// round-05up).
func d128_toInt64_rnd_ctxnull(x d128, rounding round, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, rounding, true, ctxnull)
}

// d128_toInt64SignalInexact_rnd_ctxnull is `convertToIntegerExact` (signed) in any
// rounding direction.
func d128_toInt64SignalInexact_rnd_ctxnull(x d128, rounding round, ctxnull *context) int64 {
	return d128ConvertToInt64_ctxnull(x, rounding, false, ctxnull)
}

// Core implementation for all decimal-to-Int64 conversions.
//
// Implements the IEEE 754-2019 `convertToInteger` family for signed
// 64-bit integers. The invalid sentinel `Int64.min` matches Intel's
// `bid128_to_int64_*` convention.
//
// - Parameters:
//   - x: The operand.
//   - rounding: Round mode applied when `x` has a fractional part.
//   - suppressInexact: If `true`, the `inexact` flag is not raised even
//     when rounding discards non-zero fractional digits (used by the
//     non-`Exact` IEEE 754 variants). `invalidOperation` is always
//     raised regardless of this flag.
//   - ctx: If non-nil, flags are accumulated into `ctx.flags`. If nil,
//     no flags are signaled (Quiet).
//   - Returns: The converted `Int64`, or `Int64.min` if `x` is NaN,
//     infinite, or out of range.
func d128ConvertToInt64_ctxnull(x d128, rounding round, suppressInexact bool, ctxnull *context) int64 {
	if rounding == const_ROUND_05_UP {
		// Cold route: round to an integral value in round-05up, then convert
		// that value, which is exact. A value that rounds out of range is
		// invalid only, so the rounding step's inexact is dropped then.
		c05 := newContextRound(const_ROUND_05_UP)
		t := roundToIntegral128_ctxnull(x, const_ROUND_05_UP, c05, false)
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		r := d128ConvertToInt64_ctxnull(t, const_ROUND_TOWARD_ZERO, true, tz)
		if tz.flags.isSet(const_INVALID_OPERATION) {
			round05Up_mergeFlags_ctxnull(tz.flags, ctxnull)
			return r
		}
		if suppressInexact {
			c05.flags.clear(const_INEXACT)
		}
		round05Up_mergeFlags_ctxnull(c05.flags, ctxnull)
		return r
	}
	if d128_isFinite(x) {
		signMask := int64(d128_signMask(x))
		sign := d128_signFlag(x)
		qExp := d128_qExp(x)
		dw0 := x.ubdLo64

		if d128_isZero(x) {
			return 0
		}

		if qExp == 0 {
			coeff := d128_u128(x)
			if cmp_int_128x128(coeff.dw0, coeff.dw1, 0, 1) < 0 { // < 2^64
				w0 := coeff.dw0
				if w0 >= 0 {
					return (w0 ^ signMask) - signMask
				}
				if w0 == minInt64 && sign {
					return minInt64
				}
			}
		} else if qExp > 0 {
			digitLen := d128_digitLen(x)
			if digitLen+qExp <= 19 {
				scaled := dw0 * pow10_128_dw0(qExp)
				if scaled >= 0 {
					return (scaled ^ signMask) - signMask
				}
			}
		} else {
			xDigitLen := d128_digitLen(x)
			fracDigitLen := -qExp
			if fracDigitLen >= xDigitLen {
				var res residue
				if fracDigitLen > xDigitLen {
					res = const_RESIDUE_LT_HALF
				} else {
					xU128 := d128_u128(x)
					res = residueFromDecadeWithDigitLen_128(xU128.dw0, xU128.dw1, xDigitLen)
					verify("", func() bool { return res != const_RESIDUE_EXACT })
				}
				roundUp := needsRoundUp(rounding, sign, false, res)
				var ret int64
				if !roundUp {
					ret = 0
				} else {
					ret = (signMask << 1) | 1 // +1 or -1
				}
				if !suppressInexact && ctxnull != nil {
					ctxSignalInexact_ctxnull(ctxnull, x)
				}
				return ret
			}
			intDigitLen := xDigitLen - fracDigitLen
			if intDigitLen <= 19 {
				qr := div_128_pow10_q128res(d128_u128(x), fracDigitLen)
				res := qr.residue
				verify("", func() bool { return qr.quotDw1 == 0 })
				r0Initial := qr.quotDw0
				isOdd := (r0Initial & 1) != 0
				r0 := r0Initial
				if needsRoundUp(rounding, sign, isOdd, res) {
					r0 = r0Initial + 1
				}
				if r0 >= 0 || (r0 == minInt64 && sign) {
					ret := (r0 ^ signMask) - signMask
					if !suppressInexact && res != const_RESIDUE_EXACT && ctxnull != nil {
						ctxSignalInexact_ctxnull(ctxnull, x)
					}
					return ret
				}
			}
		}
	}
	ctxSignalInvalidOperation_ctxnull(ctxnull, causeConvertNonFiniteToInteger, const_D128_QNAN0)
	return minInt64
}

// --- range predicates ---

// `true` iff `x` is finite and `math.MinInt64 <= x <= math.MaxInt64`.
func d128_fitsInt64(x d128) bool {
	if !d128_isFinite(x) {
		return false
	}
	lo := d128_fromInt64(math.MinInt64)
	hi := d128_fromInt64(math.MaxInt64)
	return d128_isLessEqual(lo, x) && d128_isLessEqual(x, hi)
}

// `true` iff `x` is finite, non-negative in value, and `x <= math.MaxUint64`.
// Non-negativity is `isZero || !isNegative` (cheap bit tests -- no compare
// against a constructed zero), so negative zero (`-0`) fits (it converts to
// `0`); only a negative *nonzero* value is rejected.
func d128_fitsUInt64(x d128) bool {
	if !d128_isFinite(x) {
		return false
	}
	nonNegative := d128_isZero(x) || !d128_isSignMinus(x)
	hi := d128_fromUInt64(math.MaxUint64)
	return nonNegative && d128_isLessEqual(x, hi)
}

// --- convertToUnsignedInteger64 ---
//
// The unsigned family does NOT reimplement the signed kernel's inline range
// logic. It rounds QUIETLY in the requested direction, then range-checks the
// rounded result with fitsUInt64 — a single branch that covers NaN, infinity, a
// negative-nonzero rounded value, and magnitude >= 2^64. Rounding first makes the
// range test both exact and direction-dependent (e.g. -0.3 -> 0 is valid toward
// zero but -0.7 toward negative -> -1 is not; 2^64-0.5 fits toward zero but
// overflows toward positive). Mirrors Swift d128ConvertToUInt64_ctxnull and the
// signed d128ConvertToInt64_ctxnull entry-point set one-to-one.

// IEEE 754-2019 Section 5.4.1 `convertToInteger` for unsigned 64-bit integers.
//
// Rounds `x` to an integral value in `rounding`'s direction, then requires the
// result to lie in `[0, UInt64.max]`. Rounding first makes the range test
// exact and *direction-dependent*: e.g. a value in `(-1, 0]` rounds to `0`
// (valid) while `-0.7` toward-negative rounds to `-1` (invalid), and
// `2^64 - 0.5` fits toward-zero but overflows toward-positive.
//
// - Parameters:
//   - x: The operand.
//   - rounding: Round mode applied when `x` has a fractional part.
//   - suppressInexact: If `true`, `inexact` is not raised even when rounding
//     discards a non-zero fraction (the non-`Exact` IEEE 754 variants).
//     `invalidOperation` is always raised on the out-of-range/non-finite path,
//     and -- matching IEEE's mutual exclusion -- `inexact` is never raised there.
//   - ctxnull: If non-nil, flags accumulate into `ctxnull.flags`; if nil, no
//     flags are signaled (Quiet).
//   - Returns: The converted `UInt64`, or `0` if `x` is NaN, infinite, or out of
//     range.
func d128ConvertToUInt64_ctxnull(x d128, rounding round, suppressInexact bool, ctxnull *context) uint64 {
	// Round to integral QUIETLY in the requested direction (no flags yet), then
	// range-check the rounded result. NaN/infinity survive rounding as non-finite
	// and are rejected by fitsUInt64, so the out-of-range branch is the single
	// INVALID signal (an sNaN is quieted here without a separate signal — the
	// invalid it deserves is raised below). This is the ONLY place invalid is
	// raised, and inexact is NEVER raised on this path (IEEE mutual exclusion).
	// Round-05up needs no route of its own here: d128_roundToIntegral_rnd routes
	// it, and every later step is exact.
	t := d128_roundToIntegral_rnd(x, rounding)
	if !d128_fitsUInt64(t) {
		ctxSignalInvalidOperation_ctxnull(ctxnull, causeConvertNonFiniteToInteger, const_D128_QNAN0)
		return 0
	}
	// In range. For the Exact variants, signal inexact iff a fraction was
	// discarded — i.e. the integral result differs in VALUE from the operand.
	// isEqual compares values (not cohorts), so 5.00 -> 5 is exact.
	if !suppressInexact && ctxnull != nil && !d128_isEqual(t, x) {
		ctxSignalInexact_ctxnull(ctxnull, x)
	}
	// t is an integral value in [0, MaxUint64]; magnitude coeff*10^qExp with
	// qExp >= 0 and < 2^64, so the product stays in the low dword.
	cu := d128_u128(t)
	qExp := d128_qExp(t)
	// A zero coefficient is zero at any exponent, and a zero can carry a large
	// qExp (e.g. 0E+100) that fitsUInt64 still accepts -> short-circuit before
	// scaling, since pow10_128_dw0 is only defined over the coefficient's digit
	// range. A NONZERO value that fitsUInt64 has qExp <= 19, always in range.
	if cu.dw0 == 0 && cu.dw1 == 0 {
		return 0
	}
	var mag uint64
	if qExp == 0 {
		mag = uint64(cu.dw0)
	} else {
		mag = uint64(cu.dw0) * uint64(pow10_128_dw0(qExp)) // wrapping; exact < 2^64
	}
	return mag
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTiesToEven` (unsigned).
func d128_toUInt64TiesToEven_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TIES_TO_EVEN, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTiesToAway` (unsigned).
func d128_toUInt64TiesToAway_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TIES_TO_AWAY, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardZero` (unsigned).
//
// Truncate `x` toward zero to a `uint64`; `0` + `invalidOperation` when NaN,
// infinite, negative (magnitude >= 1), or `>= 2^64`.
func d128_toUInt64TowardZero_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_ZERO, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardPositive` (unsigned).
func d128_toUInt64TowardPositive_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_POSITIVE, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerTowardNegative` (unsigned).
func d128_toUInt64TowardNegative_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, true, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTiesToEven` (unsigned).
func d128_toUInt64TiesToEvenSignalInexact_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TIES_TO_EVEN, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTiesToAway` (unsigned).
func d128_toUInt64TiesToAwaySignalInexact_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TIES_TO_AWAY, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardZero` (unsigned).
func d128_toUInt64TowardZeroSignalInexact_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_ZERO, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardPositive` (unsigned).
func d128_toUInt64TowardPositiveSignalInexact_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_POSITIVE, false, ctxnull)
}

// IEEE 754-2019 Section 5.4.1 `convertToIntegerExactTowardNegative` (unsigned).
func d128_toUInt64TowardNegativeSignalInexact_ctxnull(x d128, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, const_ROUND_TOWARD_NEGATIVE, false, ctxnull)
}

// d128_toUInt64_rnd_ctxnull is `convertToInteger` (unsigned) in any rounding direction,
// including the GDAS extensions that have no IEEE 754 named operation (round-up,
// round-05up).
func d128_toUInt64_rnd_ctxnull(x d128, rounding round, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, rounding, true, ctxnull)
}

// d128_toUInt64SignalInexact_rnd_ctxnull is `convertToIntegerExact` (unsigned) in any
// rounding direction.
func d128_toUInt64SignalInexact_rnd_ctxnull(x d128, rounding round, ctxnull *context) uint64 {
	return d128ConvertToUInt64_ctxnull(x, rounding, false, ctxnull)
}
