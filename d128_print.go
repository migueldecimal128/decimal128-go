// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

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

// withExponentBuffer is withStringBuffer for the forms that end with an exponent: the
// buffer has 3 bytes past the string for renderExponentDigits's store.
func withExponentBuffer(length int, f func(p unsafe.Pointer)) string {
	buf := make([]byte, length+3)
	f(unsafe.Pointer(&buf[0]))
	return unsafe.String(unsafe.SliceData(buf), length)
}

// ---- 8-digit path: coefficient below 10^8, qExp from -6 to 0 ----
//
// Every style d128_format takes it for writes these values in plain notation: the
// digits, with a point inside them or after "0." and zeros. The layout is go-decimal's
// putShort128, and no branch depends on the value. ascii8Digits gives all eight digits as
// ASCII digits, zeros on the left, the last in the top byte. Two overlapping 8-byte stores
// write the result. The first, at out + s, is the shown digits, contiguous: the lane
// shifted down past the digits not shown. The second, at the point's place, is the point
// followed by the f digits after it (the lane's top f bytes), and writes those digits
// again one byte to the right. With f = 0 the point lands just past the result. The sign,
// at out[0], only moves where the stores land. The bytes past the result are scratch
// inside the room the entry already has: the 64 bytes of d128_formatInto's out (the
// furthest is out[16]), or the string entry's own 16-byte buffer, where with f = 0 the
// second store repeats the first instead (both select, no branch), so that the furthest
// is out[15]. The masks on the shift counts change no value.
//
// This replaced building the result in one register (the digits after the point moved up
// a byte by masks, the point ORed in, and a byte store for the last digit when the point
// pushed it off the word), 3.60 -> 3.37 ns into a buffer on the 8-digit rows; that had
// replaced exact-length stores with a scratch array, 5.0 -> 3.6 ns into a buffer,
// 10.1 -> 9.2 ns for a string (M3 Pro).
//
// Go has no tail calls and sets up a function's frame at its entry, so the shape differs
// by entry. d128_format, whose 8-digit path allocates and so has a frame anyway, keeps the
// other paths in the same frame after it, with no call (an out-of-line call there cost the
// values past the 8-digit path a second frame). The caller-buffer entry has a leaf,
// renderDecimal8Digits, with no frame or stack check; Decimal128.Append routes to it or to
// renderDecimalGeneral itself, so each path is one call from Append. The writer is written
// out in both, as Go inlines neither a function this size nor its halves; the string entry
// allocates its buffer between the layout and the stores. A change to one copy must be
// made in the other.

const const_U64_1E8 uint64 = 100_000_000 // 10^8

// Writes the 4 bytes of `w` to p[off..off+3], low byte first, on any host byte order.
func storeFour(p unsafe.Pointer, off uint, w uint32) {
	binary.LittleEndian.PutUint32((*[4]byte)(unsafe.Add(p, off))[:], w)
}

