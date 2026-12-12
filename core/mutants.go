package core

import (
	"math"
	"strconv"
)

// Mutants: deliberately wrong variants of the machine engine, used ONLY to
// measure which defects the test bank detects (detection matrix).

func with(f func(*impl)) func(op, a, b string) Result {
	m := goodImpl
	f(&m)
	return m.eval
}

func divFloor(a, b int64) Result {
	if b == 0 {
		return Fail(ErrDivZero)
	}
	if a == math.MinInt64 && b == -1 {
		return Fail(ErrOverflow)
	}
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return fmtI(q)
}

func divWrapMin(a, b int64) Result {
	if b == 0 {
		return Fail(ErrDivZero)
	}
	if a == math.MinInt64 && b == -1 {
		return fmtI(math.MinInt64)
	}
	return fmtI(a / b)
}

func divZeroAsOverflow(a, b int64) Result {
	if b == 0 {
		return Fail(ErrOverflow)
	}
	return mDiv(a, b)
}

func divZeroSkipsZeroDividend(a, b int64) Result {
	if b == 0 && a == 0 {
		return fmtI(0)
	}
	return mDiv(a, b)
}

func addNoNegOverflow(a, b int64) Result {
	s := a + b
	if a > 0 && b > 0 && s < 0 {
		return Fail(ErrOverflow)
	}
	return fmtI(s)
}

func subViaNeg(a, b int64) Result {
	nb := -b // wraps for MinInt64
	s := a + nb
	if (a^s)&(nb^s) < 0 {
		return Fail(ErrOverflow)
	}
	return fmtI(s)
}

func mulDivCheck(a, b int64) Result {
	p := a * b
	if a != 0 && p/a != b {
		return Fail(ErrOverflow)
	}
	return fmtI(p)
}

func mulAllowsTwo63(a, b int64) Result {
	neg := (a < 0) != (b < 0)
	hi, lo := mulU(absU(a), absU(b))
	if hi != 0 || (neg && lo > 1<<63) {
		return Fail(ErrOverflow)
	}
	if neg {
		return fmtI(int64(-lo))
	}
	return fmtI(int64(lo)) // BUG: lo == 2^63 accepted, wraps to MinInt64
}

func mulFloat(a, b int64) Result {
	f := float64(a) * float64(b)
	if f >= 9223372036854775808.0 || f < -9223372036854775808.0 {
		return Fail(ErrOverflow)
	}
	return fmtI(a * b)
}

func pStrconv(s string) (int64, string) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err == nil {
		return v, ""
	}
	if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
		return 0, ErrOutOfRange
	}
	return 0, ErrBadLiteral
}

type MutantInfo struct {
	ID, Desc string
	Engine   Engine
}

func Mutants() []MutantInfo {
	mk := func(id, desc string, f func(*impl)) MutantInfo {
		return MutantInfo{id, desc, Engine{Name: id, Desc: desc, Eval: with(f)}}
	}
	return []MutantInfo{
		mk("M01", "div floors instead of truncating toward zero", func(m *impl) { m.div = divFloor }),
		mk("M02", "MIN / -1 wraps to MIN instead of overflow", func(m *impl) { m.div = divWrapMin }),
		mk("M03", "division by zero reported as overflow", func(m *impl) { m.div = divZeroAsOverflow }),
		mk("M04", "add misses negative overflow", func(m *impl) { m.add = addNoNegOverflow }),
		mk("M05", "sub implemented as add of wrapping negation", func(m *impl) { m.sub = subViaNeg }),
		mk("M06", "mul overflow test by division (misses -1 * MIN)", func(m *impl) { m.mul = mulDivCheck }),
		mk("M07", "mul accepts magnitude 2^63 for positive result", func(m *impl) { m.mul = mulAllowsTwo63 }),
		mk("M08", "mul overflow test through float64 (imprecise near 2^63)", func(m *impl) { m.mul = mulFloat }),
		mk("M09", "literal parser delegated to strconv.ParseInt (accepts '+', '-0', leading zeros)", func(m *impl) { m.parse = pStrconv }),
		mk("M10", "literal parser wraps silently on out-of-range", func(m *impl) { m.parse = func(s string) (int64, string) { return parseGeneric(s, false, 1<<63) } }),
		mk("M11", "negative literal limit off by one (rejects MIN literal)", func(m *impl) { m.parse = func(s string) (int64, string) { return parseGeneric(s, true, 1<<63-1) } }),
		mk("M12", "operand b parsed before operand a (error priority)", func(m *impl) { m.swapOrder = true }),
		mk("M13", "0 / 0 returns 0 instead of div_zero", func(m *impl) { m.div = divZeroSkipsZeroDividend }),
	}
}

func Engines() map[string]Engine {
	m := map[string]Engine{"spec": Spec, "machine": Machine}
	for _, mu := range Mutants() {
		m[mu.ID] = mu.Engine
	}
	return m
}
