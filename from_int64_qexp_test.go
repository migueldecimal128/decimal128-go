package decimal128

// FromInt64QExp: n * 10^qExp from a signed coefficient and a quantum exponent.
// In range it packs exactly; out of range it is ScaleB. The reference for both
// is ScaleB of the parsed integer, compared bit for bit with the same flags, in
// every rounding direction.

import (
	"math"
	"strconv"
	"testing"
)

func TestFromInt64QExpPacksInRange(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		qExp int
		want string
	}{
		{1234, -2, "12.34"},
		{-1234, -2, "-12.34"},
		{0, -2, "0.00"},
		{math.MinInt64, 0, "-9223372036854775808"},
		{math.MaxInt64, 6111, "9.223372036854775807E+6129"},
		{-1, -6176, "-1E-6176"},
	} {
		x := FromInt64QExp(tc.n, tc.qExp)
		if x.String() != tc.want || x.QuantumExponent() != tc.qExp {
			t.Errorf("FromInt64QExp(%d, %d) = %s, quantum exponent %d; want %s, %d",
				tc.n, tc.qExp, x, x.QuantumExponent(), tc.want, tc.qExp)
		}
	}
	if FromInt64QExp(0, -2).Signbit() {
		t.Error("FromInt64QExp(0, -2) is -0")
	}
}

func TestFromInt64QExpOutOfRange(t *testing.T) {
	c := NewContext()
	if x := c.FromInt64QExp(5, 6112); x.String() != "5.0E+6112" || !c.RaisedFlags().IsEmpty() {
		t.Errorf("5e6112 = %s, flags %v; want 5.0E+6112 and none", x, c.RaisedFlags())
	}
	if x := c.FromInt64QExp(1, 6200); !x.IsInf() || x.Signbit() || !c.RaisedFlags().Has(FlagOverflow|FlagInexact) {
		t.Errorf("1e6200 = %s, flags %v; want +Inf with overflow", x, c.RaisedFlags())
	}
	c.ClearFlags()
	if x := c.FromInt64QExp(15, -6177); x.String() != "2E-6176" || !c.RaisedFlags().Has(FlagUnderflow|FlagInexact) {
		t.Errorf("15e-6177 = %s, flags %v; want 2E-6176 with underflow", x, c.RaisedFlags())
	}
	if x := FromInt64QExp(-1, math.MaxInt); !x.IsInf() || !x.Signbit() {
		t.Errorf("-1e(MaxInt) = %s; want -Inf", x)
	}
	if x := FromInt64QExp(1, math.MinInt); !x.IsZero() {
		t.Errorf("1e(MinInt) = %s; want 0", x)
	}
}

func TestFromInt64QExpMatchesScaleB(t *testing.T) {
	ns := []int64{
		0, 1, -1, 9, -10, 1234, -1234, 999999999999999999, math.MaxInt64, -math.MaxInt64, math.MinInt64,
		5000000000000000000, 15, 25, -35,
	}
	qs := []int{
		math.MinInt, math.MinInt32, -100000, -6200, -6195, -6177, -6176, -6175, -2, 0, 2, 6100, 6110,
		6111, 6112, 6125, 6129, 6130, 6145, 6146, 6200, 100000, math.MaxInt32, math.MaxInt,
	}
	dirs := []Rounding{TiesToEven, TiesToAway, TowardZero, TowardPositive, TowardNegative, AwayFromZero, Round05Up}
	for _, n := range ns {
		parsed := MustParse(strconv.FormatInt(n, 10))
		for _, q := range qs {
			for _, r := range dirs {
				got, want := NewContextWithRounding(r), NewContextWithRounding(r)
				x, y := got.FromInt64QExp(n, q), want.ScaleB(parsed, q)
				if x.core != y.core || got.RaisedFlags() != want.RaisedFlags() {
					t.Errorf("n=%d qExp=%d %v: %s flags %v, ScaleB %s flags %v",
						n, q, r, x, got.RaisedFlags(), y, want.RaisedFlags())
				}
			}
			if x, y := FromInt64QExp(n, q), parsed.ScaleB(q); x.core != y.core {
				t.Errorf("n=%d qExp=%d: %s, ScaleB %s", n, q, x, y)
			}
		}
	}
}
