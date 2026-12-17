// Computational operations beyond the four basic operators, at all three rung
// levels: the bare forms (ties-to-even, quiet) are methods on Decimal128; the
// rounding-direction forms (round in a chosen direction, no flags) are methods
// on Rounding; and the flag-tracking forms are receiver methods on Context
// (round by the context, accumulate exceptions).

package decimal128

// --- bare methods on Decimal128 (ties-to-even, quiet) ---

// Sqrt returns the square root, rounded ties-to-even.
func (d Decimal128) Sqrt() Decimal128 { return Decimal128{d128_sqrt_tte(d.core)} }

// RSqrt returns the reciprocal of the square root (`1/sqrt(d)`), rounded
// ties-to-even (IEEE 754 `rSqrt`). Correctly rounded in every rounding direction.
func (d Decimal128) RSqrt() Decimal128 { return Decimal128{d128_rSqrt_tte(d.core)} }

// Hypot returns `sqrt(d^2 + other^2)` without overflow or underflow in between,
// rounded ties-to-even (IEEE 754 `hypot`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Hypot(other Decimal128) Decimal128 {
	return Decimal128{d128_hypot_tte(d.core, other.core)}
}

// Sinh returns the hyperbolic sine, rounded ties-to-even (IEEE 754 `sinh`). Correctly
// rounded in every rounding direction.
func (d Decimal128) Sinh() Decimal128 { return Decimal128{d128_sinh_tte(d.core)} }

// Cosh returns the hyperbolic cosine, rounded ties-to-even (IEEE 754 `cosh`). Correctly
// rounded in every rounding direction.
func (d Decimal128) Cosh() Decimal128 { return Decimal128{d128_cosh_tte(d.core)} }

// Tanh returns the hyperbolic tangent, rounded ties-to-even (IEEE 754 `tanh`).
// Correctly rounded in every rounding direction.
func (d Decimal128) Tanh() Decimal128 { return Decimal128{d128_tanh_tte(d.core)} }

// Asinh returns the inverse hyperbolic sine, rounded ties-to-even (IEEE 754 `asinh`).
// Correctly rounded in every rounding direction.
func (d Decimal128) Asinh() Decimal128 { return Decimal128{d128_asinh_tte(d.core)} }

// Acosh returns the inverse hyperbolic cosine, rounded ties-to-even (IEEE 754 `acosh`).
// Below 1 it yields NaN (`FlagInvalidOperation`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Acosh() Decimal128 { return Decimal128{d128_acosh_tte(d.core)} }

// Atanh returns the inverse hyperbolic tangent, rounded ties-to-even (IEEE 754
// `atanh`). Outside [-1, 1] it yields NaN (`FlagInvalidOperation`); at ±1, ±inf
// (`FlagDivisionByZero`). Correctly rounded in every rounding direction.
func (d Decimal128) Atanh() Decimal128 { return Decimal128{d128_atanh_tte(d.core)} }

// Sin returns the sine of this value, in radians, rounded ties-to-even (IEEE 754 `sin`).
// Correctly rounded in every rounding direction.
func (d Decimal128) Sin() Decimal128 { return Decimal128{d128_sin_tte(d.core)} }

// Cos returns the cosine of this value, in radians, rounded ties-to-even (IEEE 754
// `cos`). Correctly rounded in every rounding direction.
func (d Decimal128) Cos() Decimal128 { return Decimal128{d128_cos_tte(d.core)} }

// Tan returns the tangent of this value, in radians, rounded ties-to-even (IEEE 754
// `tan`). Correctly rounded in every rounding direction.
func (d Decimal128) Tan() Decimal128 { return Decimal128{d128_tan_tte(d.core)} }

// SinPi returns sin(pi d), d in half-revolutions, rounded ties-to-even (IEEE 754
// `sinPi`). Correctly rounded in every rounding direction.
func (d Decimal128) SinPi() Decimal128 { return Decimal128{d128_sinPi_tte(d.core)} }

// CosPi returns cos(pi d), d in half-revolutions, rounded ties-to-even (IEEE 754
// `cosPi`). Correctly rounded in every rounding direction.
func (d Decimal128) CosPi() Decimal128 { return Decimal128{d128_cosPi_tte(d.core)} }

// TanPi returns tan(pi d), d in half-revolutions, rounded ties-to-even (IEEE 754
// `tanPi`). At an odd multiple of 1/2 it yields ±inf (`FlagDivisionByZero`). Correctly
// rounded in every rounding direction.
func (d Decimal128) TanPi() Decimal128 { return Decimal128{d128_tanPi_tte(d.core)} }

// Asin returns the arcsine, in radians, rounded ties-to-even (IEEE 754 `asin`). Outside
// [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Asin() Decimal128 { return Decimal128{d128_asin_tte(d.core)} }

