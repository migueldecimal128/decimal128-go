// decimal128 to-string formatting. `d128_format` is the boundary entry. Its style codes
// are the canonical package-boundary values, consistent with the int-only Core
// boundary: FORMAT_AUTO, the GDAS to-scientific form (plain when the exponent is <= 0
// and the adjusted exponent is >= -6, scientific otherwise); FORMAT_EXPONENTIAL;
// FORMAT_ENGINEERING; FORMAT_COEFFICIENT_QEXP, the raw coefficient and qExp; and
// FORMAT_INTEL_LIBBID, the text of Intel libbid's bid128_to_string.
//
// In Go: renders directly into a heap-allocated string. `d128_formatInto` writes the
// same bytes into a caller-supplied buffer of at least 64 bytes.

package decimal128

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

// Format-style selector codes for d128_format.
const (
	const_FORMAT_AUTO             = 0 // GDAS auto: plain within [-6,0], scientific otherwise
	const_FORMAT_EXPONENTIAL      = 1 // always exponential
	const_FORMAT_ENGINEERING      = 2 // scientific, exponent a multiple of 3
	const_FORMAT_COEFFICIENT_QEXP = 3 // raw coefficient × 10^qExp
	const_FORMAT_INTEL_LIBBID     = 4 // bid128_to_string's text: +123E-2, +Inf, +NaN, +SNaN
)

func withStringBuffer(length int, f func(p unsafe.Pointer)) string {
	buf := make([]byte, length)
	if length > 0 {
		f(unsafe.Pointer(&buf[0]))
	}
	return unsafe.String(unsafe.SliceData(buf), length)
}

// d128_format renders `x` as text in `formatStyle`, one of the `FORMAT_*` styles.
func d128_format(x d128, formatStyle int) string {
	if (formatStyle == const_FORMAT_AUTO || formatStyle == const_FORMAT_ENGINEERING) && d128_isFIN(x) {
		c := d128_u128(x)
		if c.dw1 == 0 {
			qExp := d128_qExp(x)
			if qExp == 0 {
				return toIntegerString64(d128_signFlag(x), uint64(c.dw0))
			}
			n := digitLen_int_128(c.dw0, 0)
			eExp := qExp
			if n != 0 {
				eExp = qExp + n - 1
			}
			if qExp < 0 && eExp >= const_MIN_PLAIN_EXPONENT {
				return toDecimalPointString64(d128_signFlag(x), uint64(c.dw0), n, -qExp)
			}
		}
	}
	return d128ToString(x, formatStyle)
}

// ---- 64-bit coefficient fast path ----
//
// Plain output (an integer, or digits with a decimal point and no exponent) of a finite
// value whose coefficient fits in 64 bits (at most 20 digits). The coefficient becomes
// up to three 8-digit lanes held in registers: l0 (top, at most 4 digits), l1, l2 (low
// 8 digits), read as a 24-character, zero-padded digit string. A lane is one uint64
// whose bytes are ASCII digits, first digit in the low byte. Any 8-character window of
// the digit string is a funnel shift across two lanes, so nothing is read back from
// memory. Each window is written with one 8-byte little-endian store, which may write
// up to 7 bytes past the characters it owns; a later store covers them. The buffer is
// allocated 7 bytes longer than the string, so the last store stays inside it.

const (
	const_LANE_DIGIT_ZEROS      uint64 = 0x3030303030303030
	const_LANE_ZERO_POINT_ZEROS uint64 = 0x3030303030302E30 // "0.000000"
	const_LANE_SPILL                   = 7
)

// v < 1e8 -> its 8 decimal digits as one lane. Splits by 1e4 (multiply-high), then
// divides every packed group by 100 and by 10 at once (multiply-shift-mask).
func render8Lane(v uint64) uint64 {
	hi, _ := bits.Mul64(v, uint64(const_M_U64_DIV_1E4))
	hi >>= const_S_U64_DIV_1E4_HI
	x := hi | ((v - hi*10000) << 32)
	y := ((x * 10486) >> 20) & 0x0000007F0000007F
	x = y | ((x - y*100) << 16)
	z := ((x * 103) >> 10) & 0x000F000F000F000F
	return (z | ((x - z*10) << 8)) | const_LANE_DIGIT_ZEROS
}

