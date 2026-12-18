// A small multiple-precision binary floating-point arithmetic, and the correctly
// rounded evaluation built on it: a port of Go's math/decimal (internal/decimal mp.go
// and elementary.go) by way of decimal128-c (core/src/MultiPrecisionElementary.c), so
// that exp, log, log10, rootn, pow, pown and compound give Go's results bit for bit.
// exp10, ln(1 + x), log2(1 + x), log10(1 + x), e^x - 1 and 10^x - 1, which Go did not
// have when this was ported, use the same evaluation; exp2, log2 and 2^x - 1 are ported
// from Go's later expBaseDec, log2Dec and expm1Dec.
//
// Every operation takes its precision n, in 64-bit words, and truncates its result
// toward zero to n words. An evaluation computes its value at 3 words, takes 37 digits
// (the format's 34 and 3 more), and redoes it at twice the precision if an error of
// the evaluation could change those digits (Ziv's strategy). Function by function it
// follows Go, so that its results are Go's. The names here say what each thing does;
// each function's comment gives the Go name it ports, and the comments say where the
// port differs.
//
// In Go: the multi-word floats are slices, as in Go's mp.go. An evaluation's words
// come from a 128-word store on the stack of evaluateWithRisingPrecision, which every
// pass at 3 and 6 words fits; a request that does not fit moves the arena into a
// 4096-word heap store, the size of decimal128-c's, at the same indices, and the pass
// goes on: the words handed out before stay where they are. Past the 4096 words,
// decimal128-c's backstop applies: the pass is marked overflowed, gets words of its
// own and its value is not used, and the precisions stop where decimal128-c's store
// would run out (evaluateWithRisingPrecision).

package decimal128

import (
	"math"
	"math/bits"
)

// An unsignedInt128 is an unsigned 128-bit integer (Go's bid.Uint128).
type unsignedInt128 struct {
	lo, hi uint64
}

// The kinds of an unpackedDecimal, as Go's bid.Kind.
type unpackedKind uint8

const (
	unpackedFinite unpackedKind = iota
	unpackedInfinity
	unpackedNaN
)

// An unpackedDecimal (Go's dec): a finite one is (-1)^negative * coefficient *
// 10^exponent.
type unpackedDecimal struct {
	kind        unpackedKind
	negative    bool
	coefficient unsignedInt128
	exponent    int
}

// An unroundedResult is a value to be rounded (Go's result): for a finite one,
// (-1)^negative * (coefficient + f) * 10^exponent, with f zero unless sticky is set,
// and then strictly between 0 and 1.
type unroundedResult struct {
	value  unpackedDecimal
	sticky bool
}

// MARK: - Words

// divideBySmallWord (Go's divSmall) returns the quotient and remainder of hi*2^64 + lo
// by d, for hi < d < 2^32: two machine divisions, where bits.Div64 is many steps.
func divideBySmallWord(hi, lo, d uint64) (q, r uint64) {
	t := hi<<32 | lo>>32
	qh, r := t/d, t%d
	t = r<<32 | lo&(1<<32-1)
	return qh<<32 | t/d, t % d
}

// copyWords copies src into dst, which is at least as long and, if the two overlap,
// starts at or below src. Up to six words are stored one by one, where copy would
// call memmove.
func copyWords(dst, src []uint64) {
	if len(src) <= 6 {
		dst = dst[:len(src)]
		for i, w := range src {
			dst[i] = w
		}
		return
	}
	copy(dst, src)
}

// MARK: - Multi-word floats (Go's mpf) and the arena

// A multiWordFloat (Go's mpf) is the number (-1)^negative * words *
// 2^binaryExponent, where words is the integer whose words, least significant first,
// are the slice. A nonzero multiWordFloat returned by a function here is normalized:
// the top bit of its last word is set. An empty slice is zero.
type multiWordFloat struct {
	words          []uint64
	binaryExponent int
	negative       bool
}

// binaryExponentAbove (Go's top) returns the exponent of the power of two just above
// |x|.
func (x multiWordFloat) binaryExponentAbove() int { return x.binaryExponent + 64*len(x.words) }

const (
	// evaluationStoreWords is the size of decimal128-c's store of an evaluation, and
	// of the heap store an evaluation here moves into when its stack store runs out.
	evaluationStoreWords = 4096
	// evaluationStackStoreWords is the stack store of an evaluation (Go's zivStore):
	// a first evaluation, at 3 words, uses up to 53 of them and a second, at 6, up to
	// 101.
	evaluationStackStoreWords = 128
)

// A wordArena (Go's arena) holds the words of one evaluation. They are handed out in
// order and given back in order: a function that has intermediate results notes
// where the arena stood (currentMark), and before it returns gives back everything
// since, leaving only its result (releaseKeeping). overflowed is set when a request
// does not fit even the full store: the words handed out are then new ones, and the
// pass's value is not used (evaluateWithRisingPrecision sizes its precisions to the
// full store; this is the backstop).
type wordArena struct {
	buf        []uint64 // the words handed out; its capacity is the store
	overflowed bool
}

// takeWords (Go's arenaWords) returns k words, which are not cleared.
func (a *wordArena) takeWords(k int) []uint64 {
	l := len(a.buf)
	if l+k > cap(a.buf) {
		return a.takeWordsBeyondStore(k)
	}
	a.buf = a.buf[:l+k]
	return a.buf[l : l+k : l+k]
}

// takeWordsBeyondStore serves a request that the store does not fit. A store smaller
// than decimal128-c's moves into a heap store of its size, at the same indices; the
// words already handed out stay where they are, so the pass goes on. A request that
// the full store does not fit either marks the arena overflowed (decimal128-c's
// backstop, which hands out the store's first words again: here they are new words,
// as aliased ones could send a loop of the discarded pass anywhere).
func (a *wordArena) takeWordsBeyondStore(k int) []uint64 {
	l := len(a.buf)
	if cap(a.buf) < evaluationStoreWords {
		full := make([]uint64, evaluationStoreWords)
		if l+k <= evaluationStoreWords {
			a.buf = full[:l+k]
			return full[l : l+k : l+k]
		}
		a.buf = full[:l]
	}
	a.overflowed = true
	return make([]uint64, k)
}

// takeZeroedWords (Go's arenaZeros) returns k words that are zero.
func (a *wordArena) takeZeroedWords(k int) []uint64 {
	w := a.takeWords(k)
	clear(w)
	return w
}

// currentMark (Go's arenaMark) returns where the arena stands.
func (a *wordArena) currentMark() int { return len(a.buf) }

// releaseToMark (Go's arenaRelease) gives back the words handed out since the mark m.
func (a *wordArena) releaseToMark(m int) { a.buf = a.buf[:m] }

// releaseKeeping (Go's ret) gives back the words handed out since m, and returns x in
// words of its own (x may be among those given back: the copy then moves it down).
func (a *wordArena) releaseKeeping(m int, x multiWordFloat) multiWordFloat {
	a.releaseToMark(m)
	if len(x.words) == 0 {
		return x
	}
	w := a.takeWords(len(x.words))
	copyWords(w, x.words)
	x.words = w
	return x
}

// copyIntoSlot (Go's mpKeep) copies x, of at most the slot's words, into slot.
func copyIntoSlot(slot []uint64, x multiWordFloat) multiWordFloat {
	if len(x.words) == 0 {
		return x
	}
	s := slot[:len(x.words)]
	copyWords(s, x.words)
	x.words = s
	return x
}

// normalizeIntoWords (Go's mpNormTo) sets m, which must not overlap w, to the first
// len(m) words of the integer w, and returns (-1)^neg * w * 2^exp truncated to them.
func normalizeIntoWords(m, w []uint64, exp int, neg bool) multiWordFloat {
	n, l := len(m), len(w)
	for l > 0 && w[l-1] == 0 {
		l--
	}
	if l == 0 {
		return multiWordFloat{}
	}
	lz := uint(bits.LeadingZeros64(w[l-1]))
	if d := l - n; d >= 0 {
		s := w[d:l]
		s = s[:len(m)]
		if lz == 0 {
			copyWords(m, s)
		} else {
			var lo uint64
			if d > 0 {
				lo = w[d-1]
			}
			for i, hi := range s {
				m[i] = hi<<lz | lo>>(64-lz)
				lo = hi
			}
		}
		return multiWordFloat{m, exp + 64*d - int(lz), neg}
	}
	for i := n - 1; i >= 0; i-- {
		j := l - n + i
		var hi, lo uint64
		if j >= 0 {
			hi = w[j]
		}
		if j >= 1 {
			lo = w[j-1]
		}
		m[i] = hi << lz
		if lz != 0 {
			m[i] |= lo >> (64 - lz)
		}
	}
	return multiWordFloat{m, exp + 64*(l-n) - int(lz), neg}
}

// normalizeInArena is Go's mpNorm.
func normalizeInArena(a *wordArena, n int, w []uint64, exp int, neg bool) multiWordFloat {
	return normalizeIntoWords(a.takeWords(n), w, exp, neg)
}

// floatFromWord is Go's mpWord.
func floatFromWord(a *wordArena, n int, w uint64) multiWordFloat {
	if w == 0 {
		return multiWordFloat{}
	}
	m := a.takeZeroedWords(n)
	lz := bits.LeadingZeros64(w)
	m[n-1] = w << uint(lz)
	return multiWordFloat{m, 64*(1-n) - lz, false}
}

// floatFromUnsigned128 is Go's mpInt.
func floatFromUnsigned128(a *wordArena, n int, hi, lo uint64) multiWordFloat {
	if hi == 0 {
		return floatFromWord(a, n, lo)
	}
	m := a.takeZeroedWords(n)
	lz := uint(bits.LeadingZeros64(hi))
	if lz != 0 {
		hi = hi<<lz | lo>>(64-lz)
		lo = lo << lz
	}
	m[n-1] = hi
	if n >= 2 {
		m[n-2] = lo
	}
	return multiWordFloat{m, 64*(2-n) - int(lz), false}
}

// negateFloat is Go's mpNeg.
func negateFloat(x multiWordFloat) multiWordFloat {
	x.negative = !x.negative
	return x
}

// scaleByPowerOfTwo is Go's mpShift.
func scaleByPowerOfTwo(x multiWordFloat, k int) multiWordFloat {
	if len(x.words) != 0 {
		x.binaryExponent += k
	}
	return x
}

// MARK: - Three words

// topThreeWordsOfProduct (Go's top3) sets z to the first 192 bits of w, the product
// of two three-word numbers whose top bits are set, and returns how far it shifted
// them up.
func topThreeWordsOfProduct(z *[3]uint64, w *[6]uint64) int {
	s := uint(^w[5] >> 63)
	z[0] = w[3]<<s | w[2]>>(64-s) // a shift of 64 gives zero
	z[1] = w[4]<<s | w[3]>>(64-s)
	z[2] = w[5]<<s | w[4]>>(64-s)
	return int(s)
}

// multiplyThreeWords is Go's mulWords3.
func multiplyThreeWords(x, y *[3]uint64) [6]uint64 {
	var c uint64
	h0, l0 := bits.Mul64(x[0], y[0])
	h1, l1 := bits.Mul64(x[0], y[1])
	h2, l2 := bits.Mul64(x[0], y[2])
	w0 := l0
	w1, c := bits.Add64(l1, h0, 0)
	w2, c := bits.Add64(l2, h1, c)
	w3 := h2 + c

	h0, l0 = bits.Mul64(x[1], y[0])
	h1, l1 = bits.Mul64(x[1], y[1])
	h2, l2 = bits.Mul64(x[1], y[2])
	w1, c = bits.Add64(w1, l0, 0)
	w2, c = bits.Add64(w2, l1, c)
	w3, c = bits.Add64(w3, l2, c)
	w4 := c
	w2, c = bits.Add64(w2, h0, 0)
	w3, c = bits.Add64(w3, h1, c)
	w4 += h2 + c

	h0, l0 = bits.Mul64(x[2], y[0])
	h1, l1 = bits.Mul64(x[2], y[1])
	h2, l2 = bits.Mul64(x[2], y[2])
	w2, c = bits.Add64(w2, l0, 0)
	w3, c = bits.Add64(w3, l1, c)
	w4, c = bits.Add64(w4, l2, c)
	w5 := c
	w3, c = bits.Add64(w3, h0, 0)
	w4, c = bits.Add64(w4, h1, c)
	w5 += h2 + c

	return [6]uint64{w0, w1, w2, w3, w4, w5}
}