// Acos returns the arccosine, in radians, rounded ties-to-even (IEEE 754 `acos`).
// Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded in every
// rounding direction.
func (d Decimal128) Acos() Decimal128 { return Decimal128{d128_acos_tte(d.core)} }

// Atan returns the arctangent, in radians, rounded ties-to-even (IEEE 754 `atan`).
// Correctly rounded in every rounding direction.
func (d Decimal128) Atan() Decimal128 { return Decimal128{d128_atan_tte(d.core)} }

// AsinPi returns the arcsine, in half-revolutions, rounded ties-to-even (IEEE 754
// `asinPi`). Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded
// in every rounding direction.
func (d Decimal128) AsinPi() Decimal128 { return Decimal128{d128_asinPi_tte(d.core)} }

// AcosPi returns the arccosine, in half-revolutions, rounded ties-to-even (IEEE 754
// `acosPi`). Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded
// in every rounding direction.
func (d Decimal128) AcosPi() Decimal128 { return Decimal128{d128_acosPi_tte(d.core)} }

// AtanPi returns the arctangent, in half-revolutions, rounded ties-to-even (IEEE 754
// `atanPi`). Correctly rounded in every rounding direction.
func (d Decimal128) AtanPi() Decimal128 { return Decimal128{d128_atanPi_tte(d.core)} }

// Atan2 returns the angle of the point (`x`, d), in radians, rounded ties-to-even (IEEE
// 754 `atan2(y, x)` with y = d). Correctly rounded in every rounding direction.
func (d Decimal128) Atan2(x Decimal128) Decimal128 {
	return Decimal128{d128_atan2_tte(d.core, x.core)}
}

// Atan2Pi returns the angle of the point (`x`, d), in half-revolutions, rounded
// ties-to-even (IEEE 754 `atan2Pi(y, x)` with y = d). Correctly rounded in every
// rounding direction.
func (d Decimal128) Atan2Pi(x Decimal128) Decimal128 {
	return Decimal128{d128_atan2Pi_tte(d.core, x.core)}
}

// Square returns this value squared (`d * d`), rounded ties-to-even.
func (d Decimal128) Square() Decimal128 { return Decimal128{d128_square_tte(d.core)} }

// FMA returns `d + (a * b)` computed with a single rounding (ties-to-even).
func (d Decimal128) FMA(a, b Decimal128) Decimal128 {
	return Decimal128{d128_fma_tte(a.core, b.core, d.core)}
}

// Exp returns e raised to this value (`e^x`), rounded ties-to-even. Correctly
// rounded in every rounding direction.
func (d Decimal128) Exp() Decimal128 { return Decimal128{d128_exp_tte(d.core)} }

// Exp2 returns 2 raised to this value (`2^x`), rounded ties-to-even.
// Correctly rounded in every rounding direction.
func (d Decimal128) Exp2() Decimal128 { return Decimal128{d128_exp2_tte(d.core)} }

// Exp10 returns 10 raised to this value (`10^x`), rounded ties-to-even.
// Correctly rounded in every rounding direction.
func (d Decimal128) Exp10() Decimal128 { return Decimal128{d128_exp10_tte(d.core)} }

// Log returns the natural logarithm (`ln x`), rounded ties-to-even. Correctly
// rounded in every rounding direction.
func (d Decimal128) Log() Decimal128 { return Decimal128{d128_log_tte(d.core)} }

// Log2 returns the base-2 logarithm (`log2 x`), rounded ties-to-even.
// Correctly rounded in every rounding direction.
func (d Decimal128) Log2() Decimal128 { return Decimal128{d128_log2_tte(d.core)} }

// Log10 returns the base-10 logarithm (`log10 x`), rounded ties-to-even.
// Correctly rounded in every rounding direction.
func (d Decimal128) Log10() Decimal128 { return Decimal128{d128_log10_tte(d.core)} }

// Logp1 returns the natural logarithm of one plus this value (`ln(1 + x)`),
// accurate for x near 0 where computing `Log` of `1 + x` would lose digits,
// rounded ties-to-even (IEEE 754 `logp1`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Logp1() Decimal128 { return Decimal128{d128_logp1_tte(d.core)} }

// Log2p1 returns the base-2 logarithm of one plus this value (`log2(1 + x)`),
// rounded ties-to-even (IEEE 754 `log2p1`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Log2p1() Decimal128 { return Decimal128{d128_log2p1_tte(d.core)} }

// Log10p1 returns the base-10 logarithm of one plus this value (`log10(1 +
// x)`), rounded ties-to-even (IEEE 754 `log10p1`). Correctly rounded in every
// rounding direction.
func (d Decimal128) Log10p1() Decimal128 { return Decimal128{d128_log10p1_tte(d.core)} }

