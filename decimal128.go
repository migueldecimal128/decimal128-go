// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

// Package decimal128 implements IEEE 754-2019 decimal128 floating point.
//
// Decimal128 is the public, Go-idiomatic face of the library; it wraps the
// package-internal d128 engine and adapts it to Go conventions — value methods,
// error-returning parsing, and idiomatic enums for rounding and formatting. The
// d128 / d128_* engine boundary is deliberately unexported: callers work only
// with Decimal128.
//
// The bare arithmetic methods (Add, Sub, Mul, Quo) round ties-to-even and track
// no flags, the way float64 arithmetic does. For an explicit rounding direction
// use the Rounding receiver methods (e.g. rnd.Add); for IEEE 754 exception
// flags use a Context.
package decimal128

import (
	"encoding/binary"
	"hash/maphash"
	"strconv"
)

// Decimal128 is an IEEE 754-2019 decimal128 floating-point value.
//
// `Decimal128` is the public face of the library: it wraps the internal engine
// value and adapts it to the language's conventions.
//
// The bare arithmetic operations (`+ - * /`) round ties-to-even with no flag
// tracking. For an explicit rounding direction use the `Rounding` methods; to
// also record IEEE 754 exception flags use the `Context` methods.
type Decimal128 struct {
	core d128
}

// --- construction ---

// FromInt64 creates a value exactly equal to the given integer.
func FromInt64(n int64) Decimal128 {
	return Decimal128{d128_fromInt64(int(n))}
}

// FromInt64QExp returns n * 10^qExp, with n the signed coefficient and qExp the
// quantum exponent: FromInt64QExp(1234, -2) is 12.34 with quantum 0.01. A
// DECIMAL(p, s) column gives qExp = -s. For a qExp in -6176..6111 the result is
// exact and keeps qExp as its quantum; outside that range it is ScaleB of n,
// ties to even, with no flag tracking. A zero n gives +0. For flag tracking
// and other rounding directions use `Context.FromInt64QExp`.
func FromInt64QExp(n int64, qExp int) Decimal128 {
	return Decimal128{d128_fromInt64QExp_ctxnull(n, qExp, nil)}
}

// FromUInt64 returns the Decimal128 value exactly equal to n.
func FromUInt64(n uint64) Decimal128 {
	return Decimal128{d128_fromUInt64(uint(n))}
}

// Parse parses a decimal string (e.g. `"3.14"`, `"-1E+10"`, `"Infinity"`,
// `"NaN"`). Returns an error if the text is not a valid decimal128 string.
func Parse(text string) (Decimal128, error) {
	if parsed, ok := d128_parse(text); ok {
		return Decimal128{parsed}, nil
	}
	return Decimal128{}, &ParseError{text}
}

// MustParse is like Parse but panics if the text is not a valid decimal128
// string. It is intended for package-level values and tests where the input is
// author-controlled.
func MustParse(text string) Decimal128 {
	d, err := Parse(text)
	if err != nil {
		panic(err)
	}
	return d
}

// ParseOrNaN parses a decimal string, returning a quiet NaN instead of an error
// when the text is not a valid decimal128 string. Rounds ties-to-even and
// raises no flags -- the only difference from `Parse` is that failure is
// reported in-band as a NaN rather than as an error. For IEEE/GDAS parse
// semantics (rounding + flags) use `Context.ParseOrNaN`.
func ParseOrNaN(text string) Decimal128 {
	return Decimal128{d128_parseOrNaN(text)}
}

// ParseError reports a string that could not be parsed as a decimal128 value.
type ParseError struct {
	// Text is the string that could not be parsed.
	Text string
}

// Error returns the message `decimal128: cannot parse "<Text>"`, with Text quoted.
func (e *ParseError) Error() string {
	return "decimal128: cannot parse " + strconv.Quote(e.Text)
}

// --- well-known values ---

// Zero returns positive zero with a quantum exponent of 0.
func Zero() Decimal128 { return Decimal128{d128_zero(false, 0)} }

// NaN returns a quiet NaN with no payload.
func NaN() Decimal128 { return Decimal128{const_D128_QNAN0} }

// SignalingNaN returns a signaling NaN with no payload.
func SignalingNaN() Decimal128 { return Decimal128{const_D128_SNAN0} }

// Inf returns positive infinity if `sign >= 0`, negative infinity otherwise.
func Inf(sign int) Decimal128 {
	if sign < 0 {
		return Decimal128{const_D128_NEG_INFINITY}
	}
	return Decimal128{const_D128_POS_INFINITY}
}

// --- classification ---

// IsNaN reports whether this value is a quiet or signaling NaN.
func (d Decimal128) IsNaN() bool { return d128_isNaN(d.core) }

// IsSignalingNaN reports whether this value is a signaling NaN.
func (d Decimal128) IsSignalingNaN() bool { return d128_isSignaling(d.core) }