// squareThreeWords is Go's sqrWords3.
func squareThreeWords(x *[3]uint64) [6]uint64 {
	h01, c1 := bits.Mul64(x[0], x[1])
	h02, l02 := bits.Mul64(x[0], x[2])
	h12, l12 := bits.Mul64(x[1], x[2])
	c2, c := bits.Add64(h01, l02, 0)
	c3, c := bits.Add64(h02, l12, c)
	c4 := h12 + c

	h0, w0 := bits.Mul64(x[0], x[0])
	h1, l1 := bits.Mul64(x[1], x[1])
	h2, l2 := bits.Mul64(x[2], x[2])
	w1, c := bits.Add64(c1<<1, h0, 0)
	w2, c := bits.Add64(c2<<1|c1>>63, l1, c)
	w3, c := bits.Add64(c3<<1|c2>>63, h1, c)
	w4, c := bits.Add64(c4<<1|c3>>63, l2, c)
	w5 := c4>>63 + h2 + c

	return [6]uint64{w0, w1, w2, w3, w4, w5}
}

// powerOfThreeWords (Go's powWords3) returns b^u for u >= 1, b the three-word number
// b * 2^bexp with its top bit set, and its exponent.
func powerOfThreeWords(b *[3]uint64, bexp int, u uint64) (r [3]uint64, exp int) {
	r, exp = *b, bexp
	for i := bits.Len64(u) - 2; i >= 0; i-- {
		w := squareThreeWords(&r)
		exp = 2*exp + 3*64 - topThreeWordsOfProduct(&r, &w)
		if (u>>uint(i))&1 != 0 {
			w = multiplyThreeWords(&r, b)
			exp += bexp + 3*64 - topThreeWordsOfProduct(&r, &w)
		}
	}
	return r, exp
}

// MARK: - Arithmetic

// multiplyFloats is Go's mpMul.
func multiplyFloats(a *wordArena, n int, x, y multiWordFloat) multiWordFloat {
	if len(x.words) == 0 || len(y.words) == 0 {
		return multiWordFloat{}
	}
	r := a.takeWords(n)
	if n == 3 && len(x.words) <= 3 && len(y.words) <= 3 {
		var xs, ys [3]uint64
		px, py := &xs, &ys
		if len(x.words) == 3 {
			px = (*[3]uint64)(x.words)
		} else {
			copy(xs[3-len(x.words):], x.words)
		}
		if len(y.words) == 3 {
			py = (*[3]uint64)(y.words)
		} else {
			copy(ys[3-len(y.words):], y.words)
		}
		w := multiplyThreeWords(px, py)
		exp := x.binaryExponent + y.binaryExponent + 64*(len(x.words)+len(y.words)-3)
		return multiWordFloat{r, exp - topThreeWordsOfProduct((*[3]uint64)(r), &w), x.negative != y.negative}
	}
	m := a.currentMark()
	w := a.takeZeroedWords(len(x.words) + len(y.words))
	for i, xi := range x.words {
		var c uint64
		for j, yj := range y.words {
			hi, lo := bits.Mul64(xi, yj)
			var c1, c2 uint64
			lo, c1 = bits.Add64(lo, w[i+j], 0)
			lo, c2 = bits.Add64(lo, c, 0)
			w[i+j] = lo
			c = hi + c1 + c2
		}
		w[i+len(y.words)] = c
	}
	z := normalizeIntoWords(r, w, x.binaryExponent+y.binaryExponent, x.negative != y.negative)
	a.releaseToMark(m)
	return z
}

// multiplyFloatByWord is Go's mpMulWord.
func multiplyFloatByWord(a *wordArena, n int, x multiWordFloat, w uint64) multiWordFloat {
	if len(x.words) == 0 || w == 0 {
		return multiWordFloat{}
	}
	r := a.takeWords(n)
	m := a.currentMark()
	p := a.takeWords(len(x.words) + 1)
	var c uint64
	for i, xi := range x.words {
		hi, lo := bits.Mul64(xi, w)
		var c1 uint64
		p[i], c1 = bits.Add64(lo, c, 0)
		c = hi + c1
	}
	p[len(x.words)] = c
	z := normalizeIntoWords(r, p, x.binaryExponent, x.negative)
	a.releaseToMark(m)
	return z
}

// divideFloatByWord is Go's mpDivWord. w must not be zero.
func divideFloatByWord(a *wordArena, n int, x multiWordFloat, w uint64) multiWordFloat {
	if len(x.words) == 0 {
		return multiWordFloat{}
	}
	r := a.takeWords(n)
	m := a.currentMark()
	k := max(n-len(x.words), 0) + 1
	q := a.takeWords(len(x.words) + k)
	var rem uint64
	if w>>32 == 0 {
		for i := len(x.words) - 1; i >= 0; i-- {
			q[i+k], rem = divideBySmallWord(rem, x.words[i], w)
		}
		for i := k - 1; i >= 0; i-- {
			q[i], rem = divideBySmallWord(rem, 0, w)
		}
	} else {
		for i := len(x.words) - 1; i >= 0; i-- {
			q[i+k], rem = bits.Div64(rem, x.words[i], w)
		}
		for i := k - 1; i >= 0; i-- {
			q[i], rem = bits.Div64(rem, 0, w)
		}
	}
	z := normalizeIntoWords(r, q, x.binaryExponent-64*k, x.negative)
	a.releaseToMark(m)
	return z
}

// divideFloatByPowerOfTen (C's divideFloatByPowerOfTen) is divideFloatByWord(a, n, x,
// 10^k), k from 0 to 19, with reciprocal multiplies in place of the divides: the same
// quotient words.
func divideFloatByPowerOfTen(a *wordArena, n int, x multiWordFloat, k int) multiWordFloat {
	if len(x.words) == 0 {
		return multiWordFloat{}
	}
	r := a.takeWords(n)
	m := a.currentMark()
	kw := max(n-len(x.words), 0) + 1
	q := a.takeWords(len(x.words) + kw)
	copyWords(q[kw:], x.words)
	clear(q[:kw])
	wordsDivPow10(q, k, 0)
	z := normalizeIntoWords(r, q, x.binaryExponent-64*kw, x.negative)
	a.releaseToMark(m)
	return z
}

// shiftWordsLeft (Go's shlWords) sets r, which is zero and long enough, to w * 2^s.
func shiftWordsLeft(r, w []uint64, s uint) {
	ws, bs := int(s/64), s%64
	for i, x := range w {
		r[i+ws] |= x << bs
		if bs != 0 {
			r[i+ws+1] = x >> (64 - bs)
		}
	}
}

// compareMagnitudes is Go's mpCmpAbs.
func compareMagnitudes(x, y multiWordFloat) int {
	switch {
	case len(x.words) == 0 && len(y.words) == 0:
		return 0
	case len(x.words) == 0:
		return -1
	case len(y.words) == 0:
		return 1
	case x.binaryExponentAbove() != y.binaryExponentAbove():
		if x.binaryExponentAbove() < y.binaryExponentAbove() {
			return -1
		}
		return 1
	}
	i, j := len(x.words)-1, len(y.words)-1
	for ; i >= 0 && j >= 0; i, j = i-1, j-1 {
		if x.words[i] != y.words[j] {
			if x.words[i] < y.words[j] {
				return -1
			}
			return 1
		}
	}
	for ; i >= 0; i-- {
		if x.words[i] != 0 {
			return 1
		}
	}
	for ; j >= 0; j-- {
		if y.words[j] != 0 {
			return -1
		}
	}
	return 0
}

// addFloats is Go's mpAdd.
func addFloats(a *wordArena, n int, x, y multiWordFloat) multiWordFloat {
	if len(x.words) == 0 {
		return normalizeInArena(a, n, y.words, y.binaryExponent, y.negative)
	}
	if len(y.words) == 0 {
		return normalizeInArena(a, n, x.words, x.binaryExponent, x.negative)
	}
	if x.binaryExponentAbove() < y.binaryExponentAbove() {
		x, y = y, x
	}
	if x.binaryExponentAbove()-y.binaryExponentAbove() > 64*n+64 {
		return normalizeInArena(a, n, x.words, x.binaryExponent, x.negative)
	}
	sub := x.negative != y.negative
	if sub && compareMagnitudes(x, y) < 0 {
		x, y = y, x
	}
	r := a.takeWords(n)
	m := a.currentMark()
	e := min(x.binaryExponent, y.binaryExponent)
	sx, sy := uint(x.binaryExponent-e), uint(y.binaryExponent-e)
	l := max(len(x.words)+int(sx/64), len(y.words)+int(sy/64)) + 2
	p := a.takeZeroedWords(l)
	shiftWordsLeft(p, x.words, sx)
	ws, bs := int(sy/64), sy%64
	var c, low uint64
	t := p[ws:]
	for i, w := range y.words {
		v := w<<bs | low
		low = 0
		if bs != 0 {
			low = w >> (64 - bs)
		}
		if sub {
			t[i], c = bits.Sub64(t[i], v, c)
		} else {
			t[i], c = bits.Add64(t[i], v, c)
		}
	}
	for i := len(y.words); c|low != 0; i++ {
		if sub {
			t[i], c = bits.Sub64(t[i], low, c)
		} else {
			t[i], c = bits.Add64(t[i], low, c)
		}
		low = 0
	}
	z := normalizeIntoWords(r, p, e, x.negative)
	a.releaseToMark(m)
	return z
}

// subtractFloats is Go's mpSub.
func subtractFloats(a *wordArena, n int, x, y multiWordFloat) multiWordFloat {
	return addFloats(a, n, x, negateFloat(y))
}

// wordReciprocal (Go's reciprocal) returns floor((2^128-1)/d) - 2^64 for d with its
// top bit set: as in C, by Moller and Granlund's table seed and Newton steps, without the
// 128/64 divide, a software routine on arm64.
func wordReciprocal(d uint64) uint64 { return vReciprocal_64_64_mgNewton(d) }

// divideByReciprocal (Go's divRecip) returns the quotient and remainder of hi*2^64 +
// lo by d, whose top bit is set and whose reciprocal is inv, for hi < d.
func divideByReciprocal(hi, lo, d, inv uint64) (q, r uint64) {
	q, q0 := bits.Mul64(inv, hi)
	q0, c := bits.Add64(q0, lo, 0)
	q, _ = bits.Add64(q, hi, c)
	q++
	r = lo - q*d
	if r > q0 {
		q--
		r += d
	}
	if r >= d {
		q++
		r -= d
	}
	return q, r
}

// divideWords (Go's divWords) sets q to the quotient of the integer u by v, whose top
// bit is set. The top word of u is zero, len(q) = len(u) - len(v), and u is
// overwritten.
func divideWords(q, u, v []uint64) {
	nv := len(v)
	inv := wordReciprocal(v[nv-1])
	if nv == 1 {
		var r uint64
		for i := len(q) - 1; i >= 0; i-- {
			q[i], r = divideByReciprocal(r, u[i], v[0], inv)
		}
		return
	}
	vn1, vn2 := v[nv-1], v[nv-2]
	for j := len(q) - 1; j >= 0; j-- {
		qhat := ^uint64(0)
		if ujn := u[j+nv]; ujn < vn1 {
			var rhat uint64
			qhat, rhat = divideByReciprocal(ujn, u[j+nv-1], vn1, inv)
			for {
				hi, lo := bits.Mul64(qhat, vn2)
				if hi < rhat || (hi == rhat && lo <= u[j+nv-2]) {
					break
				}
				qhat--
				rhat += vn1
				if rhat < vn1 {
					break
				}
			}
		}
		var borrow, carry uint64
		for i, x := range v {
			hi, lo := bits.Mul64(qhat, x)
			var c uint64
			lo, c = bits.Add64(lo, carry, 0)
			carry = hi + c
			u[j+i], borrow = bits.Sub64(u[j+i], lo, borrow)
		}
		u[j+nv], borrow = bits.Sub64(u[j+nv], carry, borrow)
		if borrow != 0 {
			qhat--
			var c uint64
			for i, x := range v {
				u[j+i], c = bits.Add64(u[j+i], x, c)
			}
			u[j+nv] += c
		}
		q[j] = qhat
	}
}