// Expm1 returns `e` raised to this value, minus one (`e^x - 1`), accurate for x
// near 0 where computing `exp(x) - 1` would cancel, rounded ties-to-even (IEEE
// 754 `expm1`). Correctly rounded in every rounding direction.
func (d Decimal128) Expm1() Decimal128 { return Decimal128{d128_expm1_tte(d.core)} }

// Exp2m1 returns 2 raised to this value, minus one (`2^x - 1`), rounded
// ties-to-even (IEEE 754 `exp2m1`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Exp2m1() Decimal128 { return Decimal128{d128_exp2m1_tte(d.core)} }

// Exp10m1 returns 10 raised to this value, minus one (`10^x - 1`), rounded
// ties-to-even (IEEE 754 `exp10m1`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Exp10m1() Decimal128 { return Decimal128{d128_exp10m1_tte(d.core)} }

// Pown returns this value raised to the integer power `n` (`d^n`), rounded
// ties-to-even (IEEE 754 `pown`). Correctly rounded in every rounding
// direction.
func (d Decimal128) Pown(n int) Decimal128 { return Decimal128{d128_pown_tte(d.core, n)} }

// Pow returns this value raised to the decimal power `exponent` (`d^exponent`),
// rounded ties-to-even (IEEE 754 `pow`). A negative base with a non-integer
// exponent yields NaN (`FlagInvalidOperation`). Correctly rounded in every
// rounding direction.
func (d Decimal128) Pow(exponent Decimal128) Decimal128 {
	return Decimal128{d128_pow_tte(d.core, exponent.core)}
}

// Powr returns this value raised to the decimal power `exponent` as
// `exp(exponent * log(d))`, rounded ties-to-even (IEEE 754 `powr`): a negative
// base yields NaN (`FlagInvalidOperation`), and so do `Powr(±0, ±0)`,
// `Powr(+inf, ±0)` and `Powr(1, ±inf)`. Correctly rounded in every rounding
// direction.
func (d Decimal128) Powr(exponent Decimal128) Decimal128 {
	return Decimal128{d128_powr_tte(d.core, exponent.core)}
}

// Rootn returns the `n`th root of this value (`d^(1/n)`), rounded ties-to-even
// (IEEE 754 `rootn`). An even-degree root of a negative value yields NaN
// (`FlagInvalidOperation`); `n` must be non-zero. Correctly rounded in every
// rounding direction.
func (d Decimal128) Rootn(n int) Decimal128 { return Decimal128{d128_rootn_tte(d.core, n)} }

// Compound returns `(1 + d)` raised to the integer power `n` (IEEE 754
// `compound`), rounded ties-to-even -- the compound growth of a rate `d` over
// `n` periods. `d` must be >= -1 (else NaN, `FlagInvalidOperation`).
func (d Decimal128) Compound(n int) Decimal128 { return Decimal128{d128_compound_tte(d.core, n)} }

// RemainderTrunc returns the truncating remainder of `d / other` -- quotient
// truncated toward zero (fmod / C `%` semantics).
func (d Decimal128) RemainderTrunc(other Decimal128) Decimal128 {
	return Decimal128{d128_remainderTrunc(d.core, other.core)}
}

// RemainderNear returns the IEEE 754 near remainder of `d / other` -- quotient
// rounded to nearest, ties to even.
func (d Decimal128) RemainderNear(other Decimal128) Decimal128 {
	return Decimal128{d128_remainderNear(d.core, other.core)}
}

// IntegerDivide returns the integer part of `d / other`, truncated toward zero
// (IEEE 754 `divideInteger` / GDAS divide-integer), rounded ties-to-even.
func (d Decimal128) IntegerDivide(other Decimal128) Decimal128 {
	return Decimal128{d128_divideInteger(d.core, other.core)}
}

// Logb returns the adjusted (scientific) exponent of this value as a
// `Decimal128` (IEEE 754 `logB`): `floor(log10|d|)` for finite nonzero values,
// `-inf` for zero, `+inf` for infinity, NaN for NaN.
func (d Decimal128) Logb() Decimal128 { return Decimal128{d128_logB_ctxnull(d.core, nil)} }

// --- context-receiver forms (rounded by the context, flag-tracked) ---

// Sqrt returns the square root of `x`, rounded and flag-tracked through this
// context.
func (c *Context) Sqrt(x Decimal128) Decimal128 {
	return Decimal128{d128_sqrt_ctx(x.core, c.core)}
}

// RSqrt returns `1/sqrt(x)` (IEEE 754 `rSqrt`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) RSqrt(x Decimal128) Decimal128 {
	return Decimal128{d128_rSqrt_ctx(x.core, c.core)}
}

// Hypot returns `sqrt(x^2 + y^2)` (IEEE 754 `hypot`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) Hypot(x, y Decimal128) Decimal128 {
	return Decimal128{d128_hypot_ctx(x.core, y.core, c.core)}
}

