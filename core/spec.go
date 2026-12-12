package core

import (
	"math/big"
	"regexp"
)

// Spec engine: literal semantics straight from the definition.
// Values are mathematical integers; representability is checked afterwards.

var (
	minB = new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 63))
	maxB = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 63), big.NewInt(1))
	// Canonical grammar (ISSUE I-002): 0 | -?[1-9][0-9]*   (ASCII only, no '+', no "-0", no leading zeros)
	litRE = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)
)

func specParse(s string) (*big.Int, string) {
	if !litRE.MatchString(s) {
		return nil, ErrBadLiteral
	}
	v, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, ErrBadLiteral
	}
	if v.Cmp(minB) < 0 || v.Cmp(maxB) > 0 {
		return nil, ErrOutOfRange
	}
	return v, ""
}

func specEval(op, a, b string) Result {
	switch op {
	case OpAdd, OpSub, OpMul, OpDiv, OpParse:
	default:
		return Fail(ErrBadOp)
	}
	x, e := specParse(a)
	if e != "" {
		return Fail(e)
	}
	if op == OpParse {
		return OK(x.String())
	}
	y, e := specParse(b)
	if e != "" {
		return Fail(e)
	}
	r := new(big.Int)
	switch op {
	case OpAdd:
		r.Add(x, y)
	case OpSub:
		r.Sub(x, y)
	case OpMul:
		r.Mul(x, y)
	case OpDiv:
		if y.Sign() == 0 {
			return Fail(ErrDivZero)
		}
		r.Quo(x, y) // Quo truncates toward zero (Div would be Euclidean: a classic trap)
	}
	if r.Cmp(minB) < 0 || r.Cmp(maxB) > 0 {
		return Fail(ErrOverflow)
	}
	return OK(r.String())
}

var Spec = Engine{Name: "spec", Desc: "big.Int mathematical integers + representability check", Eval: specEval}