// divideFloats is Go's mpDiv. y must be normalized and not zero.
func divideFloats(a *wordArena, n int, x, y multiWordFloat) multiWordFloat {
	if len(x.words) == 0 {
		return multiWordFloat{}
	}
	r := a.takeWords(n)
	m := a.currentMark()
	k := max(n+1+len(y.words)-len(x.words), 0)
	u := a.takeZeroedWords(k + len(x.words) + 1)
	copyWords(u[k:], x.words)
	q := a.takeWords(len(u) - len(y.words))
	divideWords(q, u, y.words)
	z := normalizeIntoWords(r, q, x.binaryExponent-64*k-y.binaryExponent, x.negative != y.negative)
	a.releaseToMark(m)
	return z
}

// wordStringMaxWords is the most words divideWordStrings takes in its dividend or its
// divisor.
const wordStringMaxWords = 24

// divideWordStrings sets quotient to floor(dividend / divisor), where both are
// unsigned integers stored as words, least significant first, and returns whether the
// remainder is nonzero. divisor's top word is not zero, len(divisor) <= len(dividend)
// <= wordStringMaxWords, and quotient has room for len(dividend) - len(divisor) + 2
// words, the top ones zero.
func divideWordStrings(quotient, dividend, divisor []uint64) bool {
	dividendCount, divisorCount := len(dividend), len(divisor)
	if divisorCount == 1 {
		// One word: the reciprocal division (divideByReciprocal) on the divisor shifted
		// up to set its top bit, and the dividend shifted with it.
		shift := uint(bits.LeadingZeros64(divisor[0]))
		normalized := divisor[0] << shift
		inverse := wordReciprocal(normalized)
		var remainder uint64
		if shift != 0 {
			remainder = dividend[dividendCount-1] >> (64 - shift)
		}
		for i := dividendCount - 1; i >= 0; i-- {
			var below uint64
			if i > 0 {
				below = dividend[i-1]
			}
			word := dividend[i]
			if shift != 0 {
				word = dividend[i]<<shift | below>>(64-shift)
			}
			quotient[i], remainder = divideByReciprocal(remainder, word, normalized, inverse)
		}
		quotient[dividendCount] = 0
		return remainder != 0
	}
	// Knuth's algorithm D (divideWords) on the operands shifted so that the divisor's
	// top bit is set, with a zero word on top of the dividend.
	var shiftedDivisor [wordStringMaxWords]uint64
	var shiftedDividend [wordStringMaxWords + 2]uint64
	shift := uint(bits.LeadingZeros64(divisor[divisorCount-1]))
	for i := divisorCount - 1; i >= 0; i-- {
		var below uint64
		if i > 0 {
			below = divisor[i-1]
		}
		shiftedDivisor[i] = divisor[i]
		if shift != 0 {
			shiftedDivisor[i] = divisor[i]<<shift | below>>(64-shift)
		}
	}
	for i := dividendCount; i >= 0; i-- {
		var word, below uint64
		if i < dividendCount {
			word = dividend[i]
		}
		if i > 0 {
			below = dividend[i-1]
		}
		shiftedDividend[i] = word
		if shift != 0 {
			shiftedDividend[i] = word<<shift | below>>(64-shift)
		}
	}
	shiftedDividend[dividendCount+1] = 0
	dividendWords := dividendCount + 2
	divideWords(quotient[:dividendWords-divisorCount], shiftedDividend[:dividendWords], shiftedDivisor[:divisorCount])
	for i := 0; i < divisorCount; i++ {
		if shiftedDividend[i] != 0 {
			return true
		}
	}
	return false
}

// MARK: - 128-bit integers

// makeUnsigned128 is Go's u128.
func makeUnsigned128(hi, lo uint64) unsignedInt128 { return unsignedInt128{lo: lo, hi: hi} }

// powerOfTen128 (Go's pow10U) returns 10^k, for k in [0, 38].
func powerOfTen128(k int) unsignedInt128 {
	return unsignedInt128{lo: p10lo(k), hi: p10hi(k)}
}

// compareUnsigned128 is Go's cmpU.
func compareUnsigned128(a, b unsignedInt128) int {
	if a.hi != b.hi {
		if a.hi < b.hi {
			return -1
		}
		return 1
	}
	if a.lo != b.lo {
		if a.lo < b.lo {
			return -1
		}
		return 1
	}
	return 0
}

// isOneUnsigned128 is Go's isOneU.
func isOneUnsigned128(a unsignedInt128) bool { return a.hi == 0 && a.lo == 1 }

// isZeroUnsigned128 is Go's isZeroU.
func isZeroUnsigned128(a unsignedInt128) bool { return a.hi|a.lo == 0 }

// addUnsigned128 is Go's addU.
func addUnsigned128(a, b unsignedInt128) unsignedInt128 {
	lo, c := bits.Add64(a.lo, b.lo, 0)
	hi, _ := bits.Add64(a.hi, b.hi, c)
	return unsignedInt128{lo, hi}
}

// subtractUnsigned128 is Go's subU.
func subtractUnsigned128(a, b unsignedInt128) unsignedInt128 {
	lo, c := bits.Sub64(a.lo, b.lo, 0)
	hi, _ := bits.Sub64(a.hi, b.hi, c)
	return unsignedInt128{lo, hi}
}

// multiplyUnsigned128 (Go's mulU) returns a * b and whether it fits in 128 bits.
func multiplyUnsigned128(a, b unsignedInt128) (unsignedInt128, bool) {
	if a.hi != 0 && b.hi != 0 {
		return unsignedInt128{}, false
	}
	hi, lo := bits.Mul64(a.lo, b.lo)
	h1, l1 := bits.Mul64(a.hi, b.lo)
	h2, l2 := bits.Mul64(a.lo, b.hi)
	hi, c1 := bits.Add64(hi, l1, 0)
	hi, c2 := bits.Add64(hi, l2, 0)
	return unsignedInt128{lo, hi}, h1|h2|c1|c2 == 0
}

// divideUnsigned128ByWord (Go's divWordU) returns the quotient and remainder of a by d.
func divideUnsigned128ByWord(a unsignedInt128, d uint64) (unsignedInt128, uint64) {
	hi, r := a.hi/d, a.hi%d
	lo, r := bits.Div64(r, a.lo, d)
	return unsignedInt128{lo, hi}, r
}

// divideUnsigned128ByPowerOfTenWord (C's u128_divPow10) returns the quotient and
// remainder of a by 10^k, k from 0 to 19: reciprocal multiplies, no divide.
func divideUnsigned128ByPowerOfTenWord(a unsignedInt128, k int) (unsignedInt128, uint64) {
	hi, r := udiv128Pow10(0, a.hi, k)
	lo, r := udiv128Pow10(r, a.lo, k)
	return unsignedInt128{lo, hi}, r
}

// bitLengthUnsigned128 is Go's lenU.
func bitLengthUnsigned128(a unsignedInt128) int {
	if a.hi != 0 {
		return 64 + bits.Len64(a.hi)
	}
	return bits.Len64(a.lo)
}

// decimalDigitCount128 (Go's digitsU) returns the number of decimal digits of a, and 0
// for zero.
func decimalDigitCount128(a unsignedInt128) int {
	d := (bitLengthUnsigned128(a) * 1233) >> 12
	if d < 39 && compareUnsigned128(a, powerOfTen128(d)) >= 0 {
		d++
	}
	return d
}

// stripTrailingZeros128 (Go's stripU) returns a nonzero a without its trailing
// decimal zeros, and how many there were.
func stripTrailingZeros128(a unsignedInt128) (unsignedInt128, int) {
	n := 0
	for a.lo&1 == 0 {
		q, r := divideUnsigned128ByWord(a, 10)
		if r != 0 {
			break
		}
		a = q
		n++
	}
	return a, n
}

// powerUnsigned128 (Go's powU) returns a^n and whether it fits in 128 bits.
func powerUnsigned128(a unsignedInt128, n uint) (unsignedInt128, bool) {
	l := uint(bitLengthUnsigned128(a))
	if l > 1 && (n >= 128 || (l-1)*n >= 128) {
		return unsignedInt128{}, false
	}
	r := unsignedInt128{lo: 1}
	for i := bits.Len(n) - 1; i >= 0; i-- {
		var fits bool
		r, fits = multiplyUnsigned128(r, r)
		if !fits {
			return r, false
		}
		if (n>>uint(i))&1 != 0 {
			r, fits = multiplyUnsigned128(r, a)
			if !fits {
				return r, false
			}
		}
	}
	return r, true
}

// MARK: - Decimals

// farExponent (Go's farExp) is an exponent beyond every format's range in either
// direction.
const farExponent = 1 << 24

// clampExponent is Go's clampExp.
func clampExponent(e int64) int { return int(min(max(e, -farExponent), farExponent)) }

// multiplyExponent (Go's mulExp) returns e * n, limited to +-2*farExp.
func multiplyExponent(e int, n int64) int64 {
	if e == 0 || n == 0 {
		return 0
	}
	if n > farExponent || n < -farExponent {
		if (e < 0) != (n < 0) {
			return -2 * farExponent
		}
		return 2 * farExponent
	}
	return int64(e) * n
}

// decimal128Digits is decimal128's digits.
const decimal128Digits = 34

// nanResult is Go's resNaN.
func nanResult() unroundedResult {
	return unroundedResult{value: unpackedDecimal{kind: unpackedNaN}}
}

// infinityResult is Go's resInf.
func infinityResult(neg bool) unroundedResult {
	return unroundedResult{value: unpackedDecimal{kind: unpackedInfinity, negative: neg}}
}

// zeroResult is Go's resZero.
func zeroResult(neg bool, e int64) unroundedResult {
	return unroundedResult{value: unpackedDecimal{negative: neg, exponent: clampExponent(e)}}
}

// oneResult is Go's resOne.
func oneResult() unroundedResult {
	return unroundedResult{value: unpackedDecimal{coefficient: unsignedInt128{lo: 1}}}
}

// exactResult (Go's exact) returns the result for the exact value (-1)^neg * c *
// 10^e, written with the exponent nearest to pref that the precision allows.
func exactResult(neg bool, c unsignedInt128, e, pref int64) unroundedResult {
	if isZeroUnsigned128(c) {
		return zeroResult(neg, pref)
	}
	k := min(e-pref, int64(decimal128Digits-decimalDigitCount128(c)))
	if k > 0 {
		c, _ = multiplyUnsigned128(c, powerOfTen128(int(k)))
		e -= k
	}
	return unroundedResult{value: unpackedDecimal{negative: neg, coefficient: c, exponent: clampExponent(e)}}
}

// stripOperandTrailingZeros (Go's strip) returns x, finite and not zero, with no
// trailing zeros.
func stripOperandTrailingZeros(x unpackedDecimal) (unsignedInt128, int) {
	c, n := stripTrailingZeros128(x.coefficient)
	return c, x.exponent + n
}

// isExactlyOne is Go's isOne.
func isExactlyOne(c unsignedInt128, e int) bool { return isOneUnsigned128(c) && e == 0 }

// isBelowOne is Go's belowOne.
func isBelowOne(c unsignedInt128, e int) bool { return decimalDigitCount128(c)+e <= 0 }