// Sinh returns the hyperbolic sine of `x` (IEEE 754 `sinh`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) Sinh(x Decimal128) Decimal128 {
	return Decimal128{d128_sinh_ctx(x.core, c.core)}
}

// Cosh returns the hyperbolic cosine of `x` (IEEE 754 `cosh`), flag-tracked through
// this context. Correctly rounded in every rounding direction.
func (c *Context) Cosh(x Decimal128) Decimal128 {
	return Decimal128{d128_cosh_ctx(x.core, c.core)}
}

// Tanh returns the hyperbolic tangent of `x` (IEEE 754 `tanh`), flag-tracked through
// this context. Correctly rounded in every rounding direction.
func (c *Context) Tanh(x Decimal128) Decimal128 {
	return Decimal128{d128_tanh_ctx(x.core, c.core)}
}

// Asinh returns the inverse hyperbolic sine of `x` (IEEE 754 `asinh`), flag-tracked
// through this context. Correctly rounded in every rounding direction.
func (c *Context) Asinh(x Decimal128) Decimal128 {
	return Decimal128{d128_asinh_ctx(x.core, c.core)}
}

// Acosh returns the inverse hyperbolic cosine of `x` (IEEE 754 `acosh`), flag-tracked
// through this context. Below 1 it yields NaN (`FlagInvalidOperation`). Correctly
// rounded in every rounding direction.
func (c *Context) Acosh(x Decimal128) Decimal128 {
	return Decimal128{d128_acosh_ctx(x.core, c.core)}
}

// Atanh returns the inverse hyperbolic tangent of `x` (IEEE 754 `atanh`), flag-tracked
// through this context. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`); at ±1,
// ±inf (`FlagDivisionByZero`). Correctly rounded in every rounding direction.
func (c *Context) Atanh(x Decimal128) Decimal128 {
	return Decimal128{d128_atanh_ctx(x.core, c.core)}
}

// Sin returns the sine of `x`, in radians (IEEE 754 `sin`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) Sin(x Decimal128) Decimal128 {
	return Decimal128{d128_sin_ctx(x.core, c.core)}
}

// Cos returns the cosine of `x`, in radians (IEEE 754 `cos`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) Cos(x Decimal128) Decimal128 {
	return Decimal128{d128_cos_ctx(x.core, c.core)}
}

// Tan returns the tangent of `x`, in radians (IEEE 754 `tan`), flag-tracked through this
// context. Correctly rounded in every rounding direction.
func (c *Context) Tan(x Decimal128) Decimal128 {
	return Decimal128{d128_tan_ctx(x.core, c.core)}
}

// SinPi returns sin(pi x), `x` in half-revolutions (IEEE 754 `sinPi`), flag-tracked
// through this context. Correctly rounded in every rounding direction.
func (c *Context) SinPi(x Decimal128) Decimal128 {
	return Decimal128{d128_sinPi_ctx(x.core, c.core)}
}

// CosPi returns cos(pi x), `x` in half-revolutions (IEEE 754 `cosPi`), flag-tracked
// through this context. Correctly rounded in every rounding direction.
func (c *Context) CosPi(x Decimal128) Decimal128 {
	return Decimal128{d128_cosPi_ctx(x.core, c.core)}
}

// TanPi returns tan(pi x), `x` in half-revolutions (IEEE 754 `tanPi`), flag-tracked
// through this context. At an odd multiple of 1/2 it yields ±inf (`FlagDivisionByZero`).
// Correctly rounded in every rounding direction.
func (c *Context) TanPi(x Decimal128) Decimal128 {
	return Decimal128{d128_tanPi_ctx(x.core, c.core)}
}

// Asin returns the arcsine of `x`, in radians (IEEE 754 `asin`), flag-tracked through
// this context. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly
// rounded in every rounding direction.
func (c *Context) Asin(x Decimal128) Decimal128 {
	return Decimal128{d128_asin_ctx(x.core, c.core)}
}

// Acos returns the arccosine of `x`, in radians (IEEE 754 `acos`), flag-tracked through
// this context. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly
// rounded in every rounding direction.
func (c *Context) Acos(x Decimal128) Decimal128 {
	return Decimal128{d128_acos_ctx(x.core, c.core)}
}

// Atan returns the arctangent of `x`, in radians (IEEE 754 `atan`), flag-tracked through
// this context. Correctly rounded in every rounding direction.
func (c *Context) Atan(x Decimal128) Decimal128 {
	return Decimal128{d128_atan_ctx(x.core, c.core)}
}

