// IEEE 754-2019 Section 5.3.3 logB and scaleB, Section 5.7.3 sameQuantum, the
// quantum-exponent query, and Section 5.3.2 quantize. logB(x) returns the adjusted
// (scientific) exponent of x as a D128 and signals divisionByZero on a zero; scaleB(x,
// n) returns x * 10^n. quantize is the one operation here with the _tte / _rnd / _ctx
// / _rnd_ctxnull ladder.

package decimal128

import "math/bits"

import "math"

// d128_logB_ctxnull returns `logB(x)` -- the adjusted (scientific) exponent as a `D128`,
// following IEEE 754-2019 Section 5.3.3.
//
// | Input           | Result                                    |
// |-----------------|-------------------------------------------|
// | finite non-zero | `D128.from(sciExp)`                 |
// | +/-0              | -inf, signals `divisionByZero`              |
// | +/-inf              | +inf                                        |
// | qNaN            | NaN (propagates, no flag)                 |
// | sNaN            | NaN, signals `invalidOperation`           |
func d128_logB_ctxnull(x d128, ctxnull *context) d128 {
	if d128_isZER(x) {
		return ctxSignalDivByZero_ctxnull(ctxnull, true)
	}
	if d128_isFNZ(x) {
		return d128_fromInt64(d128_sciExp(x))
	}
	if d128_isINF(x) {
		return const_D128_POS_INFINITY
	}
	// NaN: qNaN propagates, sNaN signals invalid_operation.
	return ctxNanOperand1_ctxnull(ctxnull, x)
}

// d128_fromInt64QExp_ctxnull returns `n * 10^qExp`: n is the signed coefficient
// and qExp the quantum exponent, as a Parquet or SQL DECIMAL(p, s) value gives
// them with qExp = -s. Every int64 fits in the 34-digit coefficient, so a qExp
// in -6176..6111 packs the two fields exactly, keeping qExp as the quantum, and
// signals nothing. A qExp outside that range gives `scaleB(n, qExp)`: the value
// rounded in ctx's rounding direction (ties to even when ctxnull is nil), with
// overflow, underflow and inexact signaled as scaleB signals them. A zero n
// gives +0, never -0.
func d128_fromInt64QExp_ctxnull(n int64, qExp int, ctxnull *context) d128 {
	// Unsigned arithmetic, so math.MinInt64 gives the magnitude 2^63.
	mask := uint64(n >> 63)
	magnitude := (uint64(n) ^ mask) - mask
	signBit := mask & (1 << 49)
	if qExp >= -6176 && qExp <= 6111 {
		return d128{ubdLo64: int64(magnitude), ubdHi64: int64(uint64(int64(qExp))<<50 | signBit)}
	}
	return d128_scaleB_ctxnull(d128{ubdLo64: int64(magnitude), ubdHi64: int64(signBit)}, qExp, ctxnull)
}

// d128_scaleB_ctxnull returns `x * 10^pow10Delta`, rounded as needed within `ctx`.
//
// Equivalent to IEEE 754-2019 Section 5.3.3 `scaleB`.
//
// Infinities pass through unchanged; sNaNs signal `invalid_operation`.
func d128_scaleB_ctxnull(x d128, pow10Delta int, ctxnull *context) d128 {
	if d128_isFIN(x) {
		pow10DeltaCapped := max(min(pow10Delta, 100_000), -100_000)
		qNew := d128_qExp(x) + pow10DeltaCapped
		rounding := const_ROUND_TIES_TO_EVEN
		if ctxnull != nil {
			rounding = ctxnull.round
		}
		if rounding == const_ROUND_05_UP {
			// Cold route: toward zero, then fix the last digit (round05_up.go).
			tz := newContextRound(const_ROUND_TOWARD_ZERO)
			t := finalize_128_ctxnull(d128_signFlag(x), qNew, d128_u128(x), const_RESIDUE_EXACT,
				const_ROUND_TOWARD_ZERO, tz)
			return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
		}
		return finalize_128_ctxnull(d128_signFlag(x), qNew, d128_u128(x), const_RESIDUE_EXACT, rounding, ctxnull)
	}
	if d128_isINF(x) {
		return x
	}
	return ctxNanOperand1_ctxnull(ctxnull, x)
}

