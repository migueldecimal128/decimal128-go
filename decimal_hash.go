// Hashing consistent with IEEE equality (WrapperLayer.md Section 4.2): values
// that compare equal under `Equal` hash equal, whatever their cohort member or
// the sign of a zero.

package decimal128

import (
	"encoding/binary"
	"hash/maphash"
)

// WriteHash adds `d` to `h` so that values equal under `Equal` add the same
// bytes: every member of a cohort (`1.0`, `1.00`, `100E-2`) and both zeros
// hash alike. Every NaN, whatever its sign, payload or signaling bit, adds one
// fixed key, so the hash is a pure function of the value; a NaN still never
// compares equal under `Equal`.
//
// The bytes are a fixed 24-byte layout of the canonical key: the stripped
// coefficient (16 bytes, little-endian), its exponent (4 bytes), and one tag
// byte for the kind and the sign; the rest is zero. To hash `d` alone use
// `maphash.Hash` with a seed, then `Sum64`.
func (d Decimal128) WriteHash(h *maphash.Hash) {
	k := d128_hashKey(d.core)
	var b [24]byte
	binary.LittleEndian.PutUint64(b[0:], uint64(k.coeffDw0))
	binary.LittleEndian.PutUint64(b[8:], uint64(k.coeffDw1))
	binary.LittleEndian.PutUint32(b[16:], uint32(int32(k.exp)))
	b[20] = byte(k.tag)
	h.Write(b[:])
}
