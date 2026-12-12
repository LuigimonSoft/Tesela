package core

import (
	"math"
	"math/big"
	"strconv"
)

// Generator "tcore-strata/1". Fully specified so anyone can reimplement it:
//   RNG   = SplitMix64 (state += 0x9E3779B97F4A7C15; xorshift-multiply finalizer)
//   Below(n) = rejection sampling: t=(2^64 mod n); draw x until x>=t; return x mod n
//   Order: P (parse corpus), B (boundary cartesian per op), then per op the random strata, then X, then R/V.
// Strata labels: P corpus-parse  B boundary^2  U uniform64  N near-overflow  S small[-16,16]
//                L log-uniform bit-length  D special divisors  X bad-literal operands  R random strings  V random digit strings

type RNG struct{ s uint64 }

func NewRNG(seed uint64) *RNG { return &RNG{s: seed} }

func (r *RNG) Next() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *RNG) Below(n uint64) uint64 {
	t := (-n) % n
	for {
		x := r.Next()
		if x >= t {
			return x % n
		}
	}
}

var Boundary = []int64{
	math.MinInt64, math.MinInt64 + 1, -4611686018427387904, -3037000500, -3037000499,
	-4294967296, -2147483649, -2147483648, -2, -1, 0, 1, 2,
	2147483647, 2147483648, 3037000499, 3037000500, 4294967296,
	4611686018427387903, 4611686018427387904, math.MaxInt64 - 1, math.MaxInt64,
}

var LiteralCorpus = []string{
	"", " ", "0", "-0", "+0", "00", "01", "-01", "1", "-1", "+1", "--1", "-", "+", "1-", "1 ", " 1", "\t1", "1\n", "\n1",
	"1_000", "0x10", "0b1", "1e3", "1E3", "1.0", ".5", "5.", "١٢٣", "１２３", "-١", "NaN", "Infinity", "null", "true", "\u0000", "1\u0000",
	"9223372036854775806", "9223372036854775807", "9223372036854775808", "9223372036854775809", "09223372036854775807",
	"-9223372036854775807", "-9223372036854775808", "-9223372036854775809", "-09223372036854775808",
	"18446744073709551615", "18446744073709551616", "18446744073709551617", "-18446744073709551616",
	"99999999999999999999", "1000000000000000000000000000000000000000",
	"9223372036854775808x", "9223372036854775808 ", "-9223372036854775809z", "123456789012345678901234567890123456789012345678901234567890",
}

var binOps = []string{OpAdd, OpSub, OpMul, OpDiv}

func randUniform(r *RNG) int64 { return int64(r.Next()) }

func randLog(r *RNG) int64 {
	k := r.Below(64)
	if k == 0 {
		return 0
	}
	mag := uint64(1)<<(k-1) | (r.Next() & (uint64(1)<<(k-1) - 1))
	v := int64(mag)
	if r.Next()&1 == 1 {
		v = -v
	}
	return v
}

func clampOr(r *RNG, v *big.Int) int64 {
	if v.Cmp(minB) < 0 || v.Cmp(maxB) > 0 {
		return randUniform(r)
	}
	return v.Int64()
}

func randNear(r *RNG, op string) (int64, int64) {
	t := new(big.Int).Set(maxB)
	if r.Next()&1 == 1 {
		t.Set(minB)
	}
	switch op {
	case OpAdd:
		a := randUniform(r)
		d := int64(r.Below(5)) - 2
		b := new(big.Int).Sub(t, big.NewInt(a))
		b.Add(b, big.NewInt(d))
		return a, clampOr(r, b)
	case OpSub:
		a := randUniform(r)
		d := int64(r.Below(5)) - 2
		b := new(big.Int).Sub(big.NewInt(a), t)
		b.Add(b, big.NewInt(d))
		return a, clampOr(r, b)
	default: // mul, and div reuses mul-style pairs
		k := 1 + r.Below(32)
		a := int64(uint64(1)<<(k-1) | (r.Next() & (uint64(1)<<(k-1) - 1)))
		if r.Next()&1 == 1 {
			a = -a
		}
		q := new(big.Int).Quo(t, big.NewInt(a))
		d := int64(r.Below(4)) - 1
		q.Add(q, big.NewInt(d))
		return a, clampOr(r, q)
	}
}

func randString(r *RNG) string {
	const alpha = "0123456789-+ _x.eE\n"
	n := int(r.Below(25))
	b := make([]byte, n)
	for i := range b {
		b[i] = alpha[r.Below(uint64(len(alpha)))]
	}
	return string(b)
}

func randDigits(r *RNG) string {
	n := 1 + int(r.Below(21))
	b := make([]byte, 0, n+1)
	if r.Below(3) == 0 {
		b = append(b, '-')
	}
	for i := 0; i < n; i++ {
		d := byte('0' + r.Below(10))
		if i == 0 && r.Below(8) != 0 && d == '0' {
			d = '1' + byte(r.Below(9)) // mostly avoid leading zero, sometimes keep it
		}
		b = append(b, d)
	}
	return string(b)
}

func lit(v int64) string { return strconv.FormatInt(v, 10) }

// Generate calls emit for every case, in deterministic order. nPer = cases per (op, random stratum).
func Generate(seed uint64, nPer int, emit func(Case)) {
	r := NewRNG(seed)
	var id int64
	add := func(op, a, b, s string) { id++; emit(Case{ID: id, Op: op, A: a, B: b, S: s}) }

	for _, l := range LiteralCorpus {
		add(OpParse, l, "", "P")
	}
	for _, op := range binOps {
		for _, a := range Boundary {
			for _, b := range Boundary {
				add(op, lit(a), lit(b), "B")
			}
		}
	}
	for _, op := range binOps {
		for i := 0; i < nPer; i++ {
			add(op, lit(randUniform(r)), lit(randUniform(r)), "U")
		}
		for i := 0; i < nPer; i++ {
			a, b := randNear(r, op)
			add(op, lit(a), lit(b), "N")
		}
		for i := 0; i < nPer; i++ {
			add(op, lit(int64(r.Below(33))-16), lit(int64(r.Below(33))-16), "S")
		}
		for i := 0; i < nPer; i++ {
			add(op, lit(randLog(r)), lit(randLog(r)), "L")
		}
		if op == OpDiv {
			special := []int64{0, 1, -1, math.MinInt64, math.MaxInt64, 2, -2}
			for i := 0; i < nPer; i++ {
				var a int64
				if r.Below(2) == 0 {
					a = randUniform(r)
				} else {
					a = Boundary[r.Below(uint64(len(Boundary)))]
				}
				add(op, lit(a), lit(special[r.Below(uint64(len(special)))]), "D")
			}
		}
	}
	nx := nPer / 10
	if nx < 50 {
		nx = 50
	}
	pick := func() string {
		if r.Below(2) == 0 {
			return LiteralCorpus[r.Below(uint64(len(LiteralCorpus)))]
		}
		return lit(randUniform(r))
	}
	for _, op := range binOps {
		for i := 0; i < nx; i++ {
			add(op, pick(), pick(), "X")
		}
	}
	for i := 0; i < nPer; i++ {
		add(OpParse, randString(r), "", "R")
	}
	for i := 0; i < nPer; i++ {
		add(OpParse, randDigits(r), "", "V")
	}
}