// d128_isSameQuantum returns `true` if `x` and `other` share the same *quantum* (same
// encoded exponent `qExp`), per IEEE 754-2019 Section 5.7.3.
//
// Two values have the same quantum when their exponents are identical
// after encoding, regardless of whether their numerical values are
// equal. For non-finite values: two infinities share a quantum; a NaN
// shares a quantum only with another NaN.
func d128_isSameQuantum(x, other d128) bool {
	if d128_isFIN(x) {
		return d128_isFIN(other) && d128_qExp(x) == d128_qExp(other)
	}
	if d128_isINF(x) {
		return d128_isINF(other)
	}
	return d128_isNAN(other)
}

// The quantum (encoded exponent) of a finite x. A non-finite x signals
// invalidOperation and returns the minimum integer as a sentinel.
func d128_quantumInt_ctxnull(x d128, ctxnull *context) int {
	if d128_isFIN(x) {
		return d128_qExp(x)
	}
	_ = ctxSignalInvalidOperation_ctxnull(ctxnull, causeQuantumOfNonFinite, x)
	return math.MinInt
}

// d128_quantize_tte returns `x` rescaled to the quantum (encoded exponent) of `y`, per
// IEEE 754-2019 Section 5.3.2 `quantize`.
//
// The numerical value of `x` is rounded -- under `ctx`'s rounding -- to the
// exponent of `y`, keeping the sign of `x`. Moving to a *finer* quantum
// (`qExp(y) < qExp(x)`) appends zeros and is always exact; moving to
// a *coarser* quantum rounds and may signal `inexact`.
//
// | Inputs                          | Result                              |
// |---------------------------------|-------------------------------------|
// | both finite, fits in 34 digits  | value of `x` at `qExp(y)`           |
// | both finite, needs > 34 digits  | NaN, signals `invalidOperation`     |
// | both +/-inf                         | +/-inf with the sign of `x`             |
// | exactly one +/-inf                  | NaN, signals `invalidOperation`     |
// | any NaN                         | propagated NaN (sNaN => invalid)     |
//
// `quantize` never signals `overflow` or `underflow`: the target exponent
// comes from a valid operand, and the coefficient either shrinks (coarser)
// or is checked against precision up front (finer).
//
// `_rnd_ctxnull` is the canonical body (rounding as a value, sink optional);
// the `_tte` / `_rnd` / `_ctx` rungs below forward into it -- the same factoring
// as `d128_divide_*` (D128ArithDiv). `quantize` is the sole rounding op with a
// `_rnd` form; the non-rounding neighbours (scaleB/logB/...) keep bare `_ctxnull`.
func d128_quantize_tte(x, y d128) d128 {
	return d128_quantize_rnd_ctxnull(x, y, const_ROUND_TIES_TO_EVEN, nil)
}

func d128_quantize_rnd(x, y d128, rnd round) d128 { return d128_quantize_rnd_ctxnull(x, y, rnd, nil) }

func d128_quantize_ctx(x, y d128, ctx *context) d128 {
	return d128_quantize_rnd_ctxnull(x, y, ctx.round, ctx)
}

// quantize(x, y): x rescaled to the quantum (encoded exponent) of y, keeping
// x's sign (IEEE 754-2019 Section 5.3.2). The entry takes, as decimal128-c's
// inline entry does, x finite with a coefficient below 2^64 (which excludes the
// non-finite values, whose coefficient bits are set), y finite at a quantum of
// -6143 or more (so the result cannot be subnormal), and a change of quantum of
// at most 19 digits. To a coarser quantum the coefficient is divided by 10^k
// with one reciprocal multiply and rounded in the direction given, inexact
// signaled when digits are dropped; to a finer one it is multiplied by 10^k when
// the product stays below 2^112, so below 10^34. Round05Up and every other case
// go to d128_quantize_slow_rnd_ctxnull.
func d128_quantize_rnd_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	qTarget := d128_qExp(y)
	delta := d128_qExp(x) - qTarget
	if d128_hi49(x) == 0 && qTarget >= -6143 && uint(delta+19) <= 38 {
		sign := d128_signFlag(x)
		c := uint64(x.ubdLo64)
		if delta < 0 {
			k := -delta
			d := uint64(pow10_128_dw0(k))
			hi, _ := bits.Mul64(c>>uint(k), recip5_64_m(k))
			q := hi >> recip5_64_s(k)
			r := c - q*d
			half := d >> 1
			var up bool
			switch rounding {
			case const_ROUND_TIES_TO_EVEN:
				up = r > half || (r == half && q&1 != 0)
			case const_ROUND_TIES_TO_AWAY:
				up = r >= half && r != 0
			case const_ROUND_TOWARD_ZERO:
				up = false
			case const_ROUND_TOWARD_POSITIVE:
				up = r != 0 && !sign
			case const_ROUND_TOWARD_NEGATIVE:
				up = r != 0 && sign
			case const_ROUND_AWAY_FROM_ZERO:
				up = r != 0
			default:
				return d128_quantize_slow_rnd_ctxnull(x, y, rounding, ctxnull)
			}
			if up {
				q++ // q <= (2^64 - 1) / 10 + 1: no carry out of the word
			}
			if r != 0 && ctxnull != nil {
				ctxnull.flags.set(const_INEXACT)
			}
			return d128Pack(sign, qTarget, int64(q), 0)
		}
		hi, lo := bits.Mul64(c, uint64(pow10_128_dw0(delta)))
		if hi>>48 == 0 {
			return d128Pack(sign, qTarget, int64(lo), int64(hi))
		}
	}
	// d128_quantize_slow_rnd_ctxnull's body, written out: Go has no forced
	// inlining, and the entry is not inlined in the caller as decimal128-c's is,
	// so calling it would put a call between the entry and the coarser path.
	if rounding != const_ROUND_05_UP && d128_isFinite(x) && d128_isFinite(y) {
		if d := -delta; uint(d-1) < 34 {
			return quantizeCoarser_ctxnull(x, qTarget, d, rounding, ctxnull)
		}
	}
	return d128_quantize_general_ctxnull(x, y, rounding, ctxnull)
}