// isZeroOperand is Go's decIsZero.
func isZeroOperand(x unpackedDecimal) bool {
	return x.kind == unpackedFinite && isZeroUnsigned128(x.coefficient)
}

// exactPower (Go's powExact) returns (c * 10^e)^n as N * 10^exp when that is a
// decimal of at most 38 digits; c has no trailing zeros and n is not 0.
func exactPower(c unsignedInt128, e int, n int64) (N unsignedInt128, exp int64, ok bool) {
	exp = multiplyExponent(e, n)
	if isOneUnsigned128(c) {
		return c, exp, true
	}
	if n > 127 || n < -127 {
		return N, exp, false
	}
	if n > 0 {
		N, ok = powerUnsigned128(c, uint(n))
		return N, exp, ok
	}
	m := -n
	if (c.hi == 0 && c.lo&(c.lo-1) == 0) || (c.lo == 0 && c.hi&(c.hi-1) == 0) {
		// 1/2^a = 5^a / 10^a
		a := int64(bitLengthUnsigned128(c)-1) * m
		if a > 55 {
			return N, exp, false
		}
		N, ok = powerUnsigned128(unsignedInt128{lo: 5}, uint(a))
		return N, exp - a, ok
	}
	// 1/5^b = 2^b / 10^b
	b := int64(0)
	for {
		q, r := divideUnsigned128ByWord(c, 5)
		if r != 0 {
			break
		}
		c = q
		b++
	}
	if !isOneUnsigned128(c) || b*m > 127 {
		return N, exp, false
	}
	b *= m
	if b >= 64 {
		N = makeUnsigned128(1<<uint(b-64), 0)
	} else {
		N = makeUnsigned128(0, 1<<uint(b))
	}
	return N, exp - b, true
}

// onePlusOperand (Go's onePlus) returns 1 + x as c * 10^e with c below 10^38 and no
// trailing zeros, if it can be written so. x is finite, not zero and above -1. The c
// and e it returns when it cannot are those of x, or of the sum, as decimal128-c's.
func onePlusOperand(x unpackedDecimal) (unsignedInt128, int, bool) {
	c, e := stripOperandTrailingZeros(x)
	if e >= 0 {
		if x.negative || e > 37 {
			return c, e, false
		}
		v, fits := multiplyUnsigned128(c, powerOfTen128(e))
		if !fits || compareUnsigned128(v, powerOfTen128(38)) >= 0 {
			return c, e, false
		}
		v = addUnsigned128(v, unsignedInt128{lo: 1})
		v, n := stripTrailingZeros128(v)
		return v, n, compareUnsigned128(v, powerOfTen128(38)) < 0
	}
	if -e > 37 {
		return c, e, false
	}
	one := powerOfTen128(-e)
	if x.negative {
		c = subtractUnsigned128(one, c)
	} else {
		c = addUnsigned128(one, c)
	}
	c, n := stripTrailingZeros128(c)
	return c, e + n, true
}

// MARK: - Constants

// logConstantWords is the number of words of the ln 2 and ln 10 tables.
const logConstantWords = len(const_MP_LN2_WORDS)

// maxPowerOfTenReciprocal is the largest k of const_MP_POWER_OF_TEN_RECIPROCALS.
const maxPowerOfTenReciprocal = len(const_MP_POWER_OF_TEN_RECIPROCALS)

// powerOfTenReciprocal (Go's mpPow10Recip) returns the first 192 bits of 10^-k, k in
// [1, 38]. The functions here never write the words of an operand, so the constant
// tables can be operands.
func powerOfTenReciprocal(k int) multiWordFloat {
	return multiWordFloat{const_MP_POWER_OF_TEN_RECIPROCALS[k-1][:], -(bitLengthUnsigned128(powerOfTen128(k)) + 191), false}
}

// MARK: - Powers of ten

// powerOfTenFloat is Go's mpPow10.
func powerOfTenFloat(a *wordArena, n int, e int) multiWordFloat {
	u := uint(e)
	if e < 0 {
		u = uint(-e)
	}
	m0 := a.currentMark()
	if u < 20 {
		if e < 0 {
			return a.releaseKeeping(m0, divideFloatByPowerOfTen(a, n, floatFromWord(a, n, 1), int(u)))
		}
		return floatFromWord(a, n, p10lo(int(u)))
	}
	slot := a.takeWords(n + 1)
	one := [1]uint64{1}
	r := normalizeIntoWords(slot, one[:], 0, false)
	p := floatFromWord(a, n+1, 10)
	for i := bits.Len(u) - 1; i >= 0; i-- {
		m := a.currentMark()
		t := multiplyFloats(a, n+1, r, r)
		if (u>>uint(i))&1 != 0 {
			t = multiplyFloats(a, n+1, t, p)
		}
		r = copyIntoSlot(slot, t)
		a.releaseToMark(m)
	}
	if e < 0 {
		return a.releaseKeeping(m0, divideFloats(a, n, floatFromWord(a, n+1, 1), r))
	}
	return a.releaseKeeping(m0, normalizeInArena(a, n, r.words, r.binaryExponent, false))
}

// maxExactPowerOfTen (Go's maxPow10Exact) is the largest k for which
// exactPowerOfTenFloat gives 10^k.
const maxExactPowerOfTen = 76

// exactPowerOfTenFloat is Go's mpPow10Exact.
func exactPowerOfTenFloat(a *wordArena, k int) multiWordFloat {
	if k <= 38 {
		p := powerOfTen128(k)
		if p.hi == 0 {
			return floatFromWord(a, 1, p.lo)
		}
		return floatFromUnsigned128(a, 2, p.hi, p.lo)
	}
	x, y := powerOfTen128(38), powerOfTen128(k-38)
	var w [4]uint64
	var c uint64
	w[1], w[0] = bits.Mul64(x.lo, y.lo)
	hi, lo := bits.Mul64(x.hi, y.lo)
	w[1], c = bits.Add64(w[1], lo, 0)
	w[2] = hi + c
	hi, lo = bits.Mul64(x.lo, y.hi)
	w[1], c = bits.Add64(w[1], lo, 0)
	w[2], c = bits.Add64(w[2], hi, c)
	w[3] = c
	hi, lo = bits.Mul64(x.hi, y.hi)
	w[2], c = bits.Add64(w[2], lo, 0)
	w[3] += hi + c
	l := len(w)
	for w[l-1] == 0 {
		l--
	}
	return normalizeIntoWords(a.takeWords(l), w[:l], 0, false)
}

// floatFromDecimal (Go's mpDec) returns (-1)^neg * c * 10^e to within four units in
// the last of n words.
func floatFromDecimal(a *wordArena, n int, neg bool, c unsignedInt128, e int) multiWordFloat {
	if e < 0 && -e <= maxPowerOfTenReciprocal && n == 3 {
		// One product by a reciprocal; the coefficient is a factor only, so its words
		// are this function's own.
		var store [3]uint64
		t := wordArena{buf: store[:0]}
		v := multiplyFloats(a, n, floatFromUnsigned128(&t, n, c.hi, c.lo), powerOfTenReciprocal(-e))
		v.negative = neg
		return v
	}
	m := a.currentMark()
	v := floatFromUnsigned128(a, n, c.hi, c.lo)
	switch {
	case e > 0 && e < 20:
		v = multiplyFloatByWord(a, n, v, p10lo(e))
	case e < 0 && -e < 20:
		v = divideFloatByPowerOfTen(a, n, v, -e)
	case e > 0 && e <= maxExactPowerOfTen:
		v = multiplyFloats(a, n, v, exactPowerOfTenFloat(a, e))
	case e < 0 && -e <= maxExactPowerOfTen:
		v = divideFloats(a, n, v, exactPowerOfTenFloat(a, -e))
	case e != 0:
		v = multiplyFloats(a, n, v, powerOfTenFloat(a, n, e))
	}
	v.negative = neg
	return a.releaseKeeping(m, v)
}

// scaleByPowerOfTen (Go's mpScale10) returns v * 10^-q to within four units in the
// last of n words.
func scaleByPowerOfTen(a *wordArena, n int, v multiWordFloat, q int) multiWordFloat {
	// An exact power of ten is a factor only, so its words are this function's own.
	var store [4]uint64
	t := wordArena{buf: store[:0]}
	switch {
	case q == 0:
		return normalizeInArena(a, n, v.words, v.binaryExponent, v.negative)
	case q > 0 && q <= maxPowerOfTenReciprocal && n == 3:
		return multiplyFloats(a, n, v, powerOfTenReciprocal(q))
	case q < 0 && q >= -maxExactPowerOfTen:
		return multiplyFloats(a, n, v, exactPowerOfTenFloat(&t, -q))
	case q > 0 && q <= maxExactPowerOfTen:
		return divideFloats(a, n, v, exactPowerOfTenFloat(&t, q))
	}
	m := a.currentMark()
	return a.releaseKeeping(m, multiplyFloats(a, n, v, powerOfTenFloat(a, n, -q)))
}

// MARK: - Powers, logarithms, the exponential

// The outcomes of an evaluation other than a value (Go's ev* constants).
const (
	evaluationValue = iota
	evaluationJustAbove
	evaluationJustBelow
	evaluationOverflow
	evaluationUnderflow
)

// maxPowerBySquaring (Go's maxPowInt) is the largest count integerPower takes; beyond
// it a power is the exponential of a logarithm.
const maxPowerBySquaring = 1 << 20

// integerPower (Go's mpPowInt) returns b^k for a positive b and |k| <= 2^20, by
// repeated squaring.
func integerPower(a *wordArena, n int, b multiWordFloat, k int64) (multiWordFloat, int) {
	u := uint64(k)
	if k < 0 {
		u = -u
	}
	huge, tiny := false, false
	if t := int64(b.binaryExponentAbove()); t > 1 {
		huge = u*uint64(t-1) > 1<<24
	} else if t < 0 {
		tiny = u*uint64(-t) > 1<<24
	}
	switch {
	case huge && k > 0, tiny && k < 0:
		return multiWordFloat{}, evaluationOverflow
	case huge || tiny:
		return multiWordFloat{}, evaluationUnderflow
	}
	m0 := a.currentMark()
	slot := a.takeWords(n)
	if u == 0 {
		one := [1]uint64{1}
		return normalizeIntoWords(slot, one[:], 0, false), evaluationValue
	}
	var r multiWordFloat
	if n == 3 && len(b.words) == 3 {
		w, exp := powerOfThreeWords((*[3]uint64)(b.words), b.binaryExponent, u)
		slot[0], slot[1], slot[2] = w[0], w[1], w[2]
		r = multiWordFloat{slot, exp, false}
	} else {
		r = normalizeIntoWords(slot, b.words, b.binaryExponent, b.negative)
		for i := bits.Len64(u) - 2; i >= 0 && !a.overflowed; i-- {
			m := a.currentMark()
			t := multiplyFloats(a, n, r, r)
			if (u>>uint(i))&1 != 0 {
				t = multiplyFloats(a, n, t, b)
			}
			r = copyIntoSlot(slot, t)
			a.releaseToMark(m)
		}
	}
	if k < 0 {
		r = divideFloats(a, n, floatFromWord(a, n, 1), r)
	}
	return a.releaseKeeping(m0, r), evaluationValue
}

// seriesTermWords is Go's termWords.
func seriesTermWords(n, top int) int {
	return min(max((64*n+top+8+bits.Len(uint(n))+63)/64, 1), n)
}

// truncateToTopWords (Go's mpTop) returns x truncated to its first k words, if it has
// more.
func truncateToTopWords(x multiWordFloat, k int) multiWordFloat {
	if d := len(x.words) - k; d > 0 {
		x.words = x.words[d:]
		x.binaryExponent += 64 * d
	}
	return x
}

// multiplyFloatByInteger is Go's mpMulInt.
func multiplyFloatByInteger(a *wordArena, n int, x multiWordFloat, k int64) multiWordFloat {
	if k < 0 {
		return negateFloat(multiplyFloatByWord(a, n, x, uint64(-k)))
	}
	return multiplyFloatByWord(a, n, x, uint64(k))
}

