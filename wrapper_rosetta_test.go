package decimal128

import (
	"encoding"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

// WrapperRosetta: the same conformance corpora, driven entirely through the
// public Decimal128 / Context API, confirming the wrapper forwards to the engine
// correctly. Result equality is checked bitwise via the canonical DPD encoding
// (a public method), and raised exceptions via Context.RaisedFlags — so the
// operation under test only ever touches the public surface.
//
// Every op the core runner dispatches has a case here
// (WrapperDispatchCoverageWorkOrder.md WC-1). Flag-free public forms are checked
// by value only, as Swift's wrapper does.

// decodeOperandWrapper decodes a corpus operand into a Decimal128 through the
// public constructors (DPD/BID interchange for hex, ParseOrNaN for decimals).
func decodeOperandWrapper(s string) Decimal128 {
	if s == "#" || s == "S" {
		// dectest's bare "#" and fptest's "S" both denote a signaling NaN operand.
		return SignalingNaN()
	}
	if s == "Q" {
		// fptest's quiet-NaN operand spelling.
		return NaN()
	}
	if len(s) > 0 {
		if s[0] == '#' {
			if u, ok := dpd128ParseDecTestHex(s); ok {
				return FromDPD128(uint64(u.dw1), uint64(u.dw0))
			}
		} else if s[0] == '[' {
			if u, ok := bid128ParseIntelHex(s); ok {
				return FromBID128(uint64(u.dw1), uint64(u.dw0))
			}
		}
	}
	return ParseOrNaN(s)
}

// dpdEqual reports bitwise equality via the canonical DPD interchange pattern.
func dpdEqual(a, b Decimal128) bool {
	ah, al := a.DPD128()
	bh, bl := b.DPD128()
	return ah == bh && al == bl
}

// wrapperFlagLetters renders RaisedFlags in the corpus xuozi order.
func wrapperFlagLetters(f Flags) string {
	var b []byte
	if f.Has(FlagInexact) {
		b = append(b, 'x')
	}
	if f.Has(FlagUnderflow) {
		b = append(b, 'u')
	}
	if f.Has(FlagOverflow) {
		b = append(b, 'o')
	}
	if f.Has(FlagDivisionByZero) {
		b = append(b, 'z')
	}
	if f.Has(FlagInvalidOperation) {
		b = append(b, 'i')
	}
	return string(b)
}

// tokenToRounding maps a corpus rounding token to a public Rounding; ok is false
// for directions decimal128 cannot represent (up/half_up/...).
func tokenToRounding(tok string) (Rounding, bool) {
	switch tok {
	case "TIES_TO_EVEN":
		return TiesToEven, true
	case "TIES_TO_AWAY":
		return TiesToAway, true
	case "TOWARD_ZERO":
		return TowardZero, true
	case "TOWARD_POSITIVE":
		return TowardPositive, true
	case "TOWARD_NEGATIVE":
		return TowardNegative, true
	case "AWAY_FROM_ZERO":
		return AwayFromZero, true
	case "05_UP":
		return Round05Up, true
	default:
		return 0, false
	}
}

func wrapCheck(c *rosettaCase, ctx *Context, got Decimal128) (outcome, string) {
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	if c.src == srcFptest {
		return wrapCheckFptest(c, flags, got)
	}
	if c.src == srcCairo {
		return wrapCheckCairo(c, flags, got)
	}
	want := decodeOperandWrapper(c.result)
	if c.src == srcIntel {
		want = intelNormalizeWant(c, want)
	}
	if dpdEqual(got, want) && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s flags=%q want %s flags=%q",
		got.Text(StyleCoefficientExponent), flags,
		want.Text(StyleCoefficientExponent), c.expectedFlags)
}

// intelNormalizeWant applies the Intel result-normalization (NaN cohort choice
// for binary/ternary ops, min/max cohort selection) to the expected value before
// the bitwise compare, reusing the core runner's intelNanBinary / intelNanTernary
// / intelNumber by reference (WrapperIntelNormalizeWorkOrder.md WN-2). Values
// cross the boundary through the public BID interchange encoding (BID128 /
// FromBID128), never the wrapper's stored rep; only the expected value changes.
// Mirrors the c.src == srcIntel branches in the core harness's checkBinaryCtx /
// checkTernaryCtx / checkMinMaxNumber.
func intelNormalizeWant(c *rosettaCase, want Decimal128) Decimal128 {
	switch len(c.operands) {
	case 2:
		o1 := bidToCore(decodeOperandWrapper(c.operands[0]))
		o2 := bidToCore(decodeOperandWrapper(c.operands[1]))
		w := intelNanBinary(o1, o2, bidToCore(want))
		if isMinMaxOp(c.operation) {
			w = intelNumber(o1, o2, w, strings.Contains(c.operation, "max"))
		}
		return coreToBid(w)
	case 3:
		o1 := bidToCore(decodeOperandWrapper(c.operands[0]))
		o2 := bidToCore(decodeOperandWrapper(c.operands[1]))
		o3 := bidToCore(decodeOperandWrapper(c.operands[2]))
		return coreToBid(intelNanTernary(o1, o2, o3, bidToCore(want)))
	default:
		return want
	}
}

// bidToCore / coreToBid move a value across the wrapper boundary through its
// public BID128 encoding, for the Intel expectation-normalize only.
func bidToCore(v Decimal128) d128 {
	hi, lo := v.BID128()
	return d128_from_bid128(u128{int64(lo), int64(hi)})
}

func coreToBid(x d128) Decimal128 {
	u := d128_to_bid128(x)
	return FromBID128(uint64(u.dw1), uint64(u.dw0))
}

// isMinMaxOp reports whether op is one of the canonical min/max tokens (the
// NaN-as-missing "Number" family that carries the Intel cohort-selection rule).
func isMinMaxOp(op string) bool {
	switch op {
	case "min", "max", "minmag", "maxmag":
		return true
	default:
		return false
	}
}

// fmsAddendPublic is the public-API fmsAddend: -c, or c itself when c is a NaN.
func fmsAddendPublic(c Decimal128) Decimal128 {
	if c.IsNaN() {
		return c
	}
	return c.Neg()
}