// The out-of-line rest of quantize: both operands finite and y's exponent 1 to
// 34 places above x's -- a computed value rounded to its unit -- is
// quantizeCoarser_ctxnull's; everything else is the general body's.
func d128_quantize_slow_rnd_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	if rounding != const_ROUND_05_UP && d128_isFinite(x) && d128_isFinite(y) {
		qTarget := d128_qExp(y)
		if d := qTarget - d128_qExp(x); uint(d-1) < 34 {
			return quantizeCoarser_ctxnull(x, qTarget, d, rounding, ctxnull)
		}
	}
	return d128_quantize_general_ctxnull(x, y, rounding, ctxnull)
}

// The general body of quantize.
func d128_quantize_general_ctxnull(x, y d128, rounding round, ctxnull *context) d128 {
	if rounding == const_ROUND_05_UP {
		// Cold route: toward zero, then fix the last digit (round05_up.go).
		tz := newContextRound(const_ROUND_TOWARD_ZERO)
		t := d128_quantize_rnd_ctxnull(x, y, const_ROUND_TOWARD_ZERO, tz)
		return round05Up_finish_ctxnull(t, tz.flags, ctxnull)
	}
	if d128_isNAN(x) || d128_isNAN(y) {
		return ctxNanOperand2_ctxnull(ctxnull, x, y)
	}
	xInf := d128_isINF(x)
	yInf := d128_isINF(y)
	if xInf || yInf {
		if xInf && yInf {
			return d128_infinity(d128_signFlag(x))
		}
		return ctxSignalInvalidOperation_ctxnull(ctxnull, causeQuantizeExactlyOneOperandIsInfinite, const_D128_QNAN0)
	}

	// Both operands finite. The result takes its sign from x and its exponent
	// from y; only the coefficient is recomputed.
	sign := d128_signFlag(x)
	qTarget := d128_qExp(y)
	coeff := d128_u128(x)

	// Zero has no significant digits: representable at any exponent, exactly.
	if isZero_bool_128(coeff.dw0, coeff.dw1) {
		return d128_zero(sign, qTarget)
	}

	delta := d128_qExp(x) - qTarget
	if delta == 0 {
		return x
	}
	if delta > 0 {
		// Finer quantum: append delta zeros. Exact, unless the coefficient
		// would exceed 34 digits — which GDAS / IEEE 754 make invalid.
		if digitLen_int_128(coeff.dw0, coeff.dw1)+delta > 34 {
			return ctxSignalInvalidOperation_ctxnull(ctxnull, causeQuantizeResultWouldExceedPrecision, const_D128_QNAN0)
		}
		scaled := mulPow10_128_128(coeff.dw0, coeff.dw1, delta)
		return finalize_128_ctxnull(sign, qTarget, scaled, const_RESIDUE_EXACT, rounding, ctxnull)
	}
	// Coarser quantum: drop -delta low digits, rounding via finalize (which
	// raises inexact when the discarded digits are non-zero).
	qr := div_128_pow10_checked_q128res(coeff, -delta)
	reduced := fromLoHi_128_64x64(qr.quotDw0, qr.quotDw1)
	return finalize_128_ctxnull(sign, qTarget, reduced, qr.residue, rounding, ctxnull)
}