// Builds only the lanes `u` needs: one below 1e8, two below 1e16, else three.
func u64ToLanes(u uint64) (uint64, uint64, uint64) {
	if u < uint64(const_DIVISOR_1E8) {
		return 0, 0, render8Lane(u)
	}
	q1 := uint64(umulHi_64_64x64(int64(u), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
	l2 := render8Lane(u - q1*uint64(const_DIVISOR_1E8))
	if q1 < uint64(const_DIVISOR_1E8) {
		return 0, render8Lane(q1), l2
	}
	q2 := uint64(umulHi_64_64x64(int64(q1), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
	return render8Lane(q2), render8Lane(q1 - q2*uint64(const_DIVISOR_1E8)), l2
}

// The 8 characters starting at position p (0..23) of the 24-character digit string.
func laneWindow(l0, l1, l2 uint64, p int) uint64 {
	k := p >> 3
	r := uint(p&7) << 3
	a := l2
	b := uint64(0)
	if k == 0 {
		a = l0
		b = l1
	} else if k == 1 {
		a = l1
		b = l2
	}
	return (a >> r) | ((b << ((56 - r) & 63)) << 8)
}

// Writes the 8 bytes of `lane` to p[off..off+7], low byte first, on any host byte order.
func storeLane(p unsafe.Pointer, off int, lane uint64) {
	binary.LittleEndian.PutUint64((*[8]byte)(unsafe.Pointer(uintptr(p) + uintptr(off)))[:], lane)
}

// Integer output of coefficient u.
func toIntegerString64(sign bool, u uint64) string {
	signBit := boolToInt64(sign)
	if u < uint64(const_SMALL_INTEGER_MAXX) {
		raw := (signBit << const_SMALL_INTEGER_MAXX_POW2) + int64(u)
		return const_SMALL_INTEGER_STRINGS[int(raw&int64(const_SMALL_INTEGER_BCE))]
	}
	s := int(signBit)
	n := digitLen_int_128(int64(u), 0)
	l0, l1, l2 := u64ToLanes(u)
	totalLen := s + n
	buf := make([]byte, totalLen+const_LANE_SPILL)
	ascii := unsafe.Pointer(unsafe.SliceData(buf))
	writeByte(ascii, 0, ascii_minus)
	p := 24 - n
	for j := 0; j < n; j += 8 {
		storeLane(ascii, s+j, laneWindow(l0, l1, l2, p+j))
	}
	return unsafe.String((*byte)(ascii), totalLen)
}

// Decimal-point output of an n-digit coefficient u with f digits after the point
// (f - n <= 5; f <= 6 when n is 0).
func toDecimalPointString64(sign bool, u uint64, n int, f int) string {
	s := int(boolToInt64(sign))
	l0, l1, l2 := u64ToLanes(u)
	p := 24 - n
	if n > f {
		ip := n - f
		totalLen := s + n + 1
		buf := make([]byte, totalLen+const_LANE_SPILL)
		ascii := unsafe.Pointer(unsafe.SliceData(buf))
		writeByte(ascii, 0, ascii_minus)
		for j := 0; j < ip; j += 8 {
			storeLane(ascii, s+j, laneWindow(l0, l1, l2, p+j))
		}
		writeByte(ascii, s+ip, ascii_dot)
		at := s + ip + 1
		for j := 0; j < f; j += 8 {
			storeLane(ascii, at+j, laneWindow(l0, l1, l2, p+ip+j))
		}
		return unsafe.String((*byte)(ascii), totalLen)
	}
	// "0." then f - n zeros, then the n digits: one prefix word, digits stored over its tail.
	totalLen := s + 2 + f
	buf := make([]byte, totalLen+const_LANE_SPILL)
	ascii := unsafe.Pointer(unsafe.SliceData(buf))
	writeByte(ascii, 0, ascii_minus)
	storeLane(ascii, s, const_LANE_ZERO_POINT_ZEROS)
	at := s + 2 + (f - n)
	for j := 0; j < n; j += 8 {
		storeLane(ascii, at+j, laneWindow(l0, l1, l2, p+j))
	}
	return unsafe.String((*byte)(ascii), totalLen)
}

func d128ToString(x d128, formatStyle int) string {
	if d128_isFIN(x) {
		return toFiniteString(d128_signFlag(x), d128_qExp(x), d128_u128(x), formatStyle)
	} else if formatStyle == const_FORMAT_INTEL_LIBBID {
		return toIntelLibbidNonFinite(x)
	}
	return toNonFiniteString(x)
}

// [Inf+, Inf-, NaN+, NaN-, sNaN+, sNaN-]
var const_SPECIAL_VALUE_STRINGS = []string{"Infinity", "-Infinity", "NaN", "-NaN", "sNaN", "-sNaN"}

// FORMAT_INTEL_LIBBID's non-finite values: a sign always, and no payload.
var const_INTEL_LIBBID_SPECIAL_STRINGS = []string{"+Inf", "-Inf", "+NaN", "-NaN", "+SNaN", "-SNaN"}

func toNonFiniteString(x d128) string {
	signBit := d128_signBit(x)
	if d128_isINF(x) {
		return const_SPECIAL_VALUE_STRINGS[signBit]
	}
	snanBit := 0
	if !d128_isNotSNAN(x) {
		snanBit = 1
	}
	nanIndex := 2 + (snanBit << 1)
	nanStr := const_SPECIAL_VALUE_STRINGS[nanIndex+signBit]
	nanPayload := d128_nanPayload(x)
	if isZero_bool_128(nanPayload.dw0, nanPayload.dw1) {
		return nanStr
	}

	nanPrefLen := 3
	if snanBit == 1 {
		nanPrefLen = 4
	}
	prefLen := int(signBit) + nanPrefLen
	digitLen := digitLen_int_128(nanPayload.dw0, nanPayload.dw1)
	totalLen := prefLen + digitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if signBit == 1 {
			writeByte(ascii, 0, ascii_minus)
		}
		i := int(signBit)
		if snanBit == 1 {
			writeByte(ascii, i, ascii_s)
			i += 1
		}
		writeByte(ascii, i, ascii_N)
		i += 1
		writeByte(ascii, i, ascii_a)
		i += 1
		writeByte(ascii, i, ascii_N)
		i += 1
		u128ToASCII(digitLen, nanPayload, ascii, i)
	})
}

func toFiniteString(sign bool, qExp int, coeff u128, formatStyle int) string {
	digitLen := digitLen_int_128(coeff.dw0, coeff.dw1)
	eExp := qExp
	if digitLen != 0 {
		eExp = qExp + digitLen - 1
	}
	if formatStyle == const_FORMAT_COEFFICIENT_QEXP {
		return toCoefficientQExpString(sign, qExp, coeff, digitLen)
	}
	if formatStyle == const_FORMAT_INTEL_LIBBID {
		return toIntelLibbidString(sign, qExp, coeff, digitLen)
	}
	if formatStyle != const_FORMAT_EXPONENTIAL {
		if qExp == 0 {
			return toIntegerString(sign, coeff)
		}
		if qExp < 0 && eExp >= const_MIN_PLAIN_EXPONENT {
			return toDecimalPointString(sign, qExp, coeff, digitLen)
		}
		if formatStyle == const_FORMAT_ENGINEERING {
			return toEngineeringString(sign, eExp, coeff, digitLen)
		}
	}
	return toExponentialString(sign, eExp, coeff, digitLen)
}

const const_MIN_PLAIN_EXPONENT = -6

var const_SMALL_INTEGER_STRINGS = []string{
	"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15",
	"-0", "-1", "-2", "-3", "-4", "-5", "-6", "-7", "-8", "-9", "-10", "-11", "-12", "-13", "-14", "-15",
}

const (
	const_SMALL_INTEGER_MAXX_POW2       = 4
	const_SMALL_INTEGER_MAXX      int64 = 1 << const_SMALL_INTEGER_MAXX_POW2
	const_SMALL_INTEGER_BCE             = (1 << (const_SMALL_INTEGER_MAXX_POW2 + 1)) - 1
)

func toIntegerString(sign bool, coeff u128) string {
	signBit := boolToInt64(sign)
	if cmp_int_128x128(coeff.dw0, coeff.dw1, const_SMALL_INTEGER_MAXX, 0) < 0 {
		raw := (signBit << const_SMALL_INTEGER_MAXX_POW2) + coeff.dw0
		i := int(raw & int64(const_SMALL_INTEGER_BCE))
		return const_SMALL_INTEGER_STRINGS[i]
	}
	digitLen := digitLen_int_128(coeff.dw0, coeff.dw1)
	signLen := int(signBit)
	totalLen := signLen + digitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		u128ToASCII(digitLen, coeff, ascii, signLen)
	})
}