// wrapCheckCairo: cairo results are cohort-exact, so compare the BID128
// pattern against the core runner's decode of the expected, and every flag
// including `u` (CairoVectorsWorkOrder.md C-6, D-2 (a)). A trap column or `#`
// result is a failure (C-3), as in the core runner.
func wrapCheckCairo(c *rosettaCase, flags string, got Decimal128) (outcome, string) {
	if q := cairoQuirk(c); q != "" {
		return outFail, q
	}
	want := cairoExpectedBID(c.result)
	gh, gl := got.BID128()
	wh, wl := want.BID128()
	if gh == wh && gl == wl && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s flags=%q want %s flags=%q",
		got.Text(StyleCoefficientExponent), flags, c.result, c.expectedFlags)
}

// wrapCheckFptest compares against an fptest expected result: a raw cohort form
// (`+coeff e exp`) or a special (Q/S/+inf/-inf/#). A "#" result is a don't-care
// value (flags only). A trap-enabled overflow/underflow line is un-wrapped with
// the core runner's fptestTrapUnwrapPublic and asserted by value only
// (WrapperSkipParityWorkOrder.md WS-1/WS-2). Flags are u-stripped on both sides
// (fptest's tininess-before-rounding underflow convention differs from ours).
// Mirrors the Swift wrapper compareFptest.
func wrapCheckFptest(c *rosettaCase, flags string, got Decimal128) (outcome, string) {
	if c.result == "#" {
		if fptestFlagsMatch(flags, c.expectedFlags) {
			return outPass, ""
		}
		return outFail, fmt.Sprintf("flags got %q want %q (u-stripped)", flags, c.expectedFlags)
	}
	valueOK := fptestValueMatch(c.result, got)
	if !valueOK && c.traps != "" {
		if want, err := Parse(fptestToCoefExp(c.result)); err == nil {
			if unwrapped, ok := fptestTrapUnwrapPublic(c, got, want, strings.Contains(flags, "o")); ok {
				if unwrapped == got {
					return outPass, ""
				}
				return outFail, fmt.Sprintf("trap-unwrap mismatch: got %s want %s",
					got.Text(StyleCoefficientExponent), unwrapped.Text(StyleCoefficientExponent))
			}
		}
	}
	if valueOK && fptestFlagsMatch(flags, c.expectedFlags) {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s flags=%q want %s→%s flags=%q",
		got.Text(StyleCoefficientExponent), flags,
		c.result, fptestToCoefExp(c.result), c.expectedFlags)
}

// fptestValueMatch reports whether got matches the fptest expected token.
func fptestValueMatch(exp string, got Decimal128) bool {
	switch {
	case strings.HasPrefix(exp, "Q"):
		return got.IsNaN() && !got.IsSignalingNaN()
	case strings.HasPrefix(exp, "S"):
		return got.IsSignalingNaN()
	case exp == "+inf":
		return got.IsInf() && !got.Signbit()
	case exp == "-inf":
		return got.IsInf() && got.Signbit()
	default:
		return fptestToCoefExp(exp) == got.Text(StyleCoefficientExponent)
	}
}

// fptestToCoefExp converts an fptest finite result (`+coeff e exp`) to our
// StyleCoefficientExponent spelling: drop the coefficient '+', uppercase 'e'→'E',
// and sign a non-negative exponent with '+' (which our format always emits;
// fptest omits it).
func fptestToCoefExp(s string) string {
	t := strings.ToUpper(s)
	t = strings.TrimPrefix(t, "+")
	if i := strings.IndexByte(t, 'E'); i >= 0 && i+1 < len(t) {
		if t[i+1] != '-' && t[i+1] != '+' {
			t = t[:i+1] + "+" + t[i+1:]
		}
	}
	return t
}

// fptestFlagsMatch compares raised-exception letters with fptest's expectation,
// stripping the underflow flag from both sides — but our library must not report
// underflow that fptest did not (fptest detects tininess before rounding). Mirrors
// the C# verifyFptestFlags.
func fptestFlagsMatch(obs, exp string) bool {
	if strings.Contains(obs, "u") && !strings.Contains(exp, "u") {
		return false
	}
	return removeFlagChar(obs, 'u') == removeFlagChar(exp, 'u')
}

func removeFlagChar(s string, ch byte) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] != ch {
			b = append(b, s[i])
		}
	}
	return string(b)
}

func wrapBinaryCtx(c *rosettaCase, op func(*Context, Decimal128, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	return wrapCheck(c, ctx, op(ctx, decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1])))
}

func wrapUnaryCtx(c *rosettaCase, op func(*Context, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	return wrapCheck(c, ctx, op(ctx, decodeOperandWrapper(c.operands[0])))
}

// The *CtxRnd helpers run a rounding-bearing math op through BOTH the Context
// (_ctx, flag-tracking) and the Rounding (_rnd, flag-free) public surfaces and
// require the two bit-identical (they forward to the same core body). The
// Context result then carries the usual value/flags check. This validates the
// flag-free math surface from the shared corpus with no new vectors.

func rndDivergence(ctxRes, rndRes Decimal128) (outcome, string, bool) {
	if !dpdEqual(ctxRes, rndRes) {
		return outFail, fmt.Sprintf("_rnd vs _ctx diverge: got %s want %s",
			rndRes.Text(StyleCoefficientExponent), ctxRes.Text(StyleCoefficientExponent)), true
	}
	return outPass, "", false
}

func wrapUnaryCtxRnd(c *rosettaCase, ctxOp func(*Context, Decimal128) Decimal128, rndOp func(Rounding, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	x := decodeOperandWrapper(c.operands[0])
	ctxRes := ctxOp(ctx, x)
	if o, diag, bad := rndDivergence(ctxRes, rndOp(rnd, x)); bad {
		return o, diag
	}
	return wrapCheck(c, ctx, ctxRes)
}

func wrapBinaryCtxRnd(c *rosettaCase, ctxOp func(*Context, Decimal128, Decimal128) Decimal128, rndOp func(Rounding, Decimal128, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	a, b := decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1])
	ctxRes := ctxOp(ctx, a, b)
	if o, diag, bad := rndDivergence(ctxRes, rndOp(rnd, a, b)); bad {
		return o, diag
	}
	return wrapCheck(c, ctx, ctxRes)
}

func wrapTernaryCtxRnd(c *rosettaCase, ctxOp func(*Context, Decimal128, Decimal128, Decimal128) Decimal128, rndOp func(Rounding, Decimal128, Decimal128, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 3 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	a, b, cc := decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1]), decodeOperandWrapper(c.operands[2])
	ctxRes := ctxOp(ctx, a, b, cc)
	if o, diag, bad := rndDivergence(ctxRes, rndOp(rnd, a, b, cc)); bad {
		return o, diag
	}
	return wrapCheck(c, ctx, ctxRes)
}