// AsinPi returns the arcsine of `x`, in half-revolutions (IEEE 754 `asinPi`),
// flag-tracked through this context. Outside [-1, 1] it yields NaN
// (`FlagInvalidOperation`). Correctly rounded in every rounding direction.
func (c *Context) AsinPi(x Decimal128) Decimal128 {
	return Decimal128{d128_asinPi_ctx(x.core, c.core)}
}

// AcosPi returns the arccosine of `x`, in half-revolutions (IEEE 754 `acosPi`),
// flag-tracked through this context. Outside [-1, 1] it yields NaN
// (`FlagInvalidOperation`). Correctly rounded in every rounding direction.
func (c *Context) AcosPi(x Decimal128) Decimal128 {
	return Decimal128{d128_acosPi_ctx(x.core, c.core)}
}

// AtanPi returns the arctangent of `x`, in half-revolutions (IEEE 754 `atanPi`),
// flag-tracked through this context. Correctly rounded in every rounding direction.
func (c *Context) AtanPi(x Decimal128) Decimal128 {
	return Decimal128{d128_atanPi_ctx(x.core, c.core)}
}

// Atan2 returns the angle of the point (`x`, `y`), in radians (IEEE 754 `atan2(y, x)`),
// flag-tracked through this context. Correctly rounded in every rounding direction.
func (c *Context) Atan2(y, x Decimal128) Decimal128 {
	return Decimal128{d128_atan2_ctx(y.core, x.core, c.core)}
}

// Atan2Pi returns the angle of the point (`x`, `y`), in half-revolutions (IEEE 754
// `atan2Pi(y, x)`), flag-tracked through this context. Correctly rounded in every
// rounding direction.
func (c *Context) Atan2Pi(y, x Decimal128) Decimal128 {
	return Decimal128{d128_atan2Pi_ctx(y.core, x.core, c.core)}
}

// Square returns `x^2` (`x * x`), rounded and flag-tracked through this
// context.
func (c *Context) Square(x Decimal128) Decimal128 {
	return Decimal128{d128_square_ctx(x.core, c.core)}
}

// FMA returns `a * b + addend` (fused multiply-add) with a single rounding,
// flag-tracked through this context. Matches Python `decimal.Context.fma` / GDAS
// `fusedMultiplyAdd`.
func (c *Context) FMA(a, b, addend Decimal128) Decimal128 {
	return Decimal128{d128_fma_ctx(a.core, b.core, addend.core, c.core)}
}

// Exp returns `e^x`, flag-tracked through this context. Correctly rounded in
// every rounding direction.
func (c *Context) Exp(x Decimal128) Decimal128 {
	return Decimal128{d128_exp_ctx(x.core, c.core)}
}

// Exp2 returns `2^x`, flag-tracked through this context. Correctly rounded in
// every rounding direction.
func (c *Context) Exp2(x Decimal128) Decimal128 {
	return Decimal128{d128_exp2_ctx(x.core, c.core)}
}

// Exp10 returns `10^x`, flag-tracked through this context. Correctly rounded in
// every rounding direction.
func (c *Context) Exp10(x Decimal128) Decimal128 {
	return Decimal128{d128_exp10_ctx(x.core, c.core)}
}

// Log returns ln x, flag-tracked through this context. Correctly rounded in
// every rounding direction.
func (c *Context) Log(x Decimal128) Decimal128 {
	return Decimal128{d128_log_ctx(x.core, c.core)}
}

// Log2 returns `log2 x`, flag-tracked through this context. Correctly rounded
// in every rounding direction.
func (c *Context) Log2(x Decimal128) Decimal128 {
	return Decimal128{d128_log2_ctx(x.core, c.core)}
}

// Log10 returns `log10 x`, flag-tracked through this context. Correctly rounded
// in every rounding direction.
func (c *Context) Log10(x Decimal128) Decimal128 {
	return Decimal128{d128_log10_ctx(x.core, c.core)}
}

// Logp1 returns `ln(1 + x)`, flag-tracked through this context. Correctly
// rounded in every rounding direction.
func (c *Context) Logp1(x Decimal128) Decimal128 {
	return Decimal128{d128_logp1_ctx(x.core, c.core)}
}

// Log2p1 returns `log2(1 + x)`, flag-tracked through this context. Correctly
// rounded in every rounding direction.
func (c *Context) Log2p1(x Decimal128) Decimal128 {
	return Decimal128{d128_log2p1_ctx(x.core, c.core)}
}

// Log10p1 returns `log10(1 + x)`, flag-tracked through this context. Correctly
// rounded in every rounding direction.
func (c *Context) Log10p1(x Decimal128) Decimal128 {
	return Decimal128{d128_log10p1_ctx(x.core, c.core)}
}

// Expm1 returns `e^x - 1`, flag-tracked through this context. Correctly rounded
// in every rounding direction.
func (c *Context) Expm1(x Decimal128) Decimal128 {
	return Decimal128{d128_expm1_ctx(x.core, c.core)}
}

