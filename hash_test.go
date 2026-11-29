package decimal128

// Exercises WriteHash and the canonical hash key it is built on: values equal
// under Equal hash equal (cohort members, both zeros), every NaN hashes alike,
// and the stripped key matches a math/big reference across one- and two-word
// coefficients.

import (
	"hash/maphash"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func hashOf(seed maphash.Seed, d Decimal128) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	d.WriteHash(&h)
	return h.Sum64()
}

func TestHashHashEqualValuesHashEqual(t *testing.T) {
	groups := [][]string{
		{"1", "1.0", "1.00", "100E-2", "0.1E1", "1000000000000000000000000000000000E-33"},
		{"-1", "-1.000", "-10E-1"},
		{"0", "-0", "0E+10", "-0.000", "0E-6176", "-0E+6111"},
		{"Inf", "+Infinity"},
		{"-Inf"},
		{"NaN", "-NaN", "sNaN", "NaN123", "-sNaN7"},
		{"123456789012345678901234567890000", "12345678901234567890123456789E4", "1.2345678901234567890123456789E32"},
		{"10000000000000000000", "1E19", "1.0000000000000000000E19"},
		{"18446744073709551615"},
		{"18446744073709551620", "1844674407370955162E1"},
		{"9999999999999999999999999999999999"},
		{"9999999999999999999999999999999990", "999999999999999999999999999999999E1"},
		{"5E6144", "50E6143", "5000000000000000000000000000000000E6111"},
		{"1E-6176"},
	}
	seed := maphash.MakeSeed()
	var keys []hashKey
	for _, g := range groups {
		first := MustParse(g[0])
		k0 := d128_hashKey(first.core)
		h0 := hashOf(seed, first)
		for _, s := range g[1:] {
			d := MustParse(s)
			if !first.IsNaN() && !first.Equal(d) {
				t.Fatalf("test premise: %s != %s", g[0], s)
			}
			if d128_hashKey(d.core) != k0 {
				t.Errorf("key %s %+v != %s %+v", s, d128_hashKey(d.core), g[0], k0)
			}
			if hashOf(seed, d) != h0 {
				t.Errorf("hash %s != %s", s, g[0])
			}
		}
		for _, k := range keys {
			if k == k0 {
				t.Errorf("group %s shares a key with an earlier group", g[0])
			}
		}
		keys = append(keys, k0)
	}
}

func TestHashHashKeyMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(20261128))
	for i := 0; i < 200000; i++ {
		n := 1 + r.Intn(34)
		zeros := r.Intn(35 - n)
		var sb strings.Builder
		sb.WriteByte(byte('1' + r.Intn(9)))
		for j := 1; j < n; j++ {
			if j == n-1 {
				sb.WriteByte(byte('1' + r.Intn(9)))
			} else {
				sb.WriteByte(byte('0' + r.Intn(10)))
			}
		}
		m := sb.String()
		exp := r.Intn(12000) - 6000
		neg := r.Intn(2) == 1
		text := m + strings.Repeat("0", zeros) + "E" + strconv.Itoa(exp)
		if neg {
			text = "-" + text
		}
		d := MustParse(text)
		k := d128_hashKey(d.core)
		wantTag := const_HASHKEY_POS
		if neg {
			wantTag = const_HASHKEY_NEG
		}
		want, _ := new(big.Int).SetString(m, 10)
		got := new(big.Int).Lsh(new(big.Int).SetUint64(uint64(k.coeffDw1)), 64)
		got.Or(got, new(big.Int).SetUint64(uint64(k.coeffDw0)))
		if got.Cmp(want) != 0 || k.exp != exp+zeros || k.tag != wantTag {
			t.Fatalf("%s: key %+v, want coeff %s exp %d", text, k, m, exp+zeros)
		}
		// A different member of the same cohort hashes to the same key.
		if n+zeros < 34 {
			shift := 1 + r.Intn(34-n-zeros)
			other := MustParse(m + strings.Repeat("0", zeros+shift) + "E" + strconv.Itoa(exp-shift))
			if neg {
				other = other.Neg()
			}
			if d128_hashKey(other.core) != k {
				t.Fatalf("%s: cohort member key %+v != %+v", text, d128_hashKey(other.core), k)
			}
		}
	}
}

func TestHashHashDistinguishesSignAndExponent(t *testing.T) {
	seed := maphash.MakeSeed()
	pairs := [][2]string{{"1", "-1"}, {"1", "10"}, {"Inf", "-Inf"}, {"Inf", "NaN"}, {"0", "NaN"}, {"1E-6176", "0"}}
	for _, p := range pairs {
		if hashOf(seed, MustParse(p[0])) == hashOf(seed, MustParse(p[1])) {
			t.Errorf("%s and %s hash alike", p[0], p[1])
		}
	}
}