// IsFinite reports whether this value is finite (neither infinite nor NaN).
func (d Decimal128) IsFinite() bool { return d128_isFinite(d.core) }

// IsInf reports whether this value is positive or negative infinity.
func (d Decimal128) IsInf() bool { return d128_isInfinite(d.core) }

// IsZero reports whether this value is positive or negative zero.
func (d Decimal128) IsZero() bool { return d128_isZero(d.core) }

// Signbit reports whether the sign of this value is negative. NaN and zero carry
// a sign like any other value.
func (d Decimal128) Signbit() bool { return d128_isSignMinus(d.core) }

// --- formatting ---

// String returns the GDAS "to-scientific-string" rendering (plain when the
// adjusted exponent allows, scientific otherwise) -- the form
// `BigDecimal.toString` and Python's `decimal.Decimal` produce.
func (d Decimal128) String() string {
	// Implements fmt.Stringer.
	return d128_format(d.core, const_FORMAT_AUTO)
}

// AppendText appends the `String` rendering of this value to b and returns the
// extended slice; the error is always nil. Implements encoding.TextAppender.
func (d Decimal128) AppendText(b []byte) ([]byte, error) {
	return d.Append(b, StyleAutomatic), nil
}

// MarshalText implements encoding.TextMarshaler using the same rendering as
// String. The encoding/json package writes this text as a quoted string.
func (d Decimal128) MarshalText() ([]byte, error) {
	return d.AppendText(nil)
}

// UnmarshalText implements encoding.TextUnmarshaler. It accepts the same
// syntax as Parse and leaves the receiver unchanged on error.
func (d *Decimal128) UnmarshalText(text []byte) error {
	value, err := Parse(string(text))
	if err != nil {
		return err
	}
	*d = value
	return nil
}

// --- arithmetic (ties-to-even, no flags) ---

// Add returns the sum of the operands, rounded ties-to-even, with no flag
// tracking.
func (d Decimal128) Add(other Decimal128) Decimal128 {
	return Decimal128{d128_add_tte(d.core, other.core)}
}

// Sub returns the difference of the operands, rounded ties-to-even, with no
// flag tracking.
func (d Decimal128) Sub(other Decimal128) Decimal128 {
	return Decimal128{d128_subtract_tte(d.core, other.core)}
}

// Mul returns the product of the operands, rounded ties-to-even, with no flag
// tracking.
func (d Decimal128) Mul(other Decimal128) Decimal128 {
	return Decimal128{d128_multiply_tte(d.core, other.core)}
}

// Quo returns the quotient of the operands, rounded ties-to-even, with no flag
// tracking.
func (d Decimal128) Quo(other Decimal128) Decimal128 {
	return Decimal128{d128_divide_tte(d.core, other.core)}
}

// Neg returns bit-level negation: the operand with its sign flipped. Never
// rounds and raises no flags.
func (d Decimal128) Neg() Decimal128 { return Decimal128{d128_negate(d.core)} }

// Abs returns the magnitude (absolute value).
func (d Decimal128) Abs() Decimal128 { return Decimal128{d128_abs(d.core)} }

// --- comparison (IEEE semantics) ---

// Equal reports whether `d == other` under IEEE rules (`+0 == -0`, NaN compares
// unequal).
func (d Decimal128) Equal(other Decimal128) bool {
	return d128_isEqual(d.core, other.core)
}

// WriteHash feeds `h` so that values equal under `Equal` hash equal: every
// member of a cohort (`1.0`, `1.00`, `100E-2`) and both zeros hash alike. Every
// NaN, whatever its sign, payload or signaling bit, hashes alike, so the hash is
// a pure function of the value; a NaN still never compares equal under `Equal`.
//
// The hash is over the canonical key (WrapperLayer.md Section 4.2), never over
// the stored words.
func (d Decimal128) WriteHash(h *maphash.Hash) {
	// The bytes are a fixed 24-byte layout of the canonical key: the stripped
	// coefficient (16 bytes, little-endian), its exponent (4 bytes), and one tag
	// byte for the kind and the sign; the rest is zero. To hash `d` alone use
	// `maphash.Hash` with a seed, then `Sum64`.
	k := d128_hashKey(d.core)
	var b [24]byte
	binary.LittleEndian.PutUint64(b[0:], uint64(k.coeffDw0))
	binary.LittleEndian.PutUint64(b[8:], uint64(k.coeffDw1))
	binary.LittleEndian.PutUint32(b[16:], uint32(int32(k.exp)))
	b[20] = byte(k.tag)
	h.Write(b[:])
}

// Less reports whether `d < other` under IEEE rules (false if either is NaN).
func (d Decimal128) Less(other Decimal128) bool {
	return d128_isLess(d.core, other.core)
}