func wrapIntCtxRnd(c *rosettaCase, ctxOp func(*Context, Decimal128, int) Decimal128, rndOp func(Rounding, Decimal128, int) Decimal128) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	n, err := strconv.Atoi(c.operands[1])
	if err != nil {
		return outUnsupported, "non-integer exponent operand"
	}
	ctx := NewContextWithRounding(rnd)
	x := decodeOperandWrapper(c.operands[0])
	ctxRes := ctxOp(ctx, x, n)
	if o, diag, bad := rndDivergence(ctxRes, rndOp(rnd, x, n)); bad {
		return o, diag
	}
	return wrapCheck(c, ctx, ctxRes)
}

func wrapFormat(c *rosettaCase, style Style) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	got := textCheckedAppend(decodeOperandWrapper(c.operands[0]), style)
	if got == c.result && c.expectedFlags == "" {
		return outPass, ""
	}
	return outFail, "got " + got + " want " + c.result
}

// Decimal128 is an encoding.TextAppender.
var _ encoding.TextAppender = Decimal128{}

// textCheckedAppend renders v with Text and also with Append: after a prefix in a
// buffer with room to spare (written in place), and into a nil and a nearly-full
// small buffer (the scratch-and-grow branch); for StyleAutomatic also with
// AppendText (FormatIntoWorkOrder.md Section 2.3). A byte mismatch returns the text
// prefixed with "INTO-MISMATCH:", which fails the case.
func textCheckedAppend(v Decimal128, style Style) string {
	got := v.Text(style)
	roomy := v.Append(append(make([]byte, 0, 80), "ab"...), style)
	grown := v.Append(nil, style)
	small := v.Append(append(make([]byte, 0, 8), "abcde"...), style)
	if string(roomy) != "ab"+got || string(grown) != got || string(small) != "abcde"+got {
		return "INTO-MISMATCH:" + got
	}
	if style == StyleAutomatic {
		text, err := v.AppendText([]byte("x"))
		if err != nil || string(text) != "x"+got {
			return "INTO-MISMATCH:" + got
		}
	}
	return got
}

// wrapBinaryBool runs a flag-free two-operand predicate and checks the value
// only.
func wrapBinaryBool(c *rosettaCase, pred func(Decimal128, Decimal128) bool) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	got := "0"
	if pred(decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1])) {
		got = "1"
	}
	if got == c.result {
		return outPass, ""
	}
	return outFail, "got " + got + " want " + c.result
}

// wrapPredCmp evaluates an IEEE comparison predicate two independent ways and
// requires they agree: (1) DERIVE it from the three-way ComparePartial/ComparePartialSignaling
// result — the public reduction the family is defined by, and also the flag
// source (the quiet three-way signals on a signaling-NaN operand, the signaling
// three-way on any NaN operand, accumulated into ctx); and (2) VALIDATE the
// ACTUAL public wrapper predicate method (x.NotGreater(y), ctx.GreaterSignaling(
// x,y), …). The quiet methods live on the value type and are flag-free (the
// three-way call is the sole flag source); the signaling methods live on
// *Context and raise into the same ctx (sticky-OR, so re-raising is harmless).
// The method must equal the derivation; both are then checked against the corpus
// (value + flags). A mismatch is a HARD FAILURE.
func wrapPredCmp(c *rosettaCase, signaling bool) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	x := decodeOperandWrapper(c.operands[0])
	y := decodeOperandWrapper(c.operands[1])
	var cmp Comparison
	if signaling {
		cmp = ctx.ComparePartialSignaling(x, y)
	} else {
		cmp = ctx.ComparePartial(x, y)
	}
	derived := predicateDerived(cmp, c.operation)
	var actual bool
	if signaling {
		actual = signalingPredicate(c.operation, ctx, x, y)
	} else {
		actual = quietPredicate(c.operation, x, y)
	}
	if actual != derived {
		return outFail, fmt.Sprintf("%s: wrapper method = %v but three-way reduction = %v :: %s",
			c.operation, actual, derived, c.text)
	}
	got := "0"
	if actual {
		got = "1"
	}
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	if got == c.result && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s flags=%q want %s flags=%q", got, flags, c.result, c.expectedFlags)
}

// predicateDerived reduces a three-way Comparison to each IEEE comparison
// predicate's boolean (CmpLess = ascending, CmpGreater = descending).
func predicateDerived(cmp Comparison, op string) bool {
	switch op {
	case "d128_isEqual_ctx":
		return cmp == CmpEqual
	case "d128_isNotEqual_ctx":
		return cmp != CmpEqual
	case "d128_isLess_ctx", "d128_isLessSignaling_ctx":
		return cmp == CmpLess
	case "d128_isLessEqual_ctx", "d128_isLessEqualSignaling_ctx":
		return cmp == CmpLess || cmp == CmpEqual
	case "d128_isGreater_ctx", "d128_isGreaterSignaling_ctx":
		return cmp == CmpGreater
	case "d128_isGreaterEqual_ctx", "d128_isGreaterEqualSignaling_ctx":
		return cmp == CmpGreater || cmp == CmpEqual
	case "d128_isNotGreater_ctx", "d128_isNotGreaterSignaling_ctx":
		return cmp != CmpGreater
	case "d128_isNotLess_ctx", "d128_isNotLessSignaling_ctx":
		return cmp != CmpLess
	case "d128_isOrdered_ctx":
		return cmp != CmpUnordered
	case "d128_isUnordered_ctx":
		return cmp == CmpUnordered
	case "d128_isLessUnordered_ctx", "d128_isLessUnorderedSignaling_ctx":
		return cmp == CmpLess || cmp == CmpUnordered
	case "d128_isGreaterUnordered_ctx", "d128_isGreaterUnorderedSignaling_ctx":
		return cmp == CmpGreater || cmp == CmpUnordered
	default:
		return false
	}
}

