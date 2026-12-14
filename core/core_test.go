package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

type row struct {
	op, a, b string
	want     Result
}

const (
	MIN = "-9223372036854775808"
	MAX = "9223372036854775807"
)

// Expected values are hand-derived (cross-checked once with Python), NOT produced by any engine here.
var table = []row{
	// add
	{OpAdd, MAX, "1", Fail(ErrOverflow)}, {OpAdd, MIN, "-1", Fail(ErrOverflow)},
	{OpAdd, MAX, MIN, OK("-1")}, {OpAdd, MAX, "0", OK(MAX)}, {OpAdd, MIN, "0", OK(MIN)},
	{OpAdd, "4611686018427387904", "4611686018427387903", OK(MAX)},
	{OpAdd, "4611686018427387904", "4611686018427387904", Fail(ErrOverflow)},
	// sub
	{OpSub, "0", MIN, Fail(ErrOverflow)}, {OpSub, "-1", MIN, OK(MAX)}, {OpSub, MIN, "1", Fail(ErrOverflow)},
	{OpSub, MIN, MIN, OK("0")}, {OpSub, MAX, "-1", Fail(ErrOverflow)}, {OpSub, MAX, MAX, OK("0")}, {OpSub, "0", MAX, OK("-9223372036854775807")},
	// mul
	{OpMul, MIN, "-1", Fail(ErrOverflow)}, {OpMul, "-1", MIN, Fail(ErrOverflow)}, {OpMul, MIN, "1", OK(MIN)},
	{OpMul, "4294967296", "2147483648", Fail(ErrOverflow)}, // 2^32 * 2^31 = 2^63
	{OpMul, "-4294967296", "2147483648", OK(MIN)},          // -2^63 is representable
	{OpMul, "3037000499", "3037000499", OK("9223372030926249001")},
	{OpMul, "3037000500", "3037000500", Fail(ErrOverflow)},
	{OpMul, "0", MIN, OK("0")}, {OpMul, MIN, "0", OK("0")}, {OpMul, MIN, MIN, Fail(ErrOverflow)}, {OpMul, "-3", "5", OK("-15")},
	// div: truncation toward zero, div_zero vs overflow
	{OpDiv, "-7", "2", OK("-3")}, {OpDiv, "7", "-2", OK("-3")}, {OpDiv, "-7", "-2", OK("3")}, {OpDiv, "7", "2", OK("3")},
	{OpDiv, MIN, "-1", Fail(ErrOverflow)}, {OpDiv, MIN, "1", OK(MIN)}, {OpDiv, MAX, "-1", OK("-9223372036854775807")},
	{OpDiv, "1", "0", Fail(ErrDivZero)}, {OpDiv, "0", "0", Fail(ErrDivZero)}, {OpDiv, MIN, "0", Fail(ErrDivZero)},
	{OpDiv, MIN, "2", OK("-4611686018427387904")}, {OpDiv, "0", "5", OK("0")}, {OpDiv, "-1", "2", OK("0")},
	// literals
	{OpParse, "0", "", OK("0")}, {OpParse, "-0", "", Fail(ErrBadLiteral)}, {OpParse, "+1", "", Fail(ErrBadLiteral)},
	{OpParse, "007", "", Fail(ErrBadLiteral)}, {OpParse, "", "", Fail(ErrBadLiteral)}, {OpParse, "-", "", Fail(ErrBadLiteral)},
	{OpParse, " 1", "", Fail(ErrBadLiteral)}, {OpParse, "1\n", "", Fail(ErrBadLiteral)}, {OpParse, "١٢٣", "", Fail(ErrBadLiteral)},
	{OpParse, MAX, "", OK(MAX)}, {OpParse, MIN, "", OK(MIN)},
	{OpParse, "9223372036854775808", "", Fail(ErrOutOfRange)}, {OpParse, "-9223372036854775809", "", Fail(ErrOutOfRange)},
	{OpParse, "18446744073709551616", "", Fail(ErrOutOfRange)},
	{OpParse, "9223372036854775808x", "", Fail(ErrBadLiteral)}, // grammar error outranks range error
	// error priority: operand a first, then b, then the operation
	{OpAdd, "x", "y", Fail(ErrBadLiteral)}, {OpAdd, "9223372036854775808", "y", Fail(ErrOutOfRange)},
	{OpAdd, "1", "9223372036854775808", Fail(ErrOutOfRange)}, {OpDiv, "x", "0", Fail(ErrBadLiteral)}, {OpDiv, "1", "x", Fail(ErrBadLiteral)},
	{"pow", "1", "2", Fail(ErrBadOp)},
}

func TestHandTable(t *testing.T) {
	for _, e := range []Engine{Spec, Machine} {
		for _, r := range table {
			if got := e.Eval(r.op, r.a, r.b); got != r.want {
				t.Errorf("%s: %s(%s,%s) = %+v, want %+v", e.Name, r.op, r.a, r.b, got, r.want)
			}
		}
	}
}

func collect(seed uint64, n int) []Case {
	var cs []Case
	Generate(seed, n, func(c Case) { cs = append(cs, c) })
	return cs
}

func TestEnginesAgree(t *testing.T) {
	for _, c := range collect(42, 1000) {
		if a, b := EvalCase(Spec, c), EvalCase(Machine, c); a != b {
			t.Fatalf("divergence on %+v: spec=%+v machine=%+v", c, a, b)
		}
	}
}

func TestGeneratorDeterministic(t *testing.T) {
	h := func(cs []Case) string {
		s := sha256.New()
		enc := json.NewEncoder(s)
		for _, c := range cs {
			_ = enc.Encode(c)
		}
		return hex.EncodeToString(s.Sum(nil))
	}
	a, b := h(collect(7, 50)), h(collect(7, 50))
	if a != b {
		t.Fatal("same seed, different stream")
	}
	if h(collect(8, 50)) == a {
		t.Fatal("different seed, same stream")
	}
}

func TestSplitMix64KnownAnswer(t *testing.T) {
	// Published SplitMix64 reference output for seed 0 (first value).
	if got := NewRNG(0).Next(); got != 0xE220A8397B1DCDAF {
		t.Fatalf("splitmix64(0) = %#x", got)
	}
}

func TestAllMutantsKilled(t *testing.T) {
	m := Mutate(collect(42, 1500))
	for _, r := range m.Rows {
		t.Logf("%s killed=%d strata=%v", r.ID, r.Killed, r.ByStratum)
		if r.Survived {
			t.Errorf("mutant %s SURVIVED the test bank: %s", r.ID, r.Desc)
		}
	}
}

func TestNoPanicOnAnyEngine(t *testing.T) {
	for _, c := range collect(3, 200) {
		for name, e := range Engines() {
			if r := EvalCase(e, c); r.Err == "panic" {
				t.Errorf("engine %s panicked on %+v", name, c)
			}
		}
	}
}

func TestKillersCorpusIsSelfSufficient(t *testing.T) {
	ks := Killers(collect(42, 300), 5)
	if len(ks) == 0 {
		t.Fatal("empty corpus")
	}
	killed := map[string]bool{}
	for _, k := range ks {
		want := EvalCase(Spec, k.Case)
		if EvalCase(Machine, k.Case) != want {
			t.Fatalf("machine disagrees with spec on corpus case %+v", k.Case)
		}
		for _, id := range k.Kills {
			killed[id] = true
		}
	}
	for _, m := range Mutants() {
		if !killed[m.ID] {
			t.Errorf("corpus does not kill %s", m.ID)
		}
	}
}