func toDecimalPointString(sign bool, qExp int, coeff u128, digitLen int) string {
	digitsRightOfDecimal := -qExp
	leadingZeroCount := max(1+digitsRightOfDecimal-digitLen, 0)
	signLen := 0
	if sign {
		signLen = 1
	}
	totalLen := signLen + leadingZeroCount + 1 + digitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		if leadingZeroCount > 0 {
			writeByte(ascii, signLen, ascii_0)
			writeByte(ascii, signLen+1, ascii_dot)
			idx := signLen + 2
			for idx < signLen+leadingZeroCount+1 {
				writeByte(ascii, idx, ascii_0)
				idx += 1
			}
			u128ToASCII(digitLen, coeff, ascii, signLen+leadingZeroCount+1)
			return
		}

		// leadingZeroCount == 0
		u128ToASCII(digitLen, coeff, ascii, signLen)
		iDot := totalLen - digitsRightOfDecimal - 1
		i := totalLen - 1
		for i > iDot {
			writeByte(ascii, i, readByte(ascii, i-1))
			i -= 1
		}
		writeByte(ascii, iDot, ascii_dot)
	})
}

func toExponentialString(sign bool, eExp int, coeff u128, digitLen int) string {
	eExpMask := eExp >> 31
	eExpAbs := (eExp ^ eExpMask) - eExpMask
	signLen := 0
	if sign {
		signLen = 1
	}
	decimalPointLen := 0
	if digitLen > 1 {
		decimalPointLen = 1
	}
	printedDigitLen := max(digitLen, 1)
	expSignByte := ascii_plus
	if eExp < 0 {
		expSignByte = ascii_minus
	}
	expDigitLen := max(digitLen_int_32(eExpAbs), 1)
	totalLen := signLen + decimalPointLen + printedDigitLen + 1 + 1 + expDigitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		u128ToASCII(printedDigitLen, coeff, ascii, signLen+decimalPointLen)
		if decimalPointLen > 0 {
			writeByte(ascii, signLen, readByte(ascii, signLen+1))
			writeByte(ascii, signLen+1, ascii_dot)
		}
		iE := signLen + decimalPointLen + printedDigitLen
		writeByte(ascii, iE, ascii_E)
		writeByte(ascii, iE+1, expSignByte)
		renderTailDigitsBeforeIndex(expDigitLen, int64(eExpAbs), ascii, totalLen)
	})
}