// quietPredicate calls the actual quiet public wrapper predicate method (value
// type receiver, flag-free) for the given op.
func quietPredicate(op string, x, y Decimal128) bool {
	switch op {
	case "d128_isEqual_ctx":
		return x.Equal(y)
	case "d128_isNotEqual_ctx":
		return x.NotEqual(y)
	case "d128_isLess_ctx":
		return x.Less(y)
	case "d128_isLessEqual_ctx":
		return x.LessOrEqual(y)
	case "d128_isGreater_ctx":
		return x.Greater(y)
	case "d128_isGreaterEqual_ctx":
		return x.GreaterOrEqual(y)
	case "d128_isUnordered_ctx":
		return x.IsUnordered(y)
	case "d128_isNotGreater_ctx":
		return x.NotGreater(y)
	case "d128_isNotLess_ctx":
		return x.NotLess(y)
	case "d128_isOrdered_ctx":
		return x.IsOrdered(y)
	case "d128_isGreaterUnordered_ctx":
		return x.GreaterUnordered(y)
	case "d128_isLessUnordered_ctx":
		return x.LessUnordered(y)
	default:
		return false
	}
}

// signalingPredicate calls the actual signaling public wrapper predicate method
// (*Context receiver, raises InvalidOperation into ctx on any NaN) for the op.
func signalingPredicate(op string, ctx *Context, x, y Decimal128) bool {
	switch op {
	case "d128_isLessSignaling_ctx":
		return ctx.LessSignaling(x, y)
	case "d128_isLessEqualSignaling_ctx":
		return ctx.LessOrEqualSignaling(x, y)
	case "d128_isGreaterSignaling_ctx":
		return ctx.GreaterSignaling(x, y)
	case "d128_isGreaterEqualSignaling_ctx":
		return ctx.GreaterOrEqualSignaling(x, y)
	case "d128_isNotGreaterSignaling_ctx":
		return ctx.NotGreaterSignaling(x, y)
	case "d128_isNotLessSignaling_ctx":
		return ctx.NotLessSignaling(x, y)
	case "d128_isGreaterUnorderedSignaling_ctx":
		return ctx.GreaterUnorderedSignaling(x, y)
	case "d128_isLessUnorderedSignaling_ctx":
		return ctx.LessUnorderedSignaling(x, y)
	default:
		return false
	}
}

// wrapDirectedRound runs the quiet directed round-to-integral. The public form
// is flag-free, so the value only is checked.
func wrapDirectedRound(c *rosettaCase, r Rounding) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	got := r.RoundToIntegral(decodeOperandWrapper(c.operands[0]))
	want := decodeOperandWrapper(c.result)
	if dpdEqual(got, want) {
		return outPass, ""
	}
	return outFail, "got " + got.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

// wrapQuietUnary runs a flag-free unary op (copy, abs, negate, nextUp/nextDown)
// and checks the value only.
func wrapQuietUnary(c *rosettaCase, op func(Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	got := op(decodeOperandWrapper(c.operands[0]))
	want := decodeOperandWrapper(c.result)
	if dpdEqual(got, want) {
		return outPass, ""
	}
	return outFail, "got " + got.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

// wrapQuietBinary runs a flag-free binary op (copySign) and checks the value
// only.
func wrapQuietBinary(c *rosettaCase, op func(Decimal128, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	got := op(decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1]))
	want := decodeOperandWrapper(c.result)
	if dpdEqual(got, want) {
		return outPass, ""
	}
	return outFail, "got " + got.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

// wrapMinMaxNumber runs a min/max "Number" (NaN-as-missing) op. The dectest
// lines where decNumber minNum differs from 754-2019 minimumNumber are in
// resources/rosetta/dectest.skip; the Intel cohort normalization in wrapCheck reconciles the
// equal-value cohort selection.
func wrapMinMaxNumber(c *rosettaCase, op func(*Context, Decimal128, Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	x := decodeOperandWrapper(c.operands[0])
	y := decodeOperandWrapper(c.operands[1])
	ctx := NewContextWithRounding(rnd)
	return wrapCheck(c, ctx, op(ctx, x, y))
}

// wrapScaleB runs scaleB through the public Context.ScaleB, whose scale is an
// int. decTest's decimal second operands that are not integers in range are in
// resources/rosetta/dectest.skip.
func wrapScaleB(c *rosettaCase) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	n, err := strconv.Atoi(c.operands[1])
	if err != nil {
		return outUnsupported, "non-integer scaleB argument"
	}
	ctx := NewContextWithRounding(rnd)
	return wrapCheck(c, ctx, ctx.ScaleB(decodeOperandWrapper(c.operands[0]), n))
}

// wrapFromWord64 runs a decimal64->decimal128 widening decode (FromBID64/
// FromDPD64) through the public API. The operand is a 16-hex 64-bit word (parsed
// op-specifically, NOT via decodeOperandWrapper); the exact-subset decode never
// rounds or signals, so no flags are expected. Compared bitwise via DPD.
func wrapFromWord64(c *rosettaCase, op func(uint64) Decimal128) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	if c.expectedFlags != "" {
		return outUnsupported, "quiet decode cannot track flags"
	}
	got := op(parseWord64(c.operands[0]))
	want := decodeOperandWrapper(c.result)
	if dpdEqual(got, want) {
		return outPass, ""
	}
	return outFail, "got " + got.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

// wrapParse runs the public failable Parse (strict; a value OR a non-nil error).
// Native-only: the operand is the RAW string (NOT decodeOperandWrapper). A `FAIL`
// result asserts Parse returns an error (unconditional pass on error, hard fail
// if it unexpectedly succeeds); otherwise the parsed value is compared bitwise
// (via DPD) against the expected. The strict parse is flag-free.
func wrapParse(c *rosettaCase) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	v, err := Parse(c.operands[0])
	if c.result == "FAIL" {
		if err != nil {
			return outPass, ""
		}
		return outFail, "d128_parse: '" + c.operands[0] + "' should have failed to parse"
	}
	if err != nil {
		return outFail, "d128_parse: '" + c.operands[0] + "' unexpectedly failed to parse"
	}
	want := decodeOperandWrapper(c.result)
	if dpdEqual(v, want) {
		return outPass, ""
	}
	return outFail, "got " + v.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

func wrapPredicate(c *rosettaCase, pred func(Decimal128) bool) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	got := "0"
	if pred(decodeOperandWrapper(c.operands[0])) {
		got = "1"
	}
	if got == c.result {
		return outPass, ""
	}
	return outFail, "got " + got + " want " + c.result
}

// wrapValueOnly runs a unary op whose dectest form signals where the public form
// does not (abs, minus), comparing the value only, as the core runner does.
func wrapValueOnly(c *rosettaCase, op func(Decimal128) Decimal128) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	got := op(decodeOperandWrapper(c.operands[0]))
	want := decodeOperandWrapper(c.result)
	if dpdEqual(got, want) {
		return outPass, ""
	}
	return outFail, "got " + got.Text(StyleCoefficientExponent) + " want " + want.Text(StyleCoefficientExponent)
}