// Exp2m1 returns `2^x - 1`, flag-tracked through this context. Correctly
// rounded in every rounding direction.
func (c *Context) Exp2m1(x Decimal128) Decimal128 {
	return Decimal128{d128_exp2m1_ctx(x.core, c.core)}
}

// Exp10m1 returns `10^x - 1`, flag-tracked through this context. Correctly
// rounded in every rounding direction.
func (c *Context) Exp10m1(x Decimal128) Decimal128 {
	return Decimal128{d128_exp10m1_ctx(x.core, c.core)}
}

// Pown returns `x^n` for an integer power `n` (IEEE 754 `pown`),
// flag-tracked. Correctly rounded in every rounding direction.
func (c *Context) Pown(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_pown_ctx(x.core, n, c.core)}
}

// Pow returns `x^exponent` for a decimal power `exponent` (IEEE 754 `pow`),
// flag-tracked. Correctly rounded in every rounding direction.
func (c *Context) Pow(x, exponent Decimal128) Decimal128 {
	return Decimal128{d128_pow_ctx(x.core, exponent.core, c.core)}
}

// Powr returns `x^exponent` as `exp(exponent * log(x))` (IEEE 754 `powr`),
// flag-tracked. Correctly rounded in every rounding direction.
func (c *Context) Powr(x, exponent Decimal128) Decimal128 {
	return Decimal128{d128_powr_ctx(x.core, exponent.core, c.core)}
}

// Rootn returns the nth root of x (IEEE 754 rootn), flag-tracked. Correctly
// rounded in every rounding direction.
func (c *Context) Rootn(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_rootn_ctx(x.core, n, c.core)}
}

// Compound returns `(1 + x)^n` (IEEE 754 `compound`), flag-tracked.
func (c *Context) Compound(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_compound_ctx(x.core, n, c.core)}
}

// RemainderTrunc returns the remainder of `a / b` with the quotient truncated
// toward zero, flag-tracked (e.g. `FlagInvalidOperation` for a zero divisor).
func (c *Context) RemainderTrunc(a, b Decimal128) Decimal128 {
	return Decimal128{d128_remainderTrunc_ctx(a.core, b.core, c.core)}
}

// RemainderNear returns the IEEE 754 remainder of a / b (quotient to nearest, ties
// to even), flag-tracked.
func (c *Context) RemainderNear(a, b Decimal128) Decimal128 {
	return Decimal128{d128_remainderNear_ctx(a.core, b.core, c.core)}
}

// IntegerDivide returns the integer part of a / b, truncated toward zero
// (IEEE 754 divideInteger), flag-tracked.
func (c *Context) IntegerDivide(a, b Decimal128) Decimal128 {
	return Decimal128{d128_divideInteger_ctx(a.core, b.core, c.core)}
}

// Logb returns the adjusted (scientific) exponent of `x` as a `Decimal128`
// (IEEE 754 `logB`), flag-tracked (`FlagDivisionByZero` for a zero operand,
// `FlagInvalidOperation` for a signaling NaN).
func (c *Context) Logb(x Decimal128) Decimal128 {
	return Decimal128{d128_logB_ctxnull(x.core, c.core)}
}

// --- rounding-direction forms (rounded in this direction, no flags) ---
//
// The flag-free counterparts of the Context math above: the rounding direction
// is the receiver, the operand(s) are parameters, and no flags are raised. The
// _rnd core rungs exist for the whole family.

// Sqrt returns the square root of x, rounded in this direction.
func (r Rounding) Sqrt(x Decimal128) Decimal128 {
	return Decimal128{d128_sqrt_rnd(x.core, r.core())}
}

// RSqrt returns `1/sqrt(x)` (IEEE 754 `rSqrt`), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) RSqrt(x Decimal128) Decimal128 {
	return Decimal128{d128_rSqrt_rnd(x.core, r.core())}
}

// Hypot returns `sqrt(x^2 + y^2)` (IEEE 754 `hypot`), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) Hypot(x, y Decimal128) Decimal128 {
	return Decimal128{d128_hypot_rnd(x.core, y.core, r.core())}
}

// Sinh returns the hyperbolic sine of `x` (IEEE 754 `sinh`), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) Sinh(x Decimal128) Decimal128 {
	return Decimal128{d128_sinh_rnd(x.core, r.core())}
}

// Cosh returns the hyperbolic cosine of `x` (IEEE 754 `cosh`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) Cosh(x Decimal128) Decimal128 {
	return Decimal128{d128_cosh_rnd(x.core, r.core())}
}

// Tanh returns the hyperbolic tangent of `x` (IEEE 754 `tanh`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) Tanh(x Decimal128) Decimal128 {
	return Decimal128{d128_tanh_rnd(x.core, r.core())}
}

