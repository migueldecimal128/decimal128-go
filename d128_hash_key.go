// hashKey, a non-computational operation: the canonical hash key of a value
// (WrapperLayer.md Section 4.2). Two values have equal keys exactly when they
// compare equal under IEEE ==, or are both NaN. A hash is built over the key,
// never over the stored words.

package decimal128

import "math/bits"

// Tags of a hashKey: the kind and the sign in one field. A finite tag is the
// sign bit, so it is const_HASHKEY_POS or const_HASHKEY_NEG; an infinity's tag is
// const_HASHKEY_POS_INF plus the sign bit.
const (
	const_HASHKEY_POS     = 0 // a positive finite value, or any zero
	const_HASHKEY_NEG     = 1 // a negative non-zero finite value
	const_HASHKEY_POS_INF = 2 // +inf
	const_HASHKEY_NEG_INF = 3 // -inf
	const_HASHKEY_NAN     = 4 // a NaN, quiet or signaling, of either sign
)

// const_INV5_64 is 5^-1 mod 2^64: n * const_INV5_64 mod 2^64 maps the multiples
// of 5 below 2^64 onto [0, const_MAX_QUOT5_64] and nothing else there.
const const_INV5_64 = 0xCCCCCCCCCCCCCCCD

// const_MAX_QUOT5_64 is floor((2^64-1)/5).
const const_MAX_QUOT5_64 = 0x3333333333333333

// const_MAX_QUOT10_64 is floor((2^64-1)/10).
const const_MAX_QUOT10_64 = 0x1999999999999999

// hashKey is the canonical hash key of a value.
//
// A non-zero finite value has its coefficient with all trailing zeros removed and
// its exponent raised by their count, so every member of a cohort gives one key.
// A zero gives the key of +0E+0, an infinity its sign alone and a NaN its kind
// alone. The exponent is not capped by the format's range: the key is not an
// encoding. The kind and the sign share the one `tag` field, so the key has four
// fields.
type hashKey struct {
	// Go keeps a struct of at most four fields in registers; a fifth field sends
	// every hashKey through the stack in the callee and the caller (~2 ns per key).
	coeffDw0 int64 // coefficient bits 63..0; zero for zero, infinities and NaN
	coeffDw1 int64 // coefficient bits 112..64; zero for zero, infinities and NaN
	exp      int   // exponent of the stripped coefficient; zero for zero, infinities and NaN
	tag      int   // one of const_HASHKEY_POS .. const_HASHKEY_NAN
}

// d128_hashKey returns the canonical hash key of `x`: equal keys exactly when
// `d128_isEqual(x, y)`, or both are NaN.
//
// Most coefficients end in a non-zero digit and are their own key, which one
// modular-inverse divisibility test settles. A one-word coefficient `c` is a
// multiple of 10 iff rotr(c * 5^-1 mod 2^64, 1) <= floor((2^64-1)/10): the rotate
// moves bit 0 to bit 63, so an odd `c` fails the compare. A two-word coefficient
// hi*2^64 + lo is = lo + hi + carry (mod 5), since 2^64 = 1 (mod 5) and a carry
// out of lo + hi is 2^64 again; it is a multiple of 10 iff lo is even and that
// sum is a multiple of 5. A multiple of 10 is stripped by
// `u64StripAllTrailingZeroDigits` (one word) or `strip_s128sc_128` (two words).
func d128_hashKey(x d128) hashKey {
	if !d128_isFinite(x) {
		if d128_isNAN(x) {
			return hashKey{tag: const_HASHKEY_NAN}
		}
		return hashKey{tag: const_HASHKEY_POS_INF + d128_signBit(x)}
	}
	cDw0 := x.ubdLo64
	cDw1 := d128_hi49(x)
	if (cDw0 | cDw1) == 0 {
		return hashKey{tag: const_HASHKEY_POS}
	}
	tag := d128_signBit(x)
	exp := d128_qExp(x)
	if cDw1 == 0 {
		c := uint64(cDw0)
		q := c * const_INV5_64
		if ((q >> 1) | (q << 63)) > const_MAX_QUOT10_64 {
			return hashKey{coeffDw0: cDw0, exp: exp, tag: tag}
		}
		stripped, count := u64StripAllTrailingZeroDigits(c)
		return hashKey{coeffDw0: int64(stripped), exp: exp + count, tag: tag}
	}
	// Both tests are folded into one bit so the common exit takes no branch on
	// the parity of the coefficient (Go lowers the compare to CSET).
	sum, carry := bits.Add64(uint64(cDw0), uint64(cDw1), 0)
	notMul5 := int64(0)
	if ((sum + carry) * const_INV5_64) > const_MAX_QUOT5_64 {
		notMul5 = 1
	}
	if (notMul5 | (cDw0 & 1)) != 0 {
		return hashKey{coeffDw0: cDw0, coeffDw1: cDw1, exp: exp, tag: tag}
	}
	ss := strip_s128sc_128(cDw0, cDw1, 33)
	return hashKey{coeffDw0: ss.strippedDw0, coeffDw1: ss.strippedDw1, exp: exp + int(ss.stripCount), tag: tag}
}

// u64StripAllTrailingZeroDigits removes every trailing zero digit of `c0`, a
// non-zero multiple of 10, and returns the stripped value and the count removed.
// After the first division by 10 at most 18 zeros remain, and exact tests at
// 10^16, 10^8, 10^4, 10^2 and 10, each taken when it divides, remove any such
// count. Every divisor is a constant, so each test is a multiplication.
func u64StripAllTrailingZeroDigits(c0 uint64) (uint64, int) {
	verify("", func() bool { return (c0 != 0) && ((c0 % 10) == 0) })
	c, count := c0/10, 1
	if (c % 10000000000000000) == 0 {
		c, count = c/10000000000000000, count+16
	}
	if (c % 100000000) == 0 {
		c, count = c/100000000, count+8
	}
	if (c % 10000) == 0 {
		c, count = c/10000, count+4
	}
	if (c % 100) == 0 {
		c, count = c/100, count+2
	}
	if (c % 10) == 0 {
		c, count = c/10, count+1
	}
	return c, count
}

// d128_hash64 is an unseeded 64-bit hash of `x`: equal hashes when
// `d128_isEqual(x, y)`, and one hash for every NaN. It is a fixed function of
// the value (the same in every process): the four fields of `d128_hashKey(x)`
// mixed by the murmur3 64-bit finalizer, the same function as decimal128-c's
// `d128_hash64`. WriteHash feeds the key to a seeded maphash.Hash instead; this
// is for a hash that must not change between runs.
func d128_hash64(x d128) uint64 {
	k := d128_hashKey(x)
	expTag := uint64(uint32(k.exp))<<32 | uint64(uint32(k.tag))
	h := fmix64(uint64(k.coeffDw0))
	h = fmix64(h ^ uint64(k.coeffDw1))
	return fmix64(h ^ expTag)
}

// fmix64 is the murmur3 64-bit finalizer: every input bit affects every output bit.
func fmix64(h uint64) uint64 {
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	h *= 0xC4CEB9FE1A85EC53
	h ^= h >> 33
	return h
}