// wrapDectestFormat runs dectest toSci / toEng: the operand is parsed in the
// case's context (rounding to 34 digits, raising flags), then rendered.
func wrapDectestFormat(c *rosettaCase, style Style) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	got := textCheckedAppend(ctx.ParseOrNaN(c.operands[0]), style)
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	if got == c.result && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s flags=%q want %s flags=%q", got, flags, c.result, c.expectedFlags)
}

// wrapApply handles dectest apply: a "#…" result tests the DPD encoder,
// otherwise it is a decode → string round trip.
func wrapApply(c *rosettaCase) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	val := decodeOperandWrapper(c.operands[0])
	if strings.HasPrefix(c.result, "#") {
		hi, lo := val.DPD128()
		got := fmt.Sprintf("#%016X%016X", hi, lo)
		if strings.EqualFold(got, c.result) {
			return outPass, ""
		}
		return outFail, "encode got " + got + " want " + c.result
	}
	got := val.Text(StyleAutomatic)
	if got == c.result {
		return outPass, ""
	}
	return outFail, "decode got " + got + " want " + c.result
}

// decNumber class strings indexed by DecimalClass.
var wrapperClassStrings = [...]string{
	ClassSignalingNaN:      "sNaN",
	ClassQuietNaN:          "NaN",
	ClassNegativeInfinity:  "-Infinity",
	ClassNegativeNormal:    "-Normal",
	ClassNegativeSubnormal: "-Subnormal",
	ClassNegativeZero:      "-Zero",
	ClassPositiveZero:      "+Zero",
	ClassPositiveSubnormal: "+Subnormal",
	ClassPositiveNormal:    "+Normal",
	ClassPositiveInfinity:  "+Infinity",
}

// wrapClass runs §5.7.2 class through DecimalClass: dectest gives decNumber's
// class name, Intel the numeric class code.
func wrapClass(c *rosettaCase) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	cls := decodeOperandWrapper(c.operands[0]).DecimalClass()
	var got string
	if c.src == srcIntel {
		got = strconv.Itoa(int(cls))
	} else {
		got = wrapperClassStrings[cls]
	}
	if got == c.result && c.expectedFlags == "" {
		return outPass, ""
	}
	return outFail, "got " + got + " want " + c.result
}

// wrapQuantExp runs Intel's quantexp through Context.QuantumExponent. The
// non-finite sentinel is the platform int min; Intel records the 32-bit one.
func wrapQuantExp(c *rosettaCase) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	ctx := NewContextWithRounding(rnd)
	got := ctx.QuantumExponent(decodeOperandWrapper(c.operands[0]))
	if got == math.MinInt {
		got = math.MinInt32
	}
	expected, err := strconv.Atoi(c.result)
	if err != nil {
		return outUnsupported, "non-integer quantexp result"
	}
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	if got == expected && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %d flags=%q want %d flags=%q", got, flags, expected, c.expectedFlags)
}

// wrapToInt64 runs a directed convert-to-int64 op through Context.ToInt64 /
// ToInt64Exact, the direction carried by the context's rounding. An expected
// value that does not parse is Intel's invalid sentinel, math.MinInt64.
func wrapToInt64(c *rosettaCase, dir Rounding, exact bool) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	ctx := NewContextWithRounding(dir)
	x := decodeOperandWrapper(c.operands[0])
	var got int64
	if exact {
		got = ctx.ToInt64Exact(x)
	} else {
		got = ctx.ToInt64(x)
	}
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	expected, err := strconv.ParseInt(c.result, 10, 64)
	if err != nil {
		expected = math.MinInt64
	}
	if got == expected && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %d flags=%q want %d flags=%q", got, flags, expected, c.expectedFlags)
}

// wrapCompareTotal runs comparetotal / comparetotmag through the public
// TotalOrder forms. totalOrder never signals, so the expected flags are empty.
func wrapCompareTotal(c *rosettaCase, op func(Decimal128, Decimal128) Comparison) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	var got string
	switch op(decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1])) {
	case CmpLess:
		got = "-1"
	case CmpGreater:
		got = "1"
	default:
		got = "0"
	}
	if got == c.result && c.expectedFlags == "" {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %s want %s flags=%q", got, c.result, c.expectedFlags)
}