func toEngineeringString(sign bool, eExp int, coeff u128, digitLen int) string {
	signLen := 0
	if sign {
		signLen = 1
	}
	isZero := digitLen == 0
	zerExpAdjustment := 0
	fnzExpAdjustment := 0
	if isZero {
		zerExpAdjustment = (3 - ((eExp%3)+3)%3) % 3
	} else {
		if eExp >= 0 {
			fnzExpAdjustment = eExp % 3
		} else {
			fnzExpAdjustment = ((eExp % 3) + 3) % 3
		}
	}
	adjustedExp := eExp + zerExpAdjustment - fnzExpAdjustment

	adjustedExpMask := adjustedExp >> 63
	adjustedExpAbs := (adjustedExp ^ adjustedExpMask) - adjustedExpMask
	expSign := ascii_plus
	if adjustedExp < 0 {
		expSign = ascii_minus
	}
	expDigitLen := max(digitLen_int_32(adjustedExpAbs), 1)

	var i int
	if isZero {
		zeroTail := 0
		if zerExpAdjustment != 0 {
			zeroTail = 1 + zerExpAdjustment
		}
		i = signLen + 1 + zeroTail
	} else {
		leftOfRadixPointCount := 1 + fnzExpAdjustment
		decimalPointLen := 0
		if digitLen > leftOfRadixPointCount {
			decimalPointLen = 1
		}
		expAlignZeroCount := min(max(0, 1+fnzExpAdjustment-digitLen), 2)
		i = signLen + decimalPointLen + digitLen + expAlignZeroCount
	}

	expTail := 0
	if adjustedExp != 0 {
		expTail = 1 + 1 + expDigitLen
	}
	totalLen := i + expTail

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		if isZero {
			writeByte(ascii, signLen, ascii_0)
			if zerExpAdjustment > 0 {
				writeByte(ascii, signLen+1, ascii_dot)
				writeByte(ascii, signLen+2, ascii_0)
				if zerExpAdjustment > 1 {
					writeByte(ascii, signLen+3, ascii_0)
				}
			}
		} else {
			leftOfRadixPointCount := 1 + fnzExpAdjustment
			decimalPointLen := 0
			if digitLen > leftOfRadixPointCount {
				decimalPointLen = 1
			}
			expAlignZeroCount := min(max(0, 1+fnzExpAdjustment-digitLen), 2)
			u128ToASCII(digitLen, coeff, ascii, signLen+decimalPointLen)

			if expAlignZeroCount >= 1 {
				startZeroIdx := signLen + decimalPointLen + digitLen
				if expAlignZeroCount > 1 {
					writeByte(ascii, startZeroIdx, ascii_0)
					writeByte(ascii, startZeroIdx+1, ascii_0)
				} else {
					writeByte(ascii, startZeroIdx, ascii_0)
				}
			} else if digitLen > leftOfRadixPointCount {
				j := 0
				for j < leftOfRadixPointCount {
					writeByte(ascii, signLen+j, readByte(ascii, signLen+j+1))
					j += 1
				}
				writeByte(ascii, signLen+leftOfRadixPointCount, ascii_dot)
			}
		}

		if adjustedExp != 0 {
			writeByte(ascii, i, ascii_E)
			writeByte(ascii, i+1, expSign)
			uIntToASCII(expDigitLen, adjustedExpAbs, ascii, i+2)
		}
	})
}

