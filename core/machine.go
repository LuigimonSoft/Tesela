package core

import (
	"math"
	"math/bits"
	"strconv"
)

// Machine engine: fixed-width int64 with explicit overflow detection.
// Deliberately shares no code with the spec engine (own parser, own ops).

type parser func(string) (int64, string)
type binop func(a, b int64) Result

type impl struct {
	parse     parser
	add, sub  binop
	mul, div  binop
	swapOrder bool // mutant hook: evaluate b's literal before a's
}

func fmtI(v int64) Result { return OK(strconv.FormatInt(v, 10)) }

// parseGeneric: strict grammar 0 | -?[1-9][0-9]* ; grammar errors take precedence over range errors.
func parseGeneric(s string, rangeCheck bool, negLimit uint64) (int64, string) {
	n := len(s)
	if n == 0 {
		return 0, ErrBadLiteral
	}
	i, neg := 0, false
	if s[0] == '-' {
		neg, i = true, 1
		if n == 1 {
			return 0, ErrBadLiteral
		}
	}
	if s[i] == '0' {
		if n-i == 1 && !neg {
			return 0, ""
		}
		return 0, ErrBadLiteral // "-0", "00", "-05", "01"
	}
	limit := uint64(math.MaxInt64)
	if neg {
		limit = negLimit
	}
	var acc uint64
	oor := false
	for ; i < n; i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, ErrBadLiteral
		}
		if oor {
			continue // keep scanning: a later bad byte is still a grammar error
		}
		d := uint64(c - '0')
		if rangeCheck && acc > (limit-d)/10 {
			oor = true
			continue
		}
		acc = acc*10 + d // wraps silently when rangeCheck is false (mutant)
	}
	if oor {
		return 0, ErrOutOfRange
	}
	if neg {
		return int64(-acc), ""
	}
	return int64(acc), ""
}

func machParse(s string) (int64, string) { return parseGeneric(s, true, 1<<63) }

func mAdd(a, b int64) Result {
	s := a + b
	if (a^s)&(b^s) < 0 {
		return Fail(ErrOverflow)
	}
	return fmtI(s)
}

func mSub(a, b int64) Result {
	d := a - b
	if (a^b)&(a^d) < 0 {
		return Fail(ErrOverflow)
	}
	return fmtI(d)
}

func absU(x int64) uint64 {
	if x < 0 {
		return uint64(-x) // -MinInt64 wraps to MinInt64, uint64() gives 2^63: correct magnitude
	}
	return uint64(x)
}

func mMul(a, b int64) Result {
	neg := (a < 0) != (b < 0)
	hi, lo := bits.Mul64(absU(a), absU(b))
	if hi != 0 {
		return Fail(ErrOverflow)
	}
	if neg {
		if lo > 1<<63 {
			return Fail(ErrOverflow)
		}
		return fmtI(int64(-lo))
	}
	if lo > math.MaxInt64 {
		return Fail(ErrOverflow)
	}
	return fmtI(int64(lo))
}

func mDiv(a, b int64) Result {
	if b == 0 {
		return Fail(ErrDivZero)
	}
	if a == math.MinInt64 && b == -1 {
		return Fail(ErrOverflow)
	}
	return fmtI(a / b) // Go: truncates toward zero
}

func (m impl) eval(op, a, b string) Result {
	switch op {
	case OpAdd, OpSub, OpMul, OpDiv, OpParse:
	default:
		return Fail(ErrBadOp)
	}
	if op == OpParse {
		x, e := m.parse(a)
		if e != "" {
			return Fail(e)
		}
		return fmtI(x)
	}
	var x, y int64
	var e string
	if m.swapOrder {
		if y, e = m.parse(b); e != "" {
			return Fail(e)
		}
		if x, e = m.parse(a); e != "" {
			return Fail(e)
		}
	} else {
		if x, e = m.parse(a); e != "" {
			return Fail(e)
		}
		if y, e = m.parse(b); e != "" {
			return Fail(e)
		}
	}
	switch op {
	case OpAdd:
		return m.add(x, y)
	case OpSub:
		return m.sub(x, y)
	case OpMul:
		return m.mul(x, y)
	default:
		return m.div(x, y)
	}
}

var goodImpl = impl{parse: machParse, add: mAdd, sub: mSub, mul: mMul, div: mDiv}

var Machine = Engine{Name: "machine", Desc: "int64 + overflow detection (math/bits)", Eval: goodImpl.eval}

func mulU(a, b uint64) (uint64, uint64) { return bits.Mul64(a, b) }
