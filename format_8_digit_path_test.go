// SPDX-FileCopyrightText: 2026 MiguelDecimal128
// SPDX-License-Identifier: MIT

package decimal128

import "testing"

// The 8-digit path (a coefficient below 10^8, qExp -6 to 0) against the general writer
// stringifyDecimalFull: every coefficient below 200,000 and the edges of each power of ten
// to 10^9, every qExp from -8 to 1, both signs, the auto and engineering styles, through
// d128_format, Append, and d128_formatInto at two offsets of a larger buffer.
func TestFormat8DigitPathMatchesGeneralWriter(t *testing.T) {
	coeffs := make([]int64, 0, 200_000+64)
	for c := int64(0); c < 200_000; c++ {
		coeffs = append(coeffs, c)
	}
	for p := int64(1_000_000); p <= 1_000_000_000; p *= 10 {
		for d := int64(-3); d <= 3; d++ {
			coeffs = append(coeffs, p+d)
		}
	}
	var buf [const_FORMAT_INTO_ROOM + 3]byte
	for _, style := range []int{const_FORMAT_AUTO, const_FORMAT_ENGINEERING} {
		for qExp := -8; qExp <= 1; qExp++ {
			for _, c := range coeffs {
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
				}
			}
		}
	}
}