func toCoefficientQExpString(sign bool, qExp int, coeff u128, digitLen int) string {
	signLen := 0
	if sign {
		signLen = 1
	}
	qExpAbs := qExp
	if qExpAbs < 0 {
		qExpAbs = -qExpAbs
	}
	printedDigitLen := max(digitLen, 1)
	expSignByte := ascii_plus
	if qExp < 0 {
		expSignByte = ascii_minus
	}
	expDigitLen := max(digitLen_int_32(qExpAbs), 1)
	totalLen := signLen + printedDigitLen + 1 + 1 + expDigitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		u128ToASCII(printedDigitLen, coeff, ascii, signLen)
		i := signLen + printedDigitLen
		writeByte(ascii, i, ascii_E)
		writeByte(ascii, i+1, expSignByte)
		u64ToASCII(expDigitLen, int64(qExpAbs), ascii, i+2)
	})
}

// FORMAT_INTEL_LIBBID, the text of Intel libbid's bid128_to_string: the coefficient and
// qExp form with a sign always, + or -.
func toIntelLibbidString(sign bool, qExp int, coeff u128, digitLen int) string {
	signText := "+"
	if sign {
		signText = "-"
	}
	return signText + toCoefficientQExpString(false, qExp, coeff, digitLen)
}

// FORMAT_INTEL_LIBBID's infinities and NaNs: +Inf, -Inf, +NaN, -NaN, +SNaN, -SNaN. A NaN's
// payload is not shown, as bid128_to_string does not show it.
func toIntelLibbidNonFinite(x d128) string {
	signBit := d128_signBit(x)
	index := 4
	if d128_isINF(x) {
		index = 0
	} else if d128_isNotSNAN(x) {
		index = 2
	}
	return const_INTEL_LIBBID_SPECIAL_STRINGS[index+signBit]
}