// wrapToUInt64 runs a directed convert-to-uint64 op through the PUBLIC Context
// receiver form. The DIRECTION is fixed by the operation (dir), driven through the
// public surface by setting the context's rounding; the corpus rounding token is
// irrelevant (the directed conversion ignores it). exact selects the
// inexact-signaling form (ToUInt64Exact). The expected value can exceed
// Int64.MaxValue (Intel's 2^63 invalid sentinel), so it is parsed as uint64. On an
// invalid conversion the returned value is implementation-defined -- our wrapper
// returns 0, Intel returns 2^63 -- so once the 'i' flag is raised only the flag is
// checked.
func wrapToUInt64(c *rosettaCase, dir Rounding, exact bool) (outcome, string) {
	if len(c.operands) != 1 {
		return outUnsupported, "bad operand count"
	}
	ctx := NewContextWithRounding(dir)
	x := decodeOperandWrapper(c.operands[0])
	var got uint64
	if exact {
		got = ctx.ToUInt64Exact(x)
	} else {
		got = ctx.ToUInt64(x)
	}
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	expected, err := strconv.ParseUint(c.result, 10, 64)
	if err != nil {
		expected = 0
	}
	invalid := strings.Contains(flags, "i")
	valueOK := (got == expected) || (invalid && got == 0)
	if valueOK && flags == c.expectedFlags {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %d flags=%q want %d flags=%q", got, flags, expected, c.expectedFlags)
}

// dispatchWrapper runs a case through the public API.
func dispatchWrapper(c *rosettaCase) (outcome, string) {
	// Intel lines may carry operands the op ignores (R-7); trim them as the core
	// harness does. The operand-count failure itself is the core runner's job.
	fitOperands(c)
	switch c.operation {
	case "d128_add_ctx", "add":
		return wrapBinaryCtx(c, (*Context).Add)
	case "d128_subtract_ctx", "subtract":
		return wrapBinaryCtx(c, (*Context).Sub)
	case "d128_multiply_ctx", "multiply":
		return wrapBinaryCtx(c, (*Context).Mul)
	case "d128_divide_ctx", "divide":
		return wrapBinaryCtx(c, (*Context).Quo)
	case "d128_fma_ctx", "fma":
		return wrapTernaryCtxRnd(c, (*Context).FMA, Rounding.FMA)
	case "fms":
		// Cairo `*-` (a*b - c), test-only: composed from the public fma with -c,
		// except that a NaN c propagates unchanged (CairoVectorsWorkOrder.md C-4,
		// D-1 (a)). Cross-checked through `_rnd` as the fma arm is.
		return wrapTernaryCtxRnd(c,
			func(ctx *Context, a, b, cc Decimal128) Decimal128 { return ctx.FMA(a, b, fmsAddendPublic(cc)) },
			func(r Rounding, a, b, cc Decimal128) Decimal128 { return r.FMA(a, b, fmsAddendPublic(cc)) })
	case "d128_sqrt_ctx", "squareroot":
		return wrapUnaryCtxRnd(c, (*Context).Sqrt, Rounding.Sqrt)
	case "d128_exp_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Exp, Rounding.Exp)
	case "d128_exp2_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Exp2, Rounding.Exp2)
	case "d128_exp10_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Exp10, Rounding.Exp10)
	case "d128_log_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Log, Rounding.Log)
	case "d128_log2_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Log2, Rounding.Log2)
	case "d128_log10_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Log10, Rounding.Log10)
	case "d128_logp1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Logp1, Rounding.Logp1)
	case "d128_log2p1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Log2p1, Rounding.Log2p1)
	case "d128_log10p1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Log10p1, Rounding.Log10p1)
	case "d128_expm1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Expm1, Rounding.Expm1)
	case "d128_exp2m1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Exp2m1, Rounding.Exp2m1)
	case "d128_exp10m1_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Exp10m1, Rounding.Exp10m1)
	case "d128_rSqrt_ctx":
		return wrapUnaryCtxRnd(c, (*Context).RSqrt, Rounding.RSqrt)
	case "d128_hypot_ctx":
		return wrapBinaryCtxRnd(c, (*Context).Hypot, Rounding.Hypot)
	case "d128_powr_ctx":
		return wrapBinaryCtxRnd(c, (*Context).Powr, Rounding.Powr)
	case "d128_pow_ctx":
		return wrapBinaryCtxRnd(c, (*Context).Pow, Rounding.Pow)
	case "d128_pown_ctx":
		return wrapIntCtxRnd(c, (*Context).Pown, Rounding.Pown)
	case "d128_rootn_ctx":
		return wrapIntCtxRnd(c, (*Context).Rootn, Rounding.Rootn)
	case "d128_compound_ctx":
		return wrapIntCtxRnd(c, (*Context).Compound, Rounding.Compound)
	case "d128_fitsInt64":
		return wrapPredicate(c, Decimal128.FitsInt64)
	case "d128_fitsUInt64":
		return wrapPredicate(c, Decimal128.FitsUInt64)
	case "d128_square_ctx":
		return wrapUnaryCtxRnd(c, (*Context).Square, Rounding.Square)
	case "d128_from_bid64":
		return wrapFromWord64(c, FromBID64)
	case "d128_from_dpd64":
		return wrapFromWord64(c, FromDPD64)
	case "d128_parse":
		return wrapParse(c)
	case "d128_quantize_ctx", "quantize":
		return wrapBinaryCtx(c, (*Context).Quantize)
	case "d128_remainderTrunc_ctx", "remainder":
		return wrapBinaryCtx(c, (*Context).RemainderTrunc)
	case "d128_remainderNear_ctx", "remaindernear":
		return wrapBinaryCtx(c, (*Context).RemainderNear)
	case "d128_divideInteger_ctx", "divideint":
		return wrapBinaryCtx(c, (*Context).IntegerDivide)
	case "d128_roundToIntegralSignalInexact", "tointegralx":
		return wrapUnaryCtx(c, (*Context).RoundToIntegral)
	case "d128_stripTrailingZeros", "reduce":
		return wrapUnaryCtx(c, (*Context).StripTrailingZeros)
	case "d128_toString":
		return wrapFormat(c, StyleAutomatic)
	case "d128_toExpString":
		return wrapFormat(c, StyleExponential)
	case "d128_toEngString":
		return wrapFormat(c, StyleEngineering)
	case "d128_toRawString":
		return wrapFormat(c, StyleCoefficientExponent)
	case "d128_toIntelLibbidString":
		return wrapFormat(c, StyleIntelLibbid)
	case "d128_isSigned":
		return wrapPredicate(c, Decimal128.Signbit)
	case "d128_isInf":
		return wrapPredicate(c, Decimal128.IsInf)
	case "d128_isFinite":
		return wrapPredicate(c, Decimal128.IsFinite)
	case "d128_isNaN":
		return wrapPredicate(c, Decimal128.IsNaN)
	case "d128_isSignaling":
		return wrapPredicate(c, Decimal128.IsSignalingNaN)
	case "d128_isQNaN":
		return wrapPredicate(c, func(d Decimal128) bool { return d.IsNaN() && !d.IsSignalingNaN() })
	case "d128_isNormal":
		return wrapPredicate(c, Decimal128.IsNormal)
	case "d128_isSubnormal":
		return wrapPredicate(c, Decimal128.IsSubnormal)
	case "d128_isZero":
		return wrapPredicate(c, Decimal128.IsZero)
	// IEEE comparison predicates (bool): each is derived from the three-way
	// ComparePartial/ComparePartialSignaling result AND validated against the actual public
	// wrapper predicate method (wrapPredCmp hard-fails on any disagreement).
	case "d128_isEqual_ctx", "d128_isNotEqual_ctx", "d128_isLess_ctx",
		"d128_isLessEqual_ctx", "d128_isGreater_ctx", "d128_isGreaterEqual_ctx",
		"d128_isUnordered_ctx", "d128_isNotGreater_ctx", "d128_isNotLess_ctx",
		"d128_isOrdered_ctx", "d128_isGreaterUnordered_ctx", "d128_isLessUnordered_ctx":
		return wrapPredCmp(c, false)
	case "d128_isLessSignaling_ctx", "d128_isLessEqualSignaling_ctx",
		"d128_isGreaterSignaling_ctx", "d128_isGreaterEqualSignaling_ctx",
		"d128_isNotGreaterSignaling_ctx", "d128_isNotLessSignaling_ctx",
		"d128_isGreaterUnorderedSignaling_ctx", "d128_isLessUnorderedSignaling_ctx":
		return wrapPredCmp(c, true)
	case "d128_totalOrder":
		return wrapBinaryBool(c, Decimal128.IsTotallyOrdered)
	case "d128_totalOrderMag":
		return wrapBinaryBool(c, Decimal128.IsTotallyOrderedByMagnitude)
	case "samequantum":
		return wrapBinaryBool(c, Decimal128.SameQuantum)
	case "d128_abs", "copyabs":
		return wrapQuietUnary(c, Decimal128.Abs)
	case "d128_negate", "copynegate":
		return wrapQuietUnary(c, Decimal128.Neg)
	case "d128_copy", "copy", "d128_canonical", "canonical":
		return wrapQuietUnary(c, func(d Decimal128) Decimal128 { return d })
	// dectest computational abs / minus: value only, as the core runner (their
	// NaN-quieting / sNaN lines are in resources/rosetta/dectest.skip).
	case "abs":
		return wrapValueOnly(c, Decimal128.Abs)
	case "minus":
		return wrapValueOnly(c, Decimal128.Neg)
	case "apply":
		return wrapApply(c)
	case "tosci":
		return wrapDectestFormat(c, StyleAutomatic)
	case "toeng":
		return wrapDectestFormat(c, StyleEngineering)
	case "d128_ieeeClass", "class":
		return wrapClass(c)
	case "d128_logB_ctxnull", "logb":
		return wrapUnaryCtx(c, (*Context).Logb)
	case "d128_quantexp":
		return wrapQuantExp(c)
	case "comparetotal":
		return wrapCompareTotal(c, Decimal128.TotalOrder)
	case "comparetotmag":
		return wrapCompareTotal(c, Decimal128.TotalOrderByMagnitude)
	case "nextplus":
		return wrapQuietUnary(c, Decimal128.NextUp)
	case "nextminus":
		return wrapQuietUnary(c, Decimal128.NextDown)
	case "copysign":
		return wrapQuietBinary(c, Decimal128.Copysign)
	case "min":
		return wrapMinMaxNumber(c, (*Context).MinimumNumber)
	case "max":
		return wrapMinMaxNumber(c, (*Context).MaximumNumber)
	case "minmag":
		return wrapMinMaxNumber(c, (*Context).MinimumMagnitudeNumber)
	case "maxmag":
		return wrapMinMaxNumber(c, (*Context).MaximumMagnitudeNumber)
	// Native minmax corpus (754-2019 semantics, flag-checked via *Context).
	// The NaN-propagating forms and the NaN-ignoring "Number" forms both signal
	// on sNaN identically; the native vectors are quiet-only so they run through
	// wrapBinaryCtx directly (value + flags).
	case "d128_minimum_ctx":
		return wrapBinaryCtx(c, (*Context).Minimum)
	case "d128_maximum_ctx":
		return wrapBinaryCtx(c, (*Context).Maximum)
	case "d128_minimumMagnitude_ctx":
		return wrapBinaryCtx(c, (*Context).MinimumMagnitude)
	case "d128_maximumMagnitude_ctx":
		return wrapBinaryCtx(c, (*Context).MaximumMagnitude)
	case "d128_minimumNumber_ctx":
		return wrapBinaryCtx(c, (*Context).MinimumNumber)
	case "d128_maximumNumber_ctx":
		return wrapBinaryCtx(c, (*Context).MaximumNumber)
	case "d128_minimumMagnitudeNumber_ctx":
		return wrapBinaryCtx(c, (*Context).MinimumMagnitudeNumber)
	case "d128_maximumMagnitudeNumber_ctx":
		return wrapBinaryCtx(c, (*Context).MaximumMagnitudeNumber)
	case "d128_scaleB_ctxnull", "scaleb":
		return wrapScaleB(c)
	case "d128_round_integral_nearest_even":
		return wrapDirectedRound(c, TiesToEven)
	case "d128_round_integral_nearest_away":
		return wrapDirectedRound(c, TiesToAway)
	case "d128_round_integral_zero":
		return wrapDirectedRound(c, TowardZero)
	case "d128_round_integral_positive":
		return wrapDirectedRound(c, TowardPositive)
	case "d128_round_integral_negative":
		return wrapDirectedRound(c, TowardNegative)
	case "d128_to_uint64_rnint":
		return wrapToUInt64(c, TiesToEven, false)
	case "d128_to_uint64_rninta":
		return wrapToUInt64(c, TiesToAway, false)
	case "d128_to_uint64_ceil":
		return wrapToUInt64(c, TowardPositive, false)
	case "d128_to_uint64_floor":
		return wrapToUInt64(c, TowardNegative, false)
	case "d128_to_uint64_int":
		return wrapToUInt64(c, TowardZero, false)
	case "d128_to_uint64_xrnint":
		return wrapToUInt64(c, TiesToEven, true)
	case "d128_to_uint64_xrninta":
		return wrapToUInt64(c, TiesToAway, true)
	case "d128_to_uint64_xceil":
		return wrapToUInt64(c, TowardPositive, true)
	case "d128_to_uint64_xfloor":
		return wrapToUInt64(c, TowardNegative, true)
	case "d128_to_uint64_xint":
		return wrapToUInt64(c, TowardZero, true)
	case "d128_to_int64_rnint":
		return wrapToInt64(c, TiesToEven, false)
	case "d128_to_int64_rninta":
		return wrapToInt64(c, TiesToAway, false)
	case "d128_to_int64_ceil":
		return wrapToInt64(c, TowardPositive, false)
	case "d128_to_int64_floor":
		return wrapToInt64(c, TowardNegative, false)
	case "d128_to_int64_int":
		return wrapToInt64(c, TowardZero, false)
	case "d128_to_int64_xrnint":
		return wrapToInt64(c, TiesToEven, true)
	case "d128_to_int64_xrninta":
		return wrapToInt64(c, TiesToAway, true)
	case "d128_to_int64_xceil":
		return wrapToInt64(c, TowardPositive, true)
	case "d128_to_int64_xfloor":
		return wrapToInt64(c, TowardNegative, true)
	case "d128_to_int64_xint":
		return wrapToInt64(c, TowardZero, true)
	case "d128_compare_ctx", "compare":
		return wrapComparePartial(c, (*Context).ComparePartial)
	case "d128_compareSignaling_ctx", "comparesig":
		return wrapComparePartial(c, (*Context).ComparePartialSignaling)
	// Intel-only conversions (RosettaCoveragePartitionWorkOrder.md Phase 1).
	case "from_int64":
		n, err := strconv.ParseInt(c.operands[0], 10, 64)
		if err != nil {
			return outUnsupported, "non-integer from_int64 operand"
		}
		return wrapCheck(c, NewContext(), FromInt64(n))
	case "from_uint64":
		n, err := strconv.ParseUint(c.operands[0], 10, 64)
		if err != nil {
			return outUnsupported, "non-integer from_uint64 operand"
		}
		return wrapCheck(c, NewContext(), FromUInt64(n))
	case "parse_ctx", "d128_parse_ctx":
		// Rounding parse: the context's direction, flags into the context.
		rnd, ok := tokenToRounding(c.rounding)
		if !ok {
			return outUnsupported, "rounding mode not representable"
		}
		ctx := NewContextWithRounding(rnd)
		return wrapCheck(c, ctx, ctx.ParseOrNaN(c.operands[0]))
	case "round_integral_mode", "d128_roundToIntegral_ctx":
		// Quiet round-to-integral in the case's direction (flag-free public form).
		rnd, ok := tokenToRounding(c.rounding)
		if !ok {
			return outUnsupported, "rounding mode not representable"
		}
		return wrapDirectedRound(c, rnd)
	case "to_int64_xmode", "d128_toInt64SignalInexact_ctx":
		// Convert to Int64, signaling inexact, in the case's direction.
		rnd, ok := tokenToRounding(c.rounding)
		if !ok {
			return outUnsupported, "rounding mode not representable"
		}
		ctx := NewContextWithRounding(rnd)
		got := ctx.ToInt64Exact(decodeOperandWrapper(c.operands[0]))
		flags := wrapperFlagLetters(ctx.RaisedFlags())
		expected, err := strconv.ParseInt(c.result, 10, 64)
		if err != nil {
			expected = math.MinInt64
		}
		if got == expected && flags == c.expectedFlags {
			return outPass, ""
		}
		return outFail, fmt.Sprintf("got %d flags=%q want %d flags=%q", got, flags, expected, c.expectedFlags)
	default:
		return outUnsupported, "no public-API arm for " + c.operation
	}
}

// wrapComparePartial runs a three-way numeric comparison through the public
// Context method and checks the Comparison and the flags. The corpus gives
// -1 / 0 / 1, or for a NaN operand GDAS compare's NaN result ("that NaN"),
// which the wrapper reports as CmpUnordered (Swift WrapperRosetta compareCmp).
// dqCanonical gives the result as a DPD pattern: it is decoded and classified
// (NaN unordered, zero equal, otherwise by sign).
func wrapComparePartial(c *rosettaCase, op func(*Context, Decimal128, Decimal128) Comparison) (outcome, string) {
	if len(c.operands) != 2 {
		return outUnsupported, "bad operand count"
	}
	rnd, ok := tokenToRounding(c.rounding)
	if !ok {
		return outUnsupported, "rounding mode not representable"
	}
	var want Comparison
	switch {
	case c.result == "-1":
		want = CmpLess
	case c.result == "0":
		want = CmpEqual
	case c.result == "1":
		want = CmpGreater
	default:
		d := decodeOperandWrapper(c.result)
		switch {
		case d.IsNaN():
			want = CmpUnordered
		case d.IsZero():
			want = CmpEqual
		case d.Signbit():
			want = CmpLess
		default:
			want = CmpGreater
		}
	}
	ctx := NewContextWithRounding(rnd)
	got := op(ctx, decodeOperandWrapper(c.operands[0]), decodeOperandWrapper(c.operands[1]))
	flags := wrapperFlagLetters(ctx.RaisedFlags())
	if (got == want) && (flags == c.expectedFlags) {
		return outPass, ""
	}
	return outFail, fmt.Sprintf("got %v flags=%q want %v flags=%q", got, flags, want, c.expectedFlags)
}

func runWrapperRosetta(cases []rosettaCase) rosettaResult {
	return runCases(cases, dispatchWrapper)
}

// The wrapper runner drives the same files through the public Decimal128 /
// Context API (rosettaSource / rosettaNative, rosetta_test.go).
func TestWrapperRosettaRosettaWrapperDectest(t *testing.T) {
	rosettaSource(t, "wrapper", "dectest", dispatchWrapper)
}
func TestWrapperRosettaRosettaWrapperFptest(t *testing.T) {
	rosettaSource(t, "wrapper", "fptest", dispatchWrapper)
}
func TestWrapperRosettaRosettaWrapperIntel(t *testing.T) {
	rosettaSource(t, "wrapper", "intel", dispatchWrapper)
}

// The Cairo University vectors (CairoVectorsWorkOrder.md).
func TestWrapperRosettaRosettaWrapperCairo(t *testing.T) {
	rosettaSource(t, "wrapper", "cairo", dispatchWrapper)
}

// The native files run are exactly expected.tsv's native rows.
func TestWrapperRosettaRosettaWrapperNativeSelection(t *testing.T) {
	rosettaNativeSelection(t, "wrapper")
}

// Every native file, each checked against its own row.
func TestWrapperRosettaRosettaWrapperNative(t *testing.T) {
	rosettaNative(t, "wrapper", dispatchWrapper)
}