// twiceAtanh (Go's mpAtanh2) returns 2 atanh(z) = ln((1+z)/(1-z)), for |z| <= 1/2.
func twiceAtanh(a *wordArena, n int, z multiWordFloat) multiWordFloat {
	if len(z.words) == 0 {
		return multiWordFloat{}
	}
	m0 := a.currentMark()
	w := multiplyFloats(a, n, z, z)
	sumSlot, pSlot := a.takeWords(n), a.takeWords(n)
	one := [1]uint64{1}
	sum := normalizeIntoWords(sumSlot, one[:], 0, false)
	p := copyIntoSlot(pSlot, sum)
	for k := uint64(3); !a.overflowed; k += 2 {
		m := a.currentMark()
		nk := seriesTermWords(n, p.binaryExponentAbove()+w.binaryExponentAbove())
		p = copyIntoSlot(pSlot, multiplyFloats(a, nk, truncateToTopWords(p, nk), truncateToTopWords(w, nk)))
		if len(p.words) == 0 || p.binaryExponentAbove() < -(64*n+2) {
			break
		}
		sum = copyIntoSlot(sumSlot, addFloats(a, n, sum, divideFloatByWord(a, nk, p, k)))
		a.releaseToMark(m)
	}
	return a.releaseKeeping(m0, scaleByPowerOfTwo(multiplyFloats(a, n, z, sum), 1))
}

// ln2BySeries is Go's mpLn2Series.
func ln2BySeries(a *wordArena, n int) multiWordFloat {
	m := a.currentMark()
	return a.releaseKeeping(m, twiceAtanh(a, n, divideFloatByWord(a, n, floatFromWord(a, n, 1), 3)))
}

// ln2Float is Go's mpLn2.
func ln2Float(a *wordArena, n int) multiWordFloat {
	if n <= logConstantWords {
		return multiWordFloat{const_MP_LN2_WORDS[logConstantWords-n:], const_MP_LN2_BINARY_EXPONENT + 64*(logConstantWords-n), false}
	}
	return ln2BySeries(a, n)
}

// ln10Float is Go's mpLn10.
func ln10Float(a *wordArena, n int) multiWordFloat {
	if n <= logConstantWords {
		return multiWordFloat{const_MP_LN10_WORDS[logConstantWords-n:], const_MP_LN10_BINARY_EXPONENT + 64*(logConstantWords-n), false}
	}
	m := a.currentMark()
	return a.releaseKeeping(m, addFloats(a, n, multiplyFloatByWord(a, n, ln2BySeries(a, n), 3),
		twiceAtanh(a, n, divideFloatByWord(a, n, floatFromWord(a, n, 1), 9))))
}

// multiplyWordsTo128 is Go's mulWordU.
func multiplyWordsTo128(a, b uint64) unsignedInt128 {
	hi, lo := bits.Mul64(a, b)
	return unsignedInt128{lo, hi}
}

// naturalLog (Go's mpLn) returns ln(c * 10^e), for 0 < c < 10^38. The value must not
// be 1.
func naturalLog(a *wordArena, n int, c unsignedInt128, e int) multiWordFloat {
	d := decimalDigitCount128(c) - 1
	p := powerOfTen128(d)
	if compareUnsigned128(c, addUnsigned128(p, addUnsigned128(p, p))) >= 0 {
		d++
	}
	p = powerOfTen128(d)
	b := bitLengthUnsigned128(c) - bitLengthUnsigned128(p)
	m0 := a.currentMark()
	tc := floatFromUnsigned128(a, 1, c.hi, c.lo).words[0]
	tp := floatFromUnsigned128(a, 1, p.hi, p.lo).words[0]
	if compareUnsigned128(multiplyWordsTo128(tc, 70), multiplyWordsTo128(tp, 99)) >= 0 {
		b++
	} else if compareUnsigned128(multiplyWordsTo128(tc, 99), multiplyWordsTo128(tp, 70)) < 0 {
		b--
	}
	num, den := floatFromUnsigned128(a, n, c.hi, c.lo), floatFromUnsigned128(a, n, p.hi, p.lo)
	if b < 0 {
		num = scaleByPowerOfTwo(num, -b)
	} else {
		den = scaleByPowerOfTwo(den, b)
	}
	z := divideFloats(a, n, subtractFloats(a, n, num, den), addFloats(a, n, num, den))
	v := twiceAtanh(a, n, z)
	if b != 0 {
		v = addFloats(a, n, v, multiplyFloatByInteger(a, n, ln2Float(a, n), int64(b)))
	}
	if e+d != 0 {
		v = addFloats(a, n, v, multiplyFloatByInteger(a, n, ln10Float(a, n), int64(e+d)))
	}
	return a.releaseKeeping(m0, v)
}

// naturalLogOnePlus (Go's mpLn1p) returns ln(1+x) for a finite x above -1 and not
// zero.
func naturalLogOnePlus(a *wordArena, n int, x unpackedDecimal) multiWordFloat {
	if c, e, ok := onePlusOperand(x); ok {
		return naturalLog(a, n, c, e)
	}
	m := a.currentMark()
	c, e := stripOperandTrailingZeros(x)
	xf := floatFromDecimal(a, n, x.negative, c, e)
	two := floatFromWord(a, n, 2)
	if e < 0 {
		return a.releaseKeeping(m, twiceAtanh(a, n, divideFloats(a, n, xf, addFloats(a, n, two, xf))))
	}
	inv := divideFloats(a, n, floatFromWord(a, n, 1), xf)
	return a.releaseKeeping(m, addFloats(a, n, naturalLog(a, n, c, e),
		twiceAtanh(a, n, divideFloats(a, n, inv, addFloats(a, n, two, inv)))))
}

// wordAtBit returns the 64 bits of x's words that start at bit position p.
func wordAtBit(x multiWordFloat, p int) uint64 {
	i, s := p>>6, uint(p&63)
	var w uint64
	if i < len(x.words) {
		w = x.words[i] >> s
	}
	if s != 0 && i+1 < len(x.words) {
		w |= x.words[i+1] << (64 - s)
	}
	return w
}

// integerPartAndNearness (Go's mpFloor) returns the integer part of |x| as a 128-bit
// integer; near reports that the fraction is within 2^guard units of x's last bit of
// 0 or of 1. ok is false if the integer part does not fit or x has too few fraction
// bits.
func integerPartAndNearness(x multiWordFloat, guard int) (hi, lo uint64, near, ok bool) {
	fracBits := -x.binaryExponent
	if len(x.words) == 0 || fracBits < guard+2 || x.binaryExponentAbove() > 128 {
		return 0, 0, false, false
	}
	zeros, ones := true, true
	for p := guard; p < fracBits; p += 64 {
		w := wordAtBit(x, p)
		if k := fracBits - p; k < 64 {
			w |= ^uint64(0) << uint(k)
			if w != ^uint64(0) {
				ones = false
			}
			w &^= ^uint64(0) << uint(k)
			if w != 0 {
				zeros = false
			}
			break
		}
		if w != 0 {
			zeros = false
		}
		if w != ^uint64(0) {
			ones = false
		}
	}
	return wordAtBit(x, fracBits+64), wordAtBit(x, fracBits), zeros || ones, true
}

// exponentialOfSmall is Go's mpExpSmall.
func exponentialOfSmall(a *wordArena, n int, r multiWordFloat) multiWordFloat {
	const j = 12
	m0 := a.currentMark()
	sumSlot, termSlot := a.takeWords(n), a.takeWords(n)
	one := [1]uint64{1}
	sum := normalizeIntoWords(sumSlot, one[:], 0, false)
	if len(r.words) != 0 {
		r = scaleByPowerOfTwo(r, -j)
		m := a.currentMark()
		sum = copyIntoSlot(sumSlot, addFloats(a, n, sum, r))
		a.releaseToMark(m)
		term := r
		for i := uint64(2); !a.overflowed; i++ {
			m = a.currentMark()
			ni := seriesTermWords(n, term.binaryExponentAbove()+r.binaryExponentAbove())
			term = copyIntoSlot(termSlot, divideFloatByWord(a, ni,
				multiplyFloats(a, ni, truncateToTopWords(term, ni), truncateToTopWords(r, ni)), i))
			if len(term.words) == 0 || term.binaryExponentAbove() < -(64*n+2) {
				break
			}
			sum = copyIntoSlot(sumSlot, addFloats(a, n, sum, term))
			a.releaseToMark(m)
		}
	}
	for i := 0; i < j; i++ {
		m := a.currentMark()
		sum = copyIntoSlot(sumSlot, multiplyFloats(a, n, sum, sum))
		a.releaseToMark(m)
	}
	return a.releaseKeeping(m0, sum)
}

// exponential (Go's mpExp) returns e^t, t not zero.
func exponential(a *wordArena, n int, t multiWordFloat) (multiWordFloat, int) {
	if t.binaryExponentAbove() > 15 {
		if t.negative {
			return multiWordFloat{}, evaluationUnderflow
		}
		return multiWordFloat{}, evaluationOverflow
	}
	if t.binaryExponentAbove() < -(64*n - 50) {
		if t.negative {
			return multiWordFloat{}, evaluationJustBelow
		}
		return multiWordFloat{}, evaluationJustAbove
	}
	if t.binaryExponentAbove() < -1 {
		return exponentialOfSmall(a, n, t), evaluationValue
	}
	m := a.currentMark()
	ln2 := ln2Float(a, n+1)
	halfWord := [1]uint64{1 << 63}
	half := multiWordFloat{halfWord[:], -64, t.negative}
	_, lo, _, _ := integerPartAndNearness(addFloats(a, 2, divideFloats(a, 2, t, ln2), half), 0)
	k := int64(lo)
	if t.negative {
		k = -k
	}
	r := subtractFloats(a, n+1, t, multiplyFloatByInteger(a, n+1, ln2, k))
	return a.releaseKeeping(m, scaleByPowerOfTwo(
		exponentialOfSmall(a, n, normalizeInArena(a, n, r.words, r.binaryExponent, r.negative)), int(k))), evaluationValue
}

// MARK: - The digits

// guardBits is Go's guardBits.
const guardBits = 44

// log10OfTwo (Go's log10Two) is log10(2) * 2^40, truncated.
const log10OfTwo = 330985980541

// leadingDecimalDigits (Go's mpDigits) returns the first k digits of v, which is
// positive: c with 10^(k-1) <= c < 10^k and c <= v/10^q < c+1. ok is false if an
// error of up to 2^guardBits units in the last place of v could change c.
func leadingDecimalDigits(a *wordArena, n int, v multiWordFloat, k int) (c unsignedInt128, q int, ok bool) {
	q = int((int64(v.binaryExponentAbove()-1)*log10OfTwo)>>40) - (k - 1)
	for try := 0; try < 4; try++ {
		m := a.currentMark()
		hi, lo, near, fits := integerPartAndNearness(scaleByPowerOfTen(a, n, v, q), guardBits)
		a.releaseToMark(m)
		c = unsignedInt128{lo, hi}
		switch {
		case !fits || compareUnsigned128(c, powerOfTen128(k)) >= 0:
			q++
		case compareUnsigned128(c, powerOfTen128(k-1)) < 0:
			q--
		default:
			return c, q, !near
		}
	}
	return c, q, false
}

// MARK: - Evaluation

// What an elementaryEvaluation computes.
type evaluationKind uint8

