package decimal128

import (
	"math/big"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func u128Big(lo, hi uint64) *big.Int {
	b := new(big.Int).SetUint64(hi)
	b.Lsh(b, 64)
	return b.Or(b, new(big.Int).SetUint64(lo))
}

func TestRecip10Table(t *testing.T) {
	max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	for k := 0; k <= 38; k++ {
		want := new(big.Int).Quo(max, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil))
		if got := u128Big(const_RECIP10_128[2*k], const_RECIP10_128[2*k+1]); got.Cmp(want) != 0 {
			t.Fatalf("k=%d: table %v, want %v", k, got, want)
		}
	}
}

// The one-word entry's tables: c / 10^k = ((c >> k) * m) >> 64 >> s for every
// c < 2^64 and k in [1, 19].
func TestRecip5Table64(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	for k := 1; k <= 19; k++ {
		p := uint64(pow10_128_dw0(k))
		check := func(c uint64) {
			hi, _ := bits.Mul64(c>>uint(k), recip5_64_m(k))
			if q := hi >> recip5_64_s(k); q != c/p {
				t.Fatalf("k=%d c=%d: %d, want %d", k, c, q, c/p)
			}
		}
		check(0)
		check(^uint64(0))
		for i := 0; i < 200000; i++ {
			c := rng.Uint64() >> uint(rng.IntN(64))
			check(c)
			m := c / p * p
			check(m)
			check(m - 1)
			check(m + p - 1)
		}
	}
}

func TestDivPow10Recip128(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for k := 0; k <= 38; k++ {
		p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil)
		check := func(c *big.Int) {
			if c.Sign() < 0 || c.BitLen() > 128 {
				return
			}
			lo := new(big.Int).And(c, new(big.Int).SetUint64(^uint64(0))).Uint64()
			hi := new(big.Int).Rsh(c, 64).Uint64()
			q0, q1, r0, r1 := divPow10Recip_128(lo, hi, k)
			wq, wr := new(big.Int).QuoRem(c, p, new(big.Int))
			if u128Big(q0, q1).Cmp(wq) != 0 || u128Big(r0, r1).Cmp(wr) != 0 {
				t.Fatalf("k=%d c=%v: got q=%v r=%v, want q=%v r=%v", k, c, u128Big(q0, q1), u128Big(r0, r1), wq, wr)
			}
		}
		for i := 0; i < 20000; i++ {
			c := u128Big(rng.Uint64(), rng.Uint64())
			c.Rsh(c, uint(rng.IntN(128)))
			check(c)
			// on either side of a multiple of 10^k
			m := new(big.Int).Mul(new(big.Int).Quo(c, p), p)
			for _, dlt := range []int64{-1, 0, 1} {
				check(new(big.Int).Add(m, big.NewInt(dlt)))
			}
		}
		check(new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1)))
	}
}

// randomCoeff returns a coefficient of 0 to 34 digits, with ties and runs of
// nines and zeros below the cut made likely.
func randomCoeff(rng *rand.Rand) *big.Int {
	n := rng.IntN(35)
	if n == 0 {
		return new(big.Int)
	}
	digits := make([]byte, n)
	for i := range digits {
		switch rng.IntN(4) {
		case 0:
			digits[i] = '0'
		case 1:
			digits[i] = '9'
		case 2:
			digits[i] = '5'
		default:
			digits[i] = byte('0' + rng.IntN(10))
		}
	}
	c, _ := new(big.Int).SetString(string(digits), 10)
	return c
}