// Asinh returns the inverse hyperbolic sine of `x` (IEEE 754 `asinh`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) Asinh(x Decimal128) Decimal128 {
	return Decimal128{d128_asinh_rnd(x.core, r.core())}
}

// Acosh returns the inverse hyperbolic cosine of `x` (IEEE 754 `acosh`), rounded in
// this direction. Below 1 it yields NaN (`FlagInvalidOperation`). Correctly rounded in
// every rounding direction.
func (r Rounding) Acosh(x Decimal128) Decimal128 {
	return Decimal128{d128_acosh_rnd(x.core, r.core())}
}

// Atanh returns the inverse hyperbolic tangent of `x` (IEEE 754 `atanh`), rounded in
// this direction. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`); at ±1, ±inf
// (`FlagDivisionByZero`). Correctly rounded in every rounding direction.
func (r Rounding) Atanh(x Decimal128) Decimal128 {
	return Decimal128{d128_atanh_rnd(x.core, r.core())}
}

// Sin returns the sine of `x`, in radians (IEEE 754 `sin`), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) Sin(x Decimal128) Decimal128 {
	return Decimal128{d128_sin_rnd(x.core, r.core())}
}

// Cos returns the cosine of `x`, in radians (IEEE 754 `cos`), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) Cos(x Decimal128) Decimal128 {
	return Decimal128{d128_cos_rnd(x.core, r.core())}
}

// Tan returns the tangent of `x`, in radians (IEEE 754 `tan`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) Tan(x Decimal128) Decimal128 {
	return Decimal128{d128_tan_rnd(x.core, r.core())}
}

// SinPi returns sin(pi x), `x` in half-revolutions (IEEE 754 `sinPi`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) SinPi(x Decimal128) Decimal128 {
	return Decimal128{d128_sinPi_rnd(x.core, r.core())}
}

// CosPi returns cos(pi x), `x` in half-revolutions (IEEE 754 `cosPi`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) CosPi(x Decimal128) Decimal128 {
	return Decimal128{d128_cosPi_rnd(x.core, r.core())}
}

// TanPi returns tan(pi x), `x` in half-revolutions (IEEE 754 `tanPi`), rounded in this
// direction. At an odd multiple of 1/2 it yields ±inf (`FlagDivisionByZero`). Correctly
// rounded in every rounding direction.
func (r Rounding) TanPi(x Decimal128) Decimal128 {
	return Decimal128{d128_tanPi_rnd(x.core, r.core())}
}

// Asin returns the arcsine of `x`, in radians (IEEE 754 `asin`), rounded in this
// direction. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded
// in every rounding direction.
func (r Rounding) Asin(x Decimal128) Decimal128 {
	return Decimal128{d128_asin_rnd(x.core, r.core())}
}

// Acos returns the arccosine of `x`, in radians (IEEE 754 `acos`), rounded in this
// direction. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly rounded
// in every rounding direction.
func (r Rounding) Acos(x Decimal128) Decimal128 {
	return Decimal128{d128_acos_rnd(x.core, r.core())}
}

// Atan returns the arctangent of `x`, in radians (IEEE 754 `atan`), rounded in this
// direction. Correctly rounded in every rounding direction.
func (r Rounding) Atan(x Decimal128) Decimal128 {
	return Decimal128{d128_atan_rnd(x.core, r.core())}
}

// AsinPi returns the arcsine of `x`, in half-revolutions (IEEE 754 `asinPi`), rounded in
// this direction. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly
// rounded in every rounding direction.
func (r Rounding) AsinPi(x Decimal128) Decimal128 {
	return Decimal128{d128_asinPi_rnd(x.core, r.core())}
}

// AcosPi returns the arccosine of `x`, in half-revolutions (IEEE 754 `acosPi`), rounded
// in this direction. Outside [-1, 1] it yields NaN (`FlagInvalidOperation`). Correctly
// rounded in every rounding direction.
func (r Rounding) AcosPi(x Decimal128) Decimal128 {
	return Decimal128{d128_acosPi_rnd(x.core, r.core())}
}

// AtanPi returns the arctangent of `x`, in half-revolutions (IEEE 754 `atanPi`), rounded
// in this direction. Correctly rounded in every rounding direction.
func (r Rounding) AtanPi(x Decimal128) Decimal128 {
	return Decimal128{d128_atanPi_rnd(x.core, r.core())}
}

// Atan2 returns the angle of the point (`x`, `y`), in radians (IEEE 754 `atan2(y, x)`),
// rounded in this direction. Correctly rounded in every rounding direction.
func (r Rounding) Atan2(y, x Decimal128) Decimal128 {
	return Decimal128{d128_atan2_rnd(y.core, x.core, r.core())}
}