const (
	evaluatePowerBySquaring evaluationKind = iota
	evaluateCompoundOfHuge
	evaluatePowerByLog
	evaluateCompoundByLog
	evaluateExp         // Go's evalExp: e^(+-c * 10^e)
	evaluateLog         // Go's evalLog: |ln(c * 10^e)|
	evaluateLog10       // Go's evalLog10: |log10(c * 10^e)|
	evaluateRootn       // Go's evalRootn: the nth root of c * 10^e
	evaluatePow         // Go's evalPow: (c * 10^e)^(+-c2 * 10^e2)
	evaluateExp10       // not in Go: 10^(+-c * 10^e), as e^(x ln 10)
	evaluateLogOnePlus  // not in Go: |ln(1 + x)|, |log2(1 + x)| or |log10(1 + x)|
	evaluateExpMinusOne // not in Go: |e^x - 1|, |2^x - 1| or |10^x - 1|
	evaluateExp2        // Go's evalExp with base 2: 2^(+-c * 10^e), as e^(x ln 2)
	evaluateLog2        // Go's evalLog2: |log2(c * 10^e)|
)

// An elementaryEvaluation is a value for evaluateWithRisingPrecision to compute (Go's
// eval).
type elementaryEvaluation struct {
	kind            evaluationKind
	baseCoefficient unsignedInt128  // the base of a power, the operand of exp, log or rootn:
	baseExponent    int             // baseCoefficient * 10^baseExponent, without trailing zeros
	power           int64           // the count of a power or a root
	compoundOperand unpackedDecimal // the operand of a compound or of ln(1 + x)
	// evaluateCompoundOfHuge (Go's evalCompoundFar): 2|n|/x is below 2^farBit, and
	// farExact says that x^n is a short decimal.
	farBit   int
	farExact bool
	negative bool // the sign of exp's argument or of pow's y
	// pow's |y| = exponentCoefficient * 10^exponentExponent
	exponentCoefficient unsignedInt128
	exponentExponent    int
	// evaluateLogOnePlus and evaluateExpMinusOne: 0 (e), 2 or 10
	logBase int
	// evaluateLogOnePlus, evaluateExpMinusOne: |x| < 2^operandBitsAbove
	operandBitsAbove int
	// evaluateLogOnePlus, base 10: k > 0 when x = 10^k, else 0
	tenPower int64
}

// approximateFloat returns x as a double, from its top word: within a part in 2^52.
func approximateFloat(x multiWordFloat) float64 {
	if len(x.words) == 0 {
		return 0
	}
	v := math.Ldexp(float64(x.words[len(x.words)-1]), x.binaryExponent+64*(len(x.words)-1))
	if x.negative {
		return -v
	}
	return v
}

// expMinusOneValue returns |b^x - 1| (b is e, 2 or 10, by logBase) for the decimal x =
// (-1)^neg * c * 10^e, to within a relative 2^-(64n-30), or reports the outcomes that
// are not a value. The subtraction loses as many bits as |b^x - 1| is below b^x, and
// |x| is at least 2^-(64n-50) here, so the exponential runs at up to n + 1 more words.
func expMinusOneValue(a *wordArena, n int, v *elementaryEvaluation) (multiWordFloat, int) {
	t := floatFromDecimal(a, n, v.negative, v.baseCoefficient, v.baseExponent)
	if v.logBase == 10 {
		t = multiplyFloats(a, n, t, ln10Float(a, n))
	} else if v.logBase == 2 {
		t = multiplyFloats(a, n, t, ln2Float(a, n))
	}
	top := t.binaryExponentAbove()
	if top > 15 {
		if t.negative { // b^x < 2^-40000: 1 less a little
			return multiWordFloat{}, evaluationJustBelow
		}
		return multiWordFloat{}, evaluationOverflow
	}
	if t.negative && -approximateFloat(t) > 0.6932*float64(64*n-50)+1 {
		// b^x = e^t is below 2^-(64n-50): |b^x - 1| is 1 less a little.
		return multiWordFloat{}, evaluationJustBelow
	}
	if top < -(64*n - 31) {
		// e^t - 1 = t (1 + t/2 + ...): t is within a relative 2^-(64n-31) of it (only
		// 2^x - 1 and 10^x - 1 come here; a tiny e^x - 1 is reported as x and a bit).
		t.negative = false
		return t, evaluationValue
	}
	m := n
	if top < 0 {
		m += (-top + 2 + 63) / 64
	}
	if m != n {
		t = floatFromDecimal(a, m, v.negative, v.baseCoefficient, v.baseExponent)
		if v.logBase == 10 {
			t = multiplyFloats(a, m, t, ln10Float(a, m))
		} else if v.logBase == 2 {
			t = multiplyFloats(a, m, t, ln2Float(a, m))
		}
	}
	bx, ev := exponential(a, m, t)
	if ev == evaluationUnderflow {
		ev = evaluationJustBelow
	}
	if ev != evaluationValue {
		return multiWordFloat{}, ev
	}
	r := subtractFloats(a, m, bx, floatFromWord(a, m, 1))
	return normalizeInArena(a, n, r.words, r.binaryExponent, false), evaluationValue
}

// runEvaluation is Go's evalRun.
func runEvaluation(v *elementaryEvaluation, a *wordArena, n int) (multiWordFloat, int) {
	var t multiWordFloat
	switch v.kind {
	case evaluatePowerBySquaring:
		return integerPower(a, n, floatFromDecimal(a, n, false, v.baseCoefficient, v.baseExponent), v.power)
	case evaluateCompoundOfHuge:
		switch {
		case v.farBit >= -(64*n - 50):
			t = multiplyFloatByInteger(a, n, naturalLogOnePlus(a, n, v.compoundOperand), v.power)
		case !v.farExact:
			t = multiplyFloatByInteger(a, n, naturalLog(a, n, v.baseCoefficient, v.baseExponent), v.power)
		default:
			if v.power < 0 {
				return multiWordFloat{}, evaluationJustBelow
			}
			return multiWordFloat{}, evaluationJustAbove
		}
	case evaluatePowerByLog:
		t = multiplyFloatByInteger(a, n, naturalLog(a, n, v.baseCoefficient, v.baseExponent), v.power)
	case evaluateCompoundByLog:
		t = multiplyFloatByInteger(a, n, naturalLogOnePlus(a, n, v.compoundOperand), v.power)
	case evaluateExp:
		t = floatFromDecimal(a, n, v.negative, v.baseCoefficient, v.baseExponent)
	case evaluateExp10:
		t = multiplyFloats(a, n, floatFromDecimal(a, n, v.negative, v.baseCoefficient, v.baseExponent), ln10Float(a, n))
	case evaluateExp2:
		t = multiplyFloats(a, n, floatFromDecimal(a, n, v.negative, v.baseCoefficient, v.baseExponent), ln2Float(a, n))
	case evaluateLog, evaluateLog2, evaluateLog10:
		r := naturalLog(a, n, v.baseCoefficient, v.baseExponent)
		if v.kind == evaluateLog10 {
			r = divideFloats(a, n, r, ln10Float(a, n))
		} else if v.kind == evaluateLog2 {
			r = divideFloats(a, n, r, ln2Float(a, n))
		}
		r.negative = false
		return r, evaluationValue
	case evaluateRootn:
		u := uint64(v.power)
		if v.power < 0 {
			u = -u
		}
		t = divideFloatByWord(a, n, naturalLog(a, n, v.baseCoefficient, v.baseExponent), u)
		t.negative = t.negative != (v.power < 0)
	case evaluatePow:
		t = multiplyFloats(a, n, floatFromDecimal(a, n, v.negative, v.exponentCoefficient, v.exponentExponent),
			naturalLog(a, n, v.baseCoefficient, v.baseExponent))
	case evaluateLogOnePlus:
		if v.logBase == 0 && v.operandBitsAbove < -(64*n-50) {
			// ln(1 + x) = x - x^2/2 + ...: |x| and a little less for x > 0, a little
			// more for x < 0.
			if v.compoundOperand.negative {
				return multiWordFloat{}, evaluationJustAbove
			}
			return multiWordFloat{}, evaluationJustBelow
		}
		if v.tenPower*3321/1000 > int64(64*n-50) {
			// log10(1 + 10^k) = k + log10(1 + 10^-k): k and a little more, the little
			// being below what n words show.
			return multiWordFloat{}, evaluationJustAbove
		}
		r := naturalLogOnePlus(a, n, v.compoundOperand)
		if v.logBase == 2 {
			r = divideFloats(a, n, r, ln2Float(a, n))
		} else if v.logBase == 10 {
			r = divideFloats(a, n, r, ln10Float(a, n))
		}
		r.negative = false
		return r, evaluationValue
	default: // evaluateExpMinusOne
		if v.logBase == 0 && v.operandBitsAbove < -(64*n-50) {
			// e^x - 1 = x + x^2/2 + ...: |x| and a little more for x > 0, a little
			// less for x < 0.
			if v.negative {
				return multiWordFloat{}, evaluationJustBelow
			}
			return multiWordFloat{}, evaluationJustAbove
		}
		return expMinusOneValue(a, n, v)
	}
	return exponential(a, n, t)
}

// farBinaryExponent (Go's farTop): a value beyond 2^+-farBinaryExponent is out of
// every format's range.
const farBinaryExponent = 1 << 17

// The precisions an evaluation runs at are decimal128-c's: Go's first evaluation, at 3
// words, uses up to 53 words of store and a second, at 6, up to 101; each doubling
// about doubles that. An evaluation runs at n words only if
// storeWordsPerPrecisionWord * n + storeSlackWords fit in evaluationStoreWords,
// which allows 3, 6, ..., 96 words: beyond Go's first two attempts (one value in 2^24
// needs a second) by four doublings.
const (
	storeWordsPerPrecisionWord = 24
	storeSlackWords            = 128
)

// evaluateWithRisingPrecision (Go's ziv) returns the result for the positive, inexact
// value that v computes, with the sign neg (with scale 0): the first 37 digits of the
// value and sticky, once an evaluation is close enough to be sure of them.
func evaluateWithRisingPrecision(neg bool, near unpackedDecimal, v *elementaryEvaluation) unroundedResult {
	const k = decimal128Digits + 3
	if isZeroUnsigned128(near.coefficient) {
		near.coefficient.lo = 1
	}
	var store [evaluationStackStoreWords]uint64
	a := wordArena{buf: store[:0]}
	last := unroundedResult{value: unpackedDecimal{negative: neg, coefficient: unsignedInt128{lo: 1}}, sticky: true}
	for n := 3; ; n *= 2 {
		if storeWordsPerPrecisionWord*n+storeSlackWords > evaluationStoreWords {
			// Go doubles on to 4096 words. A value that 96 words (6144 bits) cannot
			// separate from a number of 37 digits is one in about 2^6000; the last
			// digits found are used.
			return last
		}
		a.releaseToMark(0)
		a.overflowed = false
		x, ev := runEvaluation(v, &a, n)
		if a.overflowed {
			continue // the value is not used: try a precision that fits
		}
		if ev == evaluationValue {
			if t := x.binaryExponentAbove(); t > farBinaryExponent {
				ev = evaluationOverflow
			} else if t < -farBinaryExponent {
				ev = evaluationUnderflow
			}
		}
		r := unroundedResult{value: unpackedDecimal{negative: neg}, sticky: true}
		switch ev {
		case evaluationJustAbove, evaluationJustBelow:
			r.value.coefficient = near.coefficient
			r.value.exponent = near.exponent
			if j := k - decimalDigitCount128(r.value.coefficient); j > 0 {
				r.value.coefficient, _ = multiplyUnsigned128(r.value.coefficient, powerOfTen128(j))
				r.value.exponent -= j
			}
			if ev == evaluationJustBelow {
				r.value.coefficient = subtractUnsigned128(r.value.coefficient, unsignedInt128{lo: 1})
			}
		case evaluationOverflow:
			r.value.coefficient = unsignedInt128{lo: 1}
			r.value.exponent = farExponent
		case evaluationUnderflow:
			r.value.coefficient = unsignedInt128{lo: 1}
			r.value.exponent = -farExponent
		default:
			c, q, ok := leadingDecimalDigits(&a, n, x, k)
			if a.overflowed {
				continue
			}
			last.value.coefficient = c
			last.value.exponent = clampExponent(int64(q))
			if !ok {
				continue
			}
			r.value.coefficient = c
			r.value.exponent = q
		}
		r.value.exponent = clampExponent(int64(r.value.exponent))
		return r
	}
}

