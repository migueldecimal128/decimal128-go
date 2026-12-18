// Textual-rendering styles for Decimal128.Text.

package decimal128

// Style is a textual-rendering style for `Decimal128.Text`.
//
// The wrapper face of the core's `FORMAT_*` codes (CrossPlatformArchitecture.md
// Section 6.4, where the concept is named `FormatStyle`); the raw values mirror
// the core ordering.
type Style int

const (
	// StyleAutomatic: GDAS "to-scientific-string": plain decimal when the adjusted
	// exponent allows, scientific otherwise. This is what `String` uses.
	StyleAutomatic Style = iota
	// StyleExponential: always exponential notation.
	StyleExponential
	// StyleEngineering: GDAS "to-engineering-string": exponent constrained to a
	// multiple of 3.
	StyleEngineering
	// StyleCoefficientExponent: raw cohort form, `coefficient * 10^qExp` --
	// preserves exact internal state.
	StyleCoefficientExponent
	// StyleIntelLibbid: the text of Intel libbid's `bid128_to_string` -- the
	// coefficient and exponent form with a sign always (`+123E-2`, `-0E+0`), and
	// `+Inf`, `-Inf`, `+NaN`, `-NaN`, `+SNaN`, `-SNaN` with no NaN payload.
	StyleIntelLibbid
)

// String returns a readable name for the style.
func (s Style) String() string {
	switch s {
	case StyleAutomatic:
		return "Automatic"
	case StyleExponential:
		return "Exponential"
	case StyleEngineering:
		return "Engineering"
	case StyleCoefficientExponent:
		return "CoefficientExponent"
	case StyleIntelLibbid:
		return "IntelLibbid"
	default:
		return "Style(?)"
	}
}

// Text renders this value in the given style.
func (d Decimal128) Text(style Style) string {
	return d128_format(d.core, int(style))
}

// Append appends the text of this value in the given style to b and returns the
// extended slice, like `strconv.AppendInt`. The bytes are those of `Text(style)`.
// When b has at least 64 bytes of spare capacity the text is written straight into
// it, with no allocation; otherwise it is rendered into a local 64-byte scratch and
// appended, growing b.
func (d Decimal128) Append(b []byte, style Style) []byte {
	start := len(b)
	if cap(b)-start >= const_FORMAT_INTO_ROOM {
		n := d128_formatInto(d.core, int(style), b[start:start+const_FORMAT_INTO_ROOM])
		return b[:start+n]
	}
	var scratch [const_FORMAT_INTO_ROOM]byte
	n := d128_formatInto(d.core, int(style), scratch[:])
	return append(b, scratch[:n]...)
}