// ---- caller-buffer entry ----

// d128_formatInto writes the text of `x` in `formatStyle` (one of the `FORMAT_*` styles)
// into `out` as ASCII bytes and returns how many it wrote; the bytes are those of
// `d128_format`. `out` needs 64 bytes of room (`len(out) >= 64`); bytes past the returned
// length, inside those 64, may be overwritten with scratch. No terminator is written.
//
// The routing is `d128_format`'s: plain output of a 64-bit coefficient is written straight
// into `out` by the lane writers below, small integers included; everything else copies
// the bytes of `d128_format`'s string. The routing and the writers are deliberate twins of
// `d128_format`'s rather than shared with it: sharing them measurably slowed the string
// entry. A change to the text layout must be made in both.
func d128_formatInto(x d128, formatStyle int, out []byte) int {
	_ = out[const_FORMAT_INTO_ROOM-1]
	if (formatStyle == const_FORMAT_AUTO || formatStyle == const_FORMAT_ENGINEERING) && d128_isFIN(x) {
		c := d128_u128(x)
		if c.dw1 == 0 {
			qExp := d128_qExp(x)
			if qExp == 0 {
				return intoIntegerString64(out, d128_signFlag(x), uint64(c.dw0))
			}
			n := digitLen_int_128(c.dw0, 0)
			eExp := qExp
			if n != 0 {
				eExp = qExp + n - 1
			}
			if qExp < 0 && eExp >= const_MIN_PLAIN_EXPONENT {
				return intoDecimalPointString64(out, d128_signFlag(x), uint64(c.dw0), n, -qExp)
			}
		}
	}
	return copy(out, d128ToString(x, formatStyle))
}

// Room `d128_formatInto` needs in its destination.
const const_FORMAT_INTO_ROOM = 64

// `d128_formatInto`'s twin of toIntegerString64: writes the integer text of coefficient u
// into out (64 bytes of room) and returns its length.
func intoIntegerString64(out []byte, sign bool, u uint64) int {
	ascii := unsafe.Pointer(unsafe.SliceData(out))
	s := int(boolToInt64(sign))
	n := digitLen_int_128(int64(u), 0)
	if n == 0 {
		n = 1
	}
	l0, l1, l2 := u64ToLanes(u)
	writeByte(ascii, 0, ascii_minus)
	p := 24 - n
	for j := 0; j < n; j += 8 {
		storeLane(ascii, s+j, laneWindow(l0, l1, l2, p+j))
	}
	return s + n
}

// `d128_formatInto`'s twin of toDecimalPointString64: writes the decimal-point text of the
// n-digit coefficient u with f digits after the point into out (64 bytes of room) and
// returns its length.
func intoDecimalPointString64(out []byte, sign bool, u uint64, n int, f int) int {
	ascii := unsafe.Pointer(unsafe.SliceData(out))
	s := int(boolToInt64(sign))
	l0, l1, l2 := u64ToLanes(u)
	p := 24 - n
	writeByte(ascii, 0, ascii_minus)
	if n > f {
		ip := n - f
		for j := 0; j < ip; j += 8 {
			storeLane(ascii, s+j, laneWindow(l0, l1, l2, p+j))
		}
		writeByte(ascii, s+ip, ascii_dot)
		at := s + ip + 1
		for j := 0; j < f; j += 8 {
			storeLane(ascii, at+j, laneWindow(l0, l1, l2, p+ip+j))
		}
		return s + n + 1
	}
	// "0." then f - n zeros, then the n digits: one prefix word, digits stored over its tail.
	storeLane(ascii, s, const_LANE_ZERO_POINT_ZEROS)
	at := s + 2 + (f - n)
	for j := 0; j < n; j += 8 {
		storeLane(ascii, at+j, laneWindow(l0, l1, l2, p+j))
	}
	return s + 2 + f
}