// Atan2Pi returns the angle of the point (`x`, `y`), in half-revolutions (IEEE 754
// `atan2Pi(y, x)`), rounded in this direction. Correctly rounded in every rounding
// direction.
func (r Rounding) Atan2Pi(y, x Decimal128) Decimal128 {
	return Decimal128{d128_atan2Pi_rnd(y.core, x.core, r.core())}
}

// FMA returns `a * b + c` (fused multiply-add) with a single rounding in this
// direction.
func (r Rounding) FMA(a, b, c Decimal128) Decimal128 {
	return Decimal128{d128_fma_rnd(a.core, b.core, c.core, r.core())}
}

// Square returns `x^2` (`x * x`), rounded in this direction.
func (r Rounding) Square(x Decimal128) Decimal128 {
	return Decimal128{d128_square_rnd(x.core, r.core())}
}

// Exp returns `e^x`, rounded in this direction. Correctly rounded in every
// rounding direction.
func (r Rounding) Exp(x Decimal128) Decimal128 {
	return Decimal128{d128_exp_rnd(x.core, r.core())}
}

// Exp2 returns `2^x`, rounded in this direction. Correctly rounded in every
// rounding direction.
func (r Rounding) Exp2(x Decimal128) Decimal128 {
	return Decimal128{d128_exp2_rnd(x.core, r.core())}
}

// Exp10 returns `10^x`, rounded in this direction. Correctly rounded in every
// rounding direction.
func (r Rounding) Exp10(x Decimal128) Decimal128 {
	return Decimal128{d128_exp10_rnd(x.core, r.core())}
}

// Log returns ln x, rounded in this direction. Correctly rounded in every
// rounding direction.
func (r Rounding) Log(x Decimal128) Decimal128 {
	return Decimal128{d128_log_rnd(x.core, r.core())}
}

// Log2 returns `log2 x`, rounded in this direction. Correctly rounded in every
// rounding direction.
func (r Rounding) Log2(x Decimal128) Decimal128 {
	return Decimal128{d128_log2_rnd(x.core, r.core())}
}

// Log10 returns `log10 x`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Log10(x Decimal128) Decimal128 {
	return Decimal128{d128_log10_rnd(x.core, r.core())}
}

// Logp1 returns `ln(1 + x)`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Logp1(x Decimal128) Decimal128 {
	return Decimal128{d128_logp1_rnd(x.core, r.core())}
}

// Log2p1 returns `log2(1 + x)`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Log2p1(x Decimal128) Decimal128 {
	return Decimal128{d128_log2p1_rnd(x.core, r.core())}
}

// Log10p1 returns `log10(1 + x)`, rounded in this direction. Correctly rounded
// in every rounding direction.
func (r Rounding) Log10p1(x Decimal128) Decimal128 {
	return Decimal128{d128_log10p1_rnd(x.core, r.core())}
}

// Expm1 returns `e^x - 1`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Expm1(x Decimal128) Decimal128 {
	return Decimal128{d128_expm1_rnd(x.core, r.core())}
}

// Exp2m1 returns `2^x - 1`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Exp2m1(x Decimal128) Decimal128 {
	return Decimal128{d128_exp2m1_rnd(x.core, r.core())}
}

// Exp10m1 returns `10^x - 1`, rounded in this direction. Correctly rounded in
// every rounding direction.
func (r Rounding) Exp10m1(x Decimal128) Decimal128 {
	return Decimal128{d128_exp10m1_rnd(x.core, r.core())}
}

// Pown returns `x^n` for an integer power `n` (IEEE 754 `pown`), rounded in
// this direction. Correctly rounded in every rounding direction.
func (r Rounding) Pown(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_pown_rnd(x.core, n, r.core())}
}

// Pow returns `x^exponent` for a decimal power `exponent` (IEEE 754 `pow`),
// rounded in this direction. Correctly rounded in every rounding direction.
func (r Rounding) Pow(x, exponent Decimal128) Decimal128 {
	return Decimal128{d128_pow_rnd(x.core, exponent.core, r.core())}
}

// Powr returns `x^exponent` as `exp(exponent * log(x))` (IEEE 754 `powr`),
// rounded in this direction. Correctly rounded in every rounding direction.
func (r Rounding) Powr(x, exponent Decimal128) Decimal128 {
	return Decimal128{d128_powr_rnd(x.core, exponent.core, r.core())}
}

// Rootn returns the nth root of x (IEEE 754 rootn), rounded in this direction.
// Correctly rounded in every rounding direction.
func (r Rounding) Rootn(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_rootn_rnd(x.core, n, r.core())}
}

// Compound returns `(1 + x)^n` (IEEE 754 `compound`), rounded in this
// direction.
func (r Rounding) Compound(x Decimal128, n int) Decimal128 {
	return Decimal128{d128_compound_rnd(x.core, n, r.core())}
}