// MARK: - pown and compound

// multiPrecisionPown128 (Go's pownDec) returns pown(x, n) = x^n for decimal128: x is
// the unpacked operand, not a NaN unless n is 0.
func multiPrecisionPown128(x unpackedDecimal, n int64) unroundedResult {
	neg := x.negative && n&1 != 0
	if n == 0 {
		return oneResult()
	}
	if isZeroOperand(x) {
		if n < 0 {
			return infinityResult(neg)
		}
		return zeroResult(neg, multiplyExponent(x.exponent, n))
	}
	if x.kind == unpackedInfinity {
		if n < 0 {
			return zeroResult(neg, 0)
		}
		return infinityResult(neg)
	}
	c, e := stripOperandTrailingZeros(x)
	if N, exp, ok := exactPower(c, e, n); ok {
		return exactResult(neg, N, exp, multiplyExponent(x.exponent, n))
	}
	kind := evaluatePowerByLog
	if n <= maxPowerBySquaring && n >= -maxPowerBySquaring {
		kind = evaluatePowerBySquaring
	}
	v := elementaryEvaluation{kind: kind, baseCoefficient: c, baseExponent: e, power: n}
	return evaluateWithRisingPrecision(neg, unpackedDecimal{}, &v)
}

// multiPrecisionCompound128 (Go's compoundDec) returns compound(x, n) = (1+x)^n for
// decimal128: x is the unpacked operand, not a NaN unless n is 0.
func multiPrecisionCompound128(x unpackedDecimal, n int64) unroundedResult {
	if x.kind == unpackedNaN {
		return oneResult() // n is 0
	}
	if x.kind == unpackedInfinity {
		switch {
		case x.negative:
			return nanResult()
		case n == 0:
			return oneResult()
		case n < 0:
			return zeroResult(false, 0)
		}
		return infinityResult(false)
	}
	if isZeroOperand(x) || n == 0 {
		if x.negative && !isZeroOperand(x) {
			c, e := stripOperandTrailingZeros(x)
			if !isBelowOne(c, e) && !isExactlyOne(c, e) {
				return nanResult() // x < -1, even for n = 0
			}
		}
		return oneResult()
	}
	c, e := stripOperandTrailingZeros(x)
	if x.negative && !isBelowOne(c, e) {
		if !isExactlyOne(c, e) {
			return nanResult() // x < -1
		}
		if n < 0 {
			return infinityResult(false) // 0^n, a division by zero
		}
		// An exact zero: the preferred exponent floor(n * min(0, Q(x))) (IEEE 754-2019
		// 9.2.2). Go returns +0E+0 here; fixed there too.
		return zeroResult(false, multiplyExponent(min(x.exponent, 0), n))
	}
	b, eb, shortB := onePlusOperand(x)
	if shortB {
		if N, exp, ok := exactPower(b, eb, n); ok {
			return exactResult(false, N, exp, multiplyExponent(min(x.exponent, 0), n))
		}
	}
	if shortB && n <= maxPowerBySquaring && n >= -maxPowerBySquaring {
		v := elementaryEvaluation{kind: evaluatePowerBySquaring, baseCoefficient: b, baseExponent: eb, power: n}
		return evaluateWithRisingPrecision(false, unpackedDecimal{}, &v)
	}
	if shortB || e < 0 {
		v := elementaryEvaluation{kind: evaluateCompoundByLog, power: n, compoundOperand: x}
		return evaluateWithRisingPrecision(false, unpackedDecimal{}, &v)
	}
	// x is 10^37 or more: the result is x^n, a little more or less of it.
	N, exp, exact := exactPower(c, e, n)
	an := uint64(n)
	if n < 0 {
		an = -an
	}
	bit := bits.Len64(an) + 1 - 3*(decimalDigitCount128(c)-1+e)
	near := unpackedDecimal{coefficient: N, exponent: clampExponent(exp)}
	v := elementaryEvaluation{kind: evaluateCompoundOfHuge, baseCoefficient: c, baseExponent: e, power: n,
		compoundOperand: x, farBit: bit, farExact: exact}
	return evaluateWithRisingPrecision(false, near, &v)
}

// MARK: - exp, exp10, log, log10, rootn and pow

// rootUnsigned128 (Go's rootU) returns the integer u with u^n == a, if there is one,
// for n >= 1.
func rootUnsigned128(a unsignedInt128, n uint) (unsignedInt128, bool) {
	if n == 1 || isOneUnsigned128(a) {
		return a, true
	}
	if n >= 128 {
		return unsignedInt128{}, false // 2^128 is too large already
	}
	// The root has at most ceil(128/n) bits; find it a bit at a time.
	var u unsignedInt128
	for b := (127/int(n) + 1) - 1; b >= 0; b-- {
		t := u
		if b >= 64 {
			t.hi |= 1 << uint(b-64)
		} else {
			t.lo |= 1 << uint(b)
		}
		if p, ok := powerUnsigned128(t, n); ok && compareUnsigned128(p, a) <= 0 {
			u = t
		}
	}
	p, ok := powerUnsigned128(u, n)
	return u, ok && compareUnsigned128(p, a) == 0
}

// divideUnsigned128ByPowerOfTen (Go's divPow10U) returns a / 10^k truncated, for k in
// [0, 38], and whether the division is exact.
func divideUnsigned128ByPowerOfTen(a unsignedInt128, k int) (unsignedInt128, bool) {
	exact := true
	for k > 0 {
		j := min(k, 19)
		var r uint64
		a, r = divideUnsigned128ByPowerOfTenWord(a, j)
		exact = exact && r == 0
		k -= j
	}
	return a, exact
}

