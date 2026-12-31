// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

package decimal128

import "testing"

// The 8-digit path of d128_format and d128_formatInto (a coefficient below 10^8, qExp
// from -6 to 0, auto and engineering styles) against the general writer
// (stringifyDecimalFull), text and length.

// format8DigitPathCompare compares d128_format, Append, and d128_formatInto (at two
// offsets of a larger buffer) with stringifyDecimalFull for each coefficient, at every
// qExp from -7 to 1 (the range and one past each end), both signs, auto and engineering;
// it returns the number of values checked.
func format8DigitPathCompare(t *testing.T, coefficients []int64) int {
	var buf [const_FORMAT_INTO_ROOM + 3]byte
	checked := 0
	for _, style := range []int{const_FORMAT_AUTO, const_FORMAT_ENGINEERING} {
		for qExp := -7; qExp <= 1; qExp++ {
			for _, c := range coefficients {
				for _, neg := range []bool{false, true} {
					x := d128_negateIf(d128_fromInt64QExp_ctxnull(c, qExp, nil), neg)
					want := stringifyDecimalFull(x, style)
					if got := d128_format(x, style); got != want {
						t.Fatalf("d128_format(%dE%d, neg %v, style %d) = %q, want %q", c, qExp, neg, style, got, want)
					}
					app := make([]byte, 2, const_FORMAT_INTO_ROOM+2)
					if got := (Decimal128{x}).Append(app, Style(style)); string(got[2:]) != want {
						t.Fatalf("Append(%dE%d, neg %v, style %d) = %q, want %q", c, qExp, neg, style, got[2:], want)
					}
					for _, at := range []int{0, 3} {
						for i := range buf {
							buf[i] = 'x'
						}
						n := d128_formatInto(buf[at:], x, style)
						if string(buf[at:at+n]) != want {
							t.Fatalf("d128_formatInto(%dE%d, neg %v, style %d) at %d = %q, want %q", c, qExp, neg, style, at, buf[at:at+n], want)
						}
						for i := 0; i < at; i++ {
							if buf[i] != 'x' {
								t.Fatalf("d128_formatInto(%dE%d) at %d wrote before out", c, qExp, at)
							}
						}
					}
					checked++
				}
			}
		}
	}
	return checked
}

func TestFormat8DigitPathEveryCoefficientBelow200000(t *testing.T) {
	coefficients := make([]int64, 200_000)
	for i := range coefficients {
		coefficients[i] = int64(i)
	}
	if checked := format8DigitPathCompare(t, coefficients); checked != 200_000*9*2*2 {
		t.Fatalf("checked %d values, want %d", checked, 200_000*9*2*2)
	}
}

// The edges of each power of ten to 10^9, and pseudo-random coefficients below 10^8.
func TestFormat8DigitPathPowerOfTenEdgesAndRandomCoefficients(t *testing.T) {
	coefficients := make([]int64, 0, 10*7+100_000)
	p := int64(1)
	for k := 0; k <= 9; k++ {
		for d := int64(-3); d <= 3; d++ {
			if p+d >= 0 {
				coefficients = append(coefficients, p+d)
			}
		}
		p *= 10
	}
	r := uint64(0x9E3779B97F4A7C15)
	for i := 0; i < 100_000; i++ {
		r ^= r << 13
		r ^= r >> 7
		r ^= r << 17
		coefficients = append(coefficients, int64(r%100_000_000))
	}
	format8DigitPathCompare(t, coefficients)
}