// d128_format renders `x` as text in `formatStyle`, one of the `FORMAT_*` styles: the
// 8-digit path first, then the other paths in the same frame.
func d128_format(x d128, formatStyle int) string {
	if eightDigitRange(x, formatStyle) {
		qExp := d128_qExp(x)
		c := uint64(x.ubdLo64)
		s := uint(boolToInt64(d128_signFlag(x)))
		if qExp == 0 && c < uint64(const_SMALL_INTEGER_MAXX) {
			// The string entry returns the small integers' shared strings, as before.
			return const_SMALL_INTEGER_STRINGS[(s<<const_SMALL_INTEGER_MAXX_POW2|uint(c))&const_SMALL_INTEGER_BCE]
		}
		// 8-digit path, layout: c < 10^8 with f = -qExp (0..6) digits after the point.
		f := uint(-qExp)
		w := ascii8Digits(c)
		c1 := c | 1
		t := uint(64-bits.LeadingZeros64(c1)) * 1233 >> 12
		n := t
		if c1 >= uint64(pow10_128_dw0(int(t))) {
			n++ // digits, 1 for zero
		}
		// Digits shown: the significant ones, and zeros up to the units place when
		// the point is to the left of them (0.05, 0.00).
		shown := max(n, f+1)
		dot := (f + 7) >> 3 // points in the output: 1 if f is not zero
		total := shown + dot
		// Digits: the shown ones, contiguous, from the bottom byte. Point: the point,
		// then the f digits after it (the lane's top f bytes), stored over the digits
		// from the point's place on. With f = 0 the point lands just past the result.
		// The point word is a rotate, not a shift and an OR: Go splits the store of a
		// word whose bottom byte it knows into four stores.
		digits := w >> ((8 * (8 - shown)) & 63)
		point := bits.RotateLeft64(w>>((8*(8-f))&63)|uint64(ascii_dot)<<56, 8)
		before := shown - f

		// 8-digit path, stores, into a 16-byte buffer; the string is its first
		// s + total bytes. With f = 0 the second store repeats the digits at out + s, so
		// that no store reaches out[16]: a 24-byte buffer measured up to 0.2 ns slower
		// on the 8-digit rows, and an exact-length one (9 to 17 bytes) up to 3.3 ns
		// slower on mixed lengths.
		pointAt := s + before
		if f == 0 {
			point, pointAt = digits, s
		}
		buf := make([]byte, 16)
		out := unsafe.Pointer(unsafe.SliceData(buf))
		*(*byte)(out) = ascii_minus // overwritten by the first digit unless the sign is set
		storeLane(out, int(s), digits)
		storeLane(out, int(pointAt), point)
		return unsafe.String((*byte)(out), s+total)
	}
	if sixteenDigitIntegerRange(x, formatStyle) {
		// 16-digit integer path, into a 24-byte buffer; the string is its first
		// s + nh + 8 bytes. One size for every result: an exact-length buffer (9 to 17
		// bytes, three size classes) was slower on mixed lengths.
		s := uint(boolToInt64(d128_signFlag(x)))
		c := uint64(x.ubdLo64)
		hi := uint64(umulHi_64_64x64(int64(c), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
		lo := c - hi*const_U64_1E8
		t := uint(64-bits.LeadingZeros64(hi)) * 1233 >> 12
		nh := t // hi's digits, 1 to 8
		if hi >= uint64(pow10_128_dw0(int(t))) {
			nh++
		}
		buf := make([]byte, 24)
		out := unsafe.Pointer(unsafe.SliceData(buf))
		*(*byte)(out) = ascii_minus // overwritten by the first digit unless the sign is set
		storeLane(out, int(s), ascii8Digits(hi)>>((8*(8-nh))&63))
		storeLane(out, int(s+nh), ascii8Digits(lo))
		return unsafe.String((*byte)(out), s+nh+8)
	}
	if (formatStyle == const_FORMAT_AUTO || formatStyle == const_FORMAT_ENGINEERING) && d128_isFinite(x) {
		c := d128_u128(x)
		if c.dw1 == 0 {
			qExp := d128_qExp(x)
			if qExp == 0 {
				return stringifyIntegerU64(d128_signFlag(x), uint64(c.dw0))
			}
			n := digitLen_int_128(c.dw0, 0)
			eExp := qExp
			if n != 0 {
				eExp = qExp + n - 1
			}
			if qExp < 0 && eExp >= const_MIN_PLAIN_EXPONENT {
				return stringifyDecimalU64(d128_signFlag(x), uint64(c.dw0), n, -qExp)
			}
		}
	}
	return stringifyDecimalFull(x, formatStyle)
}

// ---- 16-digit integer path: coefficient from 10^8 to below 10^16, qExp 0 ----
//
// Every style d128_format takes it for writes these integers in plain notation. The
// coefficient splits into hi = c / 10^8 (1 to 8 digits, by multiply-high) and lo, its
// last eight digits; ascii8Digits gives each as one lane of eight ASCII digits. The hi
// lane, shifted down past its leading zeros, is stored at out + s; the lo lane, always
// eight digits, is stored right after hi's digits, over the zero bytes the first store
// left past them. Two 8-byte stores; no branch depends on the value. No byte is written
// past the result, the last at most out[16], inside the string entry's 24-byte buffer
// and d128_formatInto's 64 bytes. Both entries take it right after the 8-digit path's
// test fails; the caller-buffer entry's writer is the leaf renderInteger16Digits, and the
// string entry's is written out in d128_format, as Go does not inline a helper for the
// split. A change to one copy must be made in the other.

const const_U64_1E16 uint64 = 10_000_000_000_000_000 // 10^16

// sixteenDigitIntegerRange reports whether x takes the 16-digit integer path in
// formatStyle, for a caller that has already found eightDigitRange false: the auto or
// engineering style, a finite x with qExp 0 and a one-word coefficient below 10^16 (at
// least 10^8, as the 8-digit path takes the rest). Its high word, less the sign, is zero.
func sixteenDigitIntegerRange(x d128, formatStyle int) bool {
	return formatStyle|const_FORMAT_ENGINEERING == const_FORMAT_ENGINEERING &&
		x.ubdHi64&^(1<<49) == 0 && uint64(x.ubdLo64) < const_U64_1E16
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
	const_LANE_ZERO_POINT_ZEROS uint64 = 0x3030303030302E30 // "0.000000"
	const_LANE_SPILL                   = 7
)

func stringifyDecimalFull(x d128, formatStyle int) string {
	if d128_isFinite(x) {
		return toFiniteString(d128_signFlag(x), d128_qExp(x), d128_u128(x), formatStyle)
	} else if formatStyle == const_FORMAT_INTEL_LIBBID {
		return toIntelLibbidNonFinite(x)
	}
	return toNonFiniteString(x)
}

// d128_formatInto writes the text of `x` in `formatStyle` (one of the `FORMAT_*` styles)
// into `out` as ASCII bytes and returns how many it wrote; the bytes are those of
// `d128_format`. `out` needs 64 bytes of room (`len(out) >= 64`); bytes past the returned
// length, inside those 64, may be overwritten with scratch. No terminator is written.
//
// The routing is `d128_format`'s (Decimal128.Append repeats it): the 8-digit path in
// renderDecimal8Digits, the 16-digit integer path in renderInteger16Digits, then in
// renderDecimalGeneral plain output of a 64-bit coefficient written straight into `out` by
// the lane writers below, small integers included; everything else copies the bytes of
// `d128_format`'s string. The routing and the writers are deliberate twins of
// `d128_format`'s rather than shared with it: sharing them measurably slowed the string
// entry. A change to the text layout must be made in both.
func d128_formatInto(out []byte, x d128, formatStyle int) int {
	_ = out[const_FORMAT_INTO_ROOM-1]
	if eightDigitRange(x, formatStyle) {
		return renderDecimal8Digits(unsafe.Pointer(unsafe.SliceData(out)), x)
	}
	if sixteenDigitIntegerRange(x, formatStyle) {
		return renderInteger16Digits(unsafe.Pointer(unsafe.SliceData(out)), x)
	}
	return renderDecimalGeneral(out, x, formatStyle)
}

// d128_formatInto's paths past the 8-digit and 16-digit integer paths.
//
//go:noinline
func renderDecimalGeneral(out []byte, x d128, formatStyle int) int {
	if (formatStyle == const_FORMAT_AUTO || formatStyle == const_FORMAT_ENGINEERING) && d128_isFinite(x) {
		c := d128_u128(x)
		if c.dw1 == 0 {
			qExp := d128_qExp(x)
			if qExp == 0 {
				return renderIntegerU64(out, d128_signFlag(x), uint64(c.dw0))
			}
			n := digitLen_int_128(c.dw0, 0)
			eExp := qExp
			if n != 0 {
				eExp = qExp + n - 1
			}
			if qExp < 0 && eExp >= const_MIN_PLAIN_EXPONENT {
				return renderDecimalU64(out, d128_signFlag(x), uint64(c.dw0), n, -qExp)
			}
		} else {
			// A two-word coefficient (16 digits or more) in plain notation, written
			// in place.
			qExp := d128_qExp(x)
			n := digitLen_int_128(c.dw0, c.dw1)
			ascii := unsafe.Pointer(unsafe.SliceData(out))
			if qExp == 0 {
				return putIntegerText(ascii, d128_signFlag(x), c, n)
			}
			if qExp < 0 && qExp+n-1 >= const_MIN_PLAIN_EXPONENT {
				return putDecimalPointText(ascii, d128_signFlag(x), qExp, c, n)
			}
		}
	}
	return copy(out, stringifyDecimalFull(x, formatStyle))
}

// Writes the 8 bytes of `lane` to p[at..off+7], low byte first, on any host byte order.
func storeLane(buffer unsafe.Pointer, at int, lane uint64) {
	binary.LittleEndian.PutUint64((*[8]byte)(unsafe.Pointer(uintptr(buffer) + uintptr(at)))[:], lane)
}

// v < 1e8 -> its 8 decimal digits as one lane: v / 1e4 by multiply-high, then one
// ascii4DigitTable entry for each half.
func ascii8Digits(v uint64) uint64 {
	hi, _ := bits.Mul64(v, uint64(const_M_U64_DIV_1E4))
	hi >>= const_S_U64_DIV_1E4_HI
	return uint64(ascii4Digits(hi)) | uint64(ascii4Digits(v-hi*10000))<<32
}

// Builds only the lanes `u` needs: one below 1e8, two below 1e16, else three.
func u64ToLanes(u uint64) (uint64, uint64, uint64) {
	if u < const_U64_1E8 {
		return 0, 0, ascii8Digits(u)
	}
	q1 := uint64(umulHi_64_64x64(int64(u), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
	l2 := ascii8Digits(u - q1*const_U64_1E8)
	if q1 < const_U64_1E8 {
		return 0, ascii8Digits(q1), l2
	}
	q2 := uint64(umulHi_64_64x64(int64(q1), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
	return ascii8Digits(q2), ascii8Digits(q1 - q2*const_U64_1E8), l2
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

// `d128_formatInto`'s twin of stringifyIntegerU64: writes the integer text of coefficient
// u into out (64 bytes of room) and returns its length.
func renderIntegerU64(out []byte, sign bool, u uint64) int {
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

// `d128_formatInto`'s twin of stringifyDecimalU64: writes the decimal-point text of the
// n-digit coefficient u with f digits after the point into out (64 bytes of room) and
// returns its length.
func renderDecimalU64(out []byte, sign bool, u uint64, n int, f int) int {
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

// renderDecimal8Digits is d128_formatInto's 8-digit path, a leaf: it writes to p, which
// has 64 bytes of room.
func renderDecimal8Digits(p unsafe.Pointer, x d128) int {
	s := uint(boolToInt64(d128_signFlag(x)))
	c := uint64(x.ubdLo64)
	qExp := d128_qExp(x)
	f := uint(-qExp)
	w := ascii8Digits(c)
	c1 := c | 1
	t := uint(64-bits.LeadingZeros64(c1)) * 1233 >> 12
	n := t
	if c1 >= uint64(pow10_128_dw0(int(t))) {
		n++
	}
	shown := max(n, f+1)
	dot := (f + 7) >> 3
	total := shown + dot
	digits := w >> ((8 * (8 - shown)) & 63)
	// The point word is a rotate, as in d128_format.
	point := bits.RotateLeft64(w>>((8*(8-f))&63)|uint64(ascii_dot)<<56, 8)
	before := shown - f

	*(*byte)(p) = ascii_minus
	storeLane(p, int(s), digits)
	storeLane(p, int(s+before), point)
	return int(s + total)
}

// renderInteger16Digits is d128_formatInto's 16-digit integer path, a leaf: it writes to
// p, which has 64 bytes of room.
func renderInteger16Digits(p unsafe.Pointer, x d128) int {
	s := uint(boolToInt64(d128_signFlag(x)))
	c := uint64(x.ubdLo64)
	hi := uint64(umulHi_64_64x64(int64(c), const_M_U64_DIV_1E8)) >> const_S_U64_DIV_1E8_HI
	lo := c - hi*const_U64_1E8
	t := uint(64-bits.LeadingZeros64(hi)) * 1233 >> 12
	nh := t // hi's digits, 1 to 8
	if hi >= uint64(pow10_128_dw0(int(t))) {
		nh++
	}
	*(*byte)(p) = ascii_minus // overwritten by the first digit unless the sign is set
	storeLane(p, int(s), ascii8Digits(hi)>>((8*(8-nh))&63))
	storeLane(p, int(s+nh), ascii8Digits(lo))
	return int(s + nh + 8)
}

// Integer output of coefficient u.
func stringifyIntegerU64(sign bool, u uint64) string {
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
func stringifyDecimalU64(sign bool, u uint64, n int, f int) string {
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

// [Inf+, Inf-, NaN+, NaN-, sNaN+, sNaN-]
var const_SPECIAL_VALUE_STRINGS = []string{"Infinity", "-Infinity", "NaN", "-NaN", "sNaN", "-sNaN"}

// FORMAT_INTEL_LIBBID's non-finite values: a sign always, and no payload.
var const_INTEL_LIBBID_SPECIAL_STRINGS = []string{"+Inf", "-Inf", "+NaN", "-NaN", "+SNaN", "-SNaN"}

func toNonFiniteString(x d128) string {
	signBit := d128_signBit(x)
	if d128_isInfinite(x) {
		return const_SPECIAL_VALUE_STRINGS[signBit]
	}
	snanBit := 0
	if !d128_isNotSignaling(x) {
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
		renderU128(ascii, i, digitLen, nanPayload)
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
	totalLen := int(signBit) + digitLen

	return withStringBuffer(totalLen, func(ascii unsafe.Pointer) {
		putIntegerText(ascii, sign, coeff, digitLen)
	})
}

// putIntegerText writes the integer text of the digitLen-digit coeff (16 or more) to
// ascii and returns its length.
func putIntegerText(ascii unsafe.Pointer, sign bool, coeff u128, digitLen int) int {
	signLen := int(boolToInt64(sign))
	if sign {
		writeByte(ascii, 0, ascii_minus)
	}
	renderU128(ascii, signLen, digitLen, coeff)
	return signLen + digitLen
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
		putDecimalPointText(ascii, sign, qExp, coeff, digitLen)
	})
}

// putDecimalPointText writes the decimal-point text of the digitLen-digit coeff at
// qExp < 0 to ascii and returns its length.
func putDecimalPointText(ascii unsafe.Pointer, sign bool, qExp int, coeff u128, digitLen int) int {
	digitsRightOfDecimal := -qExp
	leadingZeroCount := max(1+digitsRightOfDecimal-digitLen, 0)
	signLen := int(boolToInt64(sign))
	totalLen := signLen + leadingZeroCount + 1 + digitLen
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
		renderU128(ascii, signLen+leadingZeroCount+1, digitLen, coeff)
		return totalLen
	}

	// leadingZeroCount == 0
	renderU128(ascii, signLen, digitLen, coeff)
	iDot := totalLen - digitsRightOfDecimal - 1
	// The digits after the point move up one byte, by one overlapping copy.
	b := unsafe.Slice((*byte)(ascii), totalLen)
	copy(b[iDot+1:], b[iDot:totalLen-1])
	writeByte(ascii, iDot, ascii_dot)
	return totalLen
}

// Writes the n digits (1 to 4) of an exponent magnitude e < 10^4 to p[at..off+n-1]: one
// ascii4DigitTable entry, its leading zeros shifted out, in one 4-byte store. The store's
// last 4 - n bytes land past the digits; every caller writes the exponent last, at the end
// of the string, into a withExponentBuffer buffer, whose 3 extra bytes take them.
func renderExponentDigits(ascii unsafe.Pointer, at int, e int, n int) {
	verify("", func() bool { return e >= 0 && e < 10000 && n >= 1 && n <= 4 })
	storeFour(ascii, uint(at), ascii4Digits(uint64(e))>>((8*(4-n))&31))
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

	return withExponentBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		renderU128(ascii, signLen+decimalPointLen, printedDigitLen, coeff)
		if decimalPointLen > 0 {
			writeByte(ascii, signLen, readByte(ascii, signLen+1))
			writeByte(ascii, signLen+1, ascii_dot)
		}
		iE := signLen + decimalPointLen + printedDigitLen
		writeByte(ascii, iE, ascii_E)
		writeByte(ascii, iE+1, expSignByte)
		renderExponentDigits(ascii, totalLen-expDigitLen, eExpAbs, expDigitLen)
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

	return withExponentBuffer(totalLen, func(ascii unsafe.Pointer) {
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
			renderU128(ascii, signLen+decimalPointLen, digitLen, coeff)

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
			renderExponentDigits(ascii, i+2, adjustedExpAbs, expDigitLen)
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

	return withExponentBuffer(totalLen, func(ascii unsafe.Pointer) {
		if sign {
			writeByte(ascii, 0, ascii_minus)
		}
		renderU128(ascii, signLen, printedDigitLen, coeff)
		i := signLen + printedDigitLen
		writeByte(ascii, i, ascii_E)
		writeByte(ascii, i+1, expSignByte)
		renderExponentDigits(ascii, i+2, qExpAbs, expDigitLen)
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
	if d128_isInfinite(x) {
		index = 0
	} else if d128_isNotSignaling(x) {
		index = 2
	}
	return const_INTEL_LIBBID_SPECIAL_STRINGS[index+signBit]
}

// eightDigitRange reports whether d128_format takes the 8-digit path for x in formatStyle:
// the auto or engineering style, a coefficient below 10^8 and qExp -6 to 0. A non-finite x
// fails the qExp test (its top bits read as a qExp above 0).
func eightDigitRange(x d128, formatStyle int) bool {
	return formatStyle|const_FORMAT_ENGINEERING == const_FORMAT_ENGINEERING &&
		uint64(x.ubdHi64>>50-const_MIN_PLAIN_EXPONENT) <= -const_MIN_PLAIN_EXPONENT &&
		x.ubdHi64<<15 == 0 && uint64(x.ubdLo64) < const_U64_1E8
}

// ---- caller-buffer entry ----

// Room `d128_formatInto` needs in its destination.
const const_FORMAT_INTO_ROOM = 64