func TestQuantizeCoarserMatchesGeneral(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	ones := u128Big(^uint64(0), ^uint64(0))
	for i := 0; i < 400000; i++ {
		c := randomCoeff(rng)
		lo := new(big.Int).And(c, ones).Uint64()
		hi := new(big.Int).Rsh(c, 64).Uint64()
		sign := rng.IntN(2) == 1
		qx := rng.IntN(80) - 40
		switch rng.IntN(8) {
		case 0:
			qx = -6176 + rng.IntN(40)
		case 1:
			qx = 6111 - rng.IntN(40)
		}
		qy := qx + rng.IntN(57) - 20 // the entry covers |delta| <= 19 both ways
		if qy < -6176 || qy > 6111 {
			continue
		}
		x := d128Pack(sign, qx, int64(lo), int64(hi))
		y := d128Pack(rng.IntN(2) == 1, qy, int64(rng.IntN(1000)), 0)
		for rnd := round(0); rnd < const_ROUND_05_UP; rnd++ {
			got := d128_quantize_rnd_ctxnull(x, y, rnd, nil)
			want := d128_quantize_general_ctxnull(x, y, rnd, nil)
			if got != want {
				t.Fatalf("quantize(%v, %v, rnd %d) = %v, general %v", d128_format(x, const_FORMAT_AUTO), d128_format(y, const_FORMAT_AUTO), rnd,
					d128_format(got, const_FORMAT_AUTO), d128_format(want, const_FORMAT_AUTO))
			}
			cg, cw := newContextRound(rnd), newContextRound(rnd)
			got = d128_quantize_rnd_ctxnull(x, y, rnd, cg)
			want = d128_quantize_general_ctxnull(x, y, rnd, cw)
			if got != want || *cg.flags != *cw.flags {
				t.Fatalf("ctx quantize(%v, %v, rnd %d) = %v flags %v, general %v flags %v", d128_format(x, const_FORMAT_AUTO), d128_format(y, const_FORMAT_AUTO), rnd,
					d128_format(got, const_FORMAT_AUTO), *cg.flags, d128_format(want, const_FORMAT_AUTO), *cw.flags)
			}
		}
	}
}

// The coarser path's one-word branch: reached, with the one-word entry in
// front, only below a target quantum of -6143. One-word coefficients up to
// 2^64 - 1 (above 2^63 too) at every d in 1..19, against the general body.
func TestQuantizeCoarserOneWordBelowEntry(t *testing.T) {
	coeffs := []uint64{^uint64(0), ^uint64(0) - 1, 1 << 63, 1<<63 - 1, 10000000000000000000,
		9999999999999999999, 15000000000000000000, 12345678901234567895, 5, 15, 25, 1, 0}
	for _, c := range coeffs {
		for d := 1; d <= 19; d++ {
			for qy := -6176 + d; qy <= -6140; qy += 3 {
				for _, neg := range []bool{false, true} {
					x := d128Pack(neg, qy-d, int64(c), 0)
					y := d128Pack(false, qy, 1, 0)
					for rnd := round(0); rnd < const_ROUND_05_UP; rnd++ {
						cg, cw := newContextRound(rnd), newContextRound(rnd)
						got := d128_quantize_rnd_ctxnull(x, y, rnd, cg)
						want := d128_quantize_general_ctxnull(x, y, rnd, cw)
						if got != want || *cg.flags != *cw.flags {
							t.Fatalf("quantize(%v, %v, rnd %d) = %v, general %v", d128_format(x, const_FORMAT_AUTO),
								d128_format(y, const_FORMAT_AUTO), rnd, d128_format(got, const_FORMAT_AUTO), d128_format(want, const_FORMAT_AUTO))
						}
					}
				}
			}
		}
	}
}

var benchQuantizeSink d128

// The mortgagemath row: a 34-digit product of a balance and a monthly rate,
// to cents (26 digits dropped), and a one-word amount to a coarser unit.
func BenchmarkQuantizeCoarser(b *testing.B) {
	r := d128_divide_tte(d128_fromInt64(65), d128Pack(false, 3, 12, 0)) // 6.5 / 12000
	wide := d128_multiply_tte(d128Pack(false, -2, 30512345, 0), r)
	word := d128Pack(false, -6, 123456789012, 0)
	cent := d128Pack(false, -2, 1, 0)
	for _, c := range []struct {
		name string
		x    d128
		rnd  round
	}{
		{"wide/tta", wide, const_ROUND_TIES_TO_AWAY},
		{"wide/tte", wide, const_ROUND_TIES_TO_EVEN},
		{"wide/away", wide, const_ROUND_AWAY_FROM_ZERO},
		{"word/tte", word, const_ROUND_TIES_TO_EVEN},
	} {
		b.Run(c.name+"/new", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchQuantizeSink = d128_quantize_rnd_ctxnull(c.x, cent, c.rnd, nil)
			}
		})
		b.Run(c.name+"/general", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				benchQuantizeSink = d128_quantize_general_ctxnull(c.x, cent, c.rnd, nil)
			}
		})
	}
}
