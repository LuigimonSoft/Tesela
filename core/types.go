// Package core implements Núcleo 0.1 arithmetic (I64, checked add/sub/mul/div)
// independently of any other implementation. See docs/ISSUES.md for every
// place where the common specification was silent and a choice was made.
package core

const (
	OpAdd   = "add"
	OpSub   = "sub"
	OpMul   = "mul"
	OpDiv   = "div"
	OpParse = "parse" // test aid (proposal PR-1): literal -> canonical I64 or error
)

const (
	ErrOverflow   = "overflow"
	ErrDivZero    = "div_zero"
	ErrBadLiteral = "bad_literal"  // violates the decimal grammar
	ErrOutOfRange = "out_of_range" // grammatical, but not representable as I64
	ErrBadOp      = "bad_op"
)

// Result is either a canonical decimal value (Ok) or an error code (Err).
type Result struct {
	Ok  string
	Err string
}

func OK(s string) Result   { return Result{Ok: s} }
func Fail(e string) Result { return Result{Err: e} }

// Engine evaluates one operation given operands as decimal strings.
// Parsing is part of the engine on purpose: literal handling is a classic
// source of divergence and must be under test too.
type Engine struct {
	Name string
	Desc string
	Eval func(op, a, b string) Result
}