// floorDivide (Go's floorDiv) returns the floor of a/b.
func floorDivide(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// operandBitsAbove returns a b with |c * 10^e| < 2^b for c not zero: for |x| below 1
// it is at most a few bits above log2|x|.
func operandBitsAbove(c unsignedInt128, e int) int {
	s := int64(decimalDigitCount128(c)) + int64(e) // |x| < 10^s
	if s > 0 {
		return int(min(s*4, farExponent))
	}
	return int(max(s*332/100, -4*farExponent)) + 1 // 332/100 < log2(10)
}

// multiPrecisionExp128 (Go's expDec) returns e^x for a finite x other than zero.
func multiPrecisionExp128(x unpackedDecimal) unroundedResult {
	c, e := stripOperandTrailingZeros(x)
	v := elementaryEvaluation{kind: evaluateExp, baseCoefficient: c, baseExponent: e, negative: x.negative}
	return evaluateWithRisingPrecision(false, unpackedDecimal{}, &v)
}

// multiPrecisionExp10_128 returns 10^x, for a finite x other than zero with |x| <
// 10^6. Not in Go: an integer x gives 1 * 10^x exactly; any other x an irrational
// value.
func multiPrecisionExp10_128(x unpackedDecimal) unroundedResult {
	c, e := stripOperandTrailingZeros(x)
	if e >= 0 {
		k := int64(c.lo) * int64(powerOfTen128(e).lo) // below 10^6
		if x.negative {
			k = -k
		}
		return exactResult(false, unsignedInt128{lo: 1}, k, k)
	}
	v := elementaryEvaluation{kind: evaluateExp10, baseCoefficient: c, baseExponent: e, negative: x.negative}
	return evaluateWithRisingPrecision(false, unpackedDecimal{}, &v)
}

// multiPrecisionLog128 (Go's logDec) returns ln(x), or log10(x) when base10, for a
// finite x above zero.
func multiPrecisionLog128(x unpackedDecimal, base10 bool) unroundedResult {
	c, e := stripOperandTrailingZeros(x)
	if isOneUnsigned128(c) && (base10 || e == 0) {
		// The logarithm of 1 is 0, and log10 of 10^e is e. No other logarithm is
		// rational.
		a := int64(e)
		if e < 0 {
			a = -a
		}
		return exactResult(e < 0, unsignedInt128{lo: uint64(a)}, 0, 0)
	}
	kind := evaluateLog
	if base10 {
		kind = evaluateLog10
	}
	v := elementaryEvaluation{kind: kind, baseCoefficient: c, baseExponent: e}
	return evaluateWithRisingPrecision(isBelowOne(c, e), unpackedDecimal{}, &v)
}

// multiPrecisionExp2_128 returns 2^x, for a finite x that is not a whole number, with
// |x| < 10^6 (Go's expBaseDec with base 2, whose whole numbers are pown). 2^(p/q) for
// q > 1 is irrational.
func multiPrecisionExp2_128(x unpackedDecimal) unroundedResult {
	c, e := stripOperandTrailingZeros(x)
	v := elementaryEvaluation{kind: evaluateExp2, baseCoefficient: c, baseExponent: e, negative: x.negative}
	return evaluateWithRisingPrecision(false, unpackedDecimal{}, &v)
}

// powerOfTwoExponent (C's powerOfTwoExponent) reports whether c * 10^e, c without
// trailing zeros, is 2^k, and returns k.
func powerOfTwoExponent(c unsignedInt128, e int) (int, bool) {
	hiMinus := c.hi
	if c.lo == 0 {
		hiMinus--
	}
	lowPowerOfTwo := c.lo == 0
	if c.hi == 0 {
		lowPowerOfTwo = c.lo&(c.lo-1) == 0
	}
	if e == 0 && c.hi&hiMinus == 0 && lowPowerOfTwo {
		return bitLengthUnsigned128(c) - 1, true
	}
	if e < 0 && -e <= 55 { // 2^e = 5^-e * 10^e
		p, ok := powerUnsigned128(unsignedInt128{lo: 5}, uint(-e))
		if ok && compareUnsigned128(p, c) == 0 {
			return e, true
		}
	}
	return 0, false
}

// multiPrecisionLog2_128 is Go's log2Dec, for a finite x above zero. Only a power of
// two, 2^k, has a rational log2, k.
func multiPrecisionLog2_128(x unpackedDecimal) unroundedResult {
	c, e := stripOperandTrailingZeros(x)
	if k, ok := powerOfTwoExponent(c, e); ok {
		a := int64(k)
		if k < 0 {
			a = -a
		}
		return exactResult(k < 0, unsignedInt128{lo: uint64(a)}, 0, 0)
	}
	v := elementaryEvaluation{kind: evaluateLog2, baseCoefficient: c, baseExponent: e}
	return evaluateWithRisingPrecision(isBelowOne(c, e), unpackedDecimal{}, &v)
}

// multiPrecisionLogOnePlus128 returns ln(1 + x), log2(1 + x) or log10(1 + x) (base 0, 2
// or 10), for a finite x above -1 and not zero. Not in Go. Only 1 + x = 2^k or 10^k
// gives a rational result, k; and 1 + x is then a short decimal.
func multiPrecisionLogOnePlus128(x unpackedDecimal, base int) unroundedResult {
	if base != 0 {
		if b, eb, ok := onePlusOperand(x); ok {
			k := int64(0)
			exact := false
			bhiMinus := b.hi
			if b.lo == 0 {
				bhiMinus--
			}
			lowPowerOfTwo := b.lo == 0
			if b.hi == 0 {
				lowPowerOfTwo = b.lo&(b.lo-1) == 0
			}
			switch {
			case base == 10:
				exact = isOneUnsigned128(b) // 10^eb, eb not 0 as x is not 0
				k = int64(eb)
			case eb == 0 && !isOneUnsigned128(b) && b.hi&bhiMinus == 0 && lowPowerOfTwo:
				exact = true // 2^k, k > 0
				k = int64(bitLengthUnsigned128(b) - 1)
			case eb < 0 && -eb <= 55:
				p, ok := powerUnsigned128(unsignedInt128{lo: 5}, uint(-eb))
				exact = ok && compareUnsigned128(p, b) == 0 // 5^-eb * 10^eb = 2^eb
				k = int64(eb)
			}
			if exact {
				a := k
				if k < 0 {
					a = -k
				}
				return exactResult(k < 0, unsignedInt128{lo: uint64(a)}, 0, 0)
			}
		}
	}
	c, e := stripOperandTrailingZeros(x)
	// The number a result just above or below is: x for a tiny x (base e), k for x =
	// 10^k (base 10).
	near := unpackedDecimal{coefficient: c, exponent: e}
	tenPower := int64(0)
	if base == 10 && !x.negative && isOneUnsigned128(c) && e > 0 {
		tenPower = int64(e)
		near = unpackedDecimal{coefficient: unsignedInt128{lo: uint64(e)}}
	}
	v := elementaryEvaluation{kind: evaluateLogOnePlus, compoundOperand: x, logBase: base,
		operandBitsAbove: operandBitsAbove(c, e), tenPower: tenPower}
	return evaluateWithRisingPrecision(x.negative, near, &v)
}

// multiPrecisionExpMinusOne128 returns e^x - 1, 2^x - 1 or 10^x - 1 (base 0, 2 or 10),
// for a finite x other than zero with |x| < 10^6 (Go's expm1Dec). Only 2^k - 1 and
// 10^k - 1 for an integer k are rational.
func multiPrecisionExpMinusOne128(x unpackedDecimal, base int) unroundedResult {
	base10 := base == 10
	c, e := stripOperandTrailingZeros(x)
	if base == 2 && e >= 0 {
		// 2^k - 1, k = +-c * 10^e below 10^6 in size: exact when short enough. For k > 0
		// it is 2^k - 1, odd; for k < 0 it is -(1 - 2^k) = -(10^-k - 5^-k) * 10^k, ending
		// in a 5.
		k := int64(c.lo) * int64(powerOfTen128(e).lo)
		if !x.negative && k <= 127 {
			var p unsignedInt128
			if k >= 64 {
				p = unsignedInt128{hi: uint64(1) << uint(k-64)}
			} else {
				p = unsignedInt128{lo: uint64(1) << uint(k)}
			}
			return exactResult(false, subtractUnsigned128(p, unsignedInt128{lo: 1}), 0, 0)
		}
		if x.negative && k <= 38 {
			five, _ := powerUnsigned128(unsignedInt128{lo: 5}, uint(k))
			return exactResult(true, subtractUnsigned128(powerOfTen128(int(k)), five), -k, 0)
		}
	}
	if base10 && e >= 0 {
		k := int64(c.lo) * int64(powerOfTen128(e).lo) // 0 < |k| < 10^6
		nines := subtractUnsigned128(powerOfTen128(int(min(k, 37))), unsignedInt128{lo: 1})
		if x.negative {
			// 10^-|k| - 1 = -(0.99...9, |k| nines)
			if k <= 37 {
				return exactResult(true, nines, -k, -k)
			}
			nines = subtractUnsigned128(powerOfTen128(37), unsignedInt128{lo: 1})
			return unroundedResult{value: unpackedDecimal{negative: true, coefficient: nines, exponent: -37}, sticky: true}
		}
		if k <= 37 {
			return exactResult(false, nines, 0, 0) // 99...9, k nines
		}
		return unroundedResult{value: unpackedDecimal{coefficient: nines, exponent: clampExponent(k - 37)}, sticky: true}
	}
	// The number a result just above or below is: x for a tiny x (base e), else 1 (b^x -
	// 1 for a large negative x is -1 and a little).
	near := unpackedDecimal{}
	if base == 0 && isBelowOne(c, e) {
		near = unpackedDecimal{coefficient: c, exponent: e}
	}
	v := elementaryEvaluation{kind: evaluateExpMinusOne, baseCoefficient: c, baseExponent: e,
		negative: x.negative, logBase: base, operandBitsAbove: operandBitsAbove(c, e)}
	return evaluateWithRisingPrecision(x.negative, near, &v)
}

// multiPrecisionRootn128 (Go's rootnDec) returns the nth root of x, for a finite x
// other than zero, n not zero, and x above zero unless n is odd.
func multiPrecisionRootn128(x unpackedDecimal, n int64) unroundedResult {
	neg := x.negative && n&1 != 0
	c, e := stripOperandTrailingZeros(x)
	a := uint64(n)
	if n < 0 {
		a = -a
	}
	if e == 0 || (a <= farExponent && int64(e)%int64(a) == 0) {
		// The root is rational only if c is an nth power and the exponent a multiple of
		// n: c has no trailing zeros, so neither has an nth power it might be.
		root := uint(a)
		if a > 128 {
			root = 128
		}
		if u, ok := rootUnsigned128(c, root); ok {
			sgn := int64(1)
			if n < 0 {
				sgn = -1
			}
			q := 0
			if e != 0 {
				q = e / int(a)
			}
			if N, exp, ok := exactPower(u, q, sgn); ok {
				return exactResult(neg, N, exp, floorDivide(int64(x.exponent), n))
			}
		}
	}
	v := elementaryEvaluation{kind: evaluateRootn, baseCoefficient: c, baseExponent: e, power: n}
	return evaluateWithRisingPrecision(neg, unpackedDecimal{}, &v)
}

// multiPrecisionPreferredPowerExponent returns floor(y * q), the preferred exponent of
// an exact pow(x, y) or powr(x, y) for q = Q(x) (IEEE 754-2019 9.2.2), for a finite y;
// beyond +-2^24 it is +-2^24 or so, past every exponent.
func multiPrecisionPreferredPowerExponent(y unpackedDecimal, q int) int64 {
	return preferredPowerExponent(y, q)
}

// preferredPowerExponent (Go's prefPow) returns floor(y * q), the preferred exponent
// of an exact x^y where q is the exponent of x, limited to +-farExp.
func preferredPowerExponent(y unpackedDecimal, q int) int64 {
	a := int64(q)
	neg := y.negative != (a < 0)
	if a < 0 {
		a = -a
	}
	m, ok := multiplyUnsigned128(y.coefficient, unsignedInt128{lo: uint64(a)})
	exact := true
	switch {
	case ok && isZeroUnsigned128(m):
		// 0
	case !ok || (y.exponent > 0 && !isZeroUnsigned128(m) &&
		(y.exponent > 7 || m.hi != 0 || m.lo >= farExponent)):
		m = unsignedInt128{lo: farExponent}
	case y.exponent > 0:
		m, _ = multiplyUnsigned128(m, powerOfTen128(y.exponent))
	case y.exponent < -38:
		exact = isZeroUnsigned128(m)
		m = unsignedInt128{}
	case y.exponent < 0:
		m, exact = divideUnsigned128ByPowerOfTen(m, -y.exponent)
	}
	v := int64(farExponent)
	if m.hi == 0 && m.lo < farExponent {
		v = int64(m.lo)
	}
	if neg {
		v = -v
		if !exact {
			v--
		}
	}
	return v
}

// multiPrecisionPow128 (Go's powDec) returns x^y from the point where x is finite and
// not zero, positive unless y is an integer, and y is finite, not zero, and not an
// integer within +-2^62 (those go to pown, as in Go).
func multiPrecisionPow128(x, y unpackedDecimal) unroundedResult {
	cx, ex := stripOperandTrailingZeros(x)
	cy, ey := stripOperandTrailingZeros(y)
	yInt, yOdd := ey >= 0, ey == 0 && cy.lo&1 != 0
	if yInt && ey <= 18 {
		if v, fits := multiplyUnsigned128(cy, powerOfTen128(ey)); fits && v.hi == 0 && v.lo < 1<<62 {
			yn := int64(v.lo)
			if y.negative {
				yn = -yn
			}
			return multiPrecisionPown128(x, yn)
		}
	}
	neg := x.negative && yOdd
	pref := preferredPowerExponent(y, x.exponent)
	if isOneUnsigned128(cx) {
		// x is 10^ex, and x^y is 10^(ex * y): exact if that exponent is an integer, and
		// irrational if not.
		a := int64(ex)
		if ex < 0 {
			a = -a
		}
		if a == 0 {
			return exactResult(neg, unsignedInt128{lo: 1}, 0, pref) // |x| is 1
		}
		m, ok := multiplyUnsigned128(cy, unsignedInt128{lo: uint64(a)})
		if ey > 0 {
			m = unsignedInt128{lo: farExponent}
			ok = true
		} else if ey < 0 {
			ok = ok && -ey <= 38
			if ok {
				m, ok = divideUnsigned128ByPowerOfTen(m, -ey)
			}
		}
		if ok {
			exp := int64(farExponent)
			if m.hi == 0 && m.lo < farExponent {
				exp = int64(m.lo)
			}
			if (ex < 0) != y.negative {
				exp = -exp
			}
			return exactResult(neg, unsignedInt128{lo: 1}, exp, pref)
		}
	} else if !yInt {
		// y is p/q in lowest terms with q > 1 a divisor of 10^-ey, and x^y is rational
		// only if x is the qth power of a rational: cx = u^q and q divides ex. Then x^y
		// = (u * 10^(ex/q))^p.
		v5 := 0
		for t := cy; ; v5++ {
			q, r := divideUnsigned128ByWord(t, 5)
			if r != 0 {
				break
			}
			t = q
		}
		v2 := 64 + bits.TrailingZeros64(cy.hi)
		if cy.lo != 0 {
			v2 = bits.TrailingZeros64(cy.lo)
		}
		a, b := int(max(int64(-ey-v2), 0)), int(max(int64(-ey-v5), 0))
		if a <= 6 && b <= 2 {
			q := int64(1) << uint(a)
			for i := 0; i < b; i++ {
				q *= 5
			}
			if q <= 127 && int64(ex)%q == 0 {
				if u, ok := rootUnsigned128(cx, uint(q)); ok {
					// p = cy / (2^(-ey-a) * 5^(-ey-b)), an exact division.
					p := cy
					s := uint(-ey - a)
					if s >= 64 {
						p = unsignedInt128{lo: p.hi >> (s - 64)}
					} else if s > 0 {
						p = unsignedInt128{lo: p.lo>>s | p.hi<<(64-s), hi: p.hi >> s}
					}
					for i := -ey - b; i > 0; i-- {
						p, _ = divideUnsigned128ByWord(p, 5)
					}
					if p.hi == 0 && p.lo <= 1<<31 {
						pn := int64(p.lo)
						if y.negative {
							pn = -pn
						}
						if N, exp, ok := exactPower(u, int(int64(ex)/q), pn); ok {
							return exactResult(false, N, exp, pref)
						}
					}
				}
			}
		}
	}
	v := elementaryEvaluation{kind: evaluatePow, baseCoefficient: cx, baseExponent: ex, negative: y.negative,
		exponentCoefficient: cy, exponentExponent: ey}
	return evaluateWithRisingPrecision(neg, unpackedDecimal{}, &v)
}

// MARK: - To and from decimal128

// unpackedFromD128 returns the finite or infinite x unpacked.
func unpackedFromD128(x d128) unpackedDecimal {
	d := unpackedDecimal{negative: d128_signFlag(x)}
	if d128_isINF(x) {
		d.kind = unpackedInfinity
		return d
	}
	c := d128_u128(x)
	d.coefficient = unsignedInt128{lo: uint64(c.dw0), hi: uint64(c.dw1)}
	d.exponent = d128_qExp(x)
	return d
}

// roundUnroundedResult_ctxnull rounds a finite r into decimal128 with the rounding
// direction, raising inexact, overflow and underflow as they apply. r carries 37 digits
// and sticky when inexact, so the rounding drops at least three digits and the
// fraction below the last only breaks a tie among them.
func roundUnroundedResult_ctxnull(r unroundedResult, rounding round, ctxnull *context) d128 {
	c := fromLoHi_128_64x64(int64(r.value.coefficient.lo), int64(r.value.coefficient.hi))
	residue := const_RESIDUE_EXACT
	if r.sticky {
		residue = const_RESIDUE_LT_HALF
	}
	return finalize_128_ctxnull(r.value.negative, r.value.exponent, c, residue, rounding, ctxnull)
}
