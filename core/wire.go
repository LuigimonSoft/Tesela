package core

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

// Wire format (proposal PR-1/PR-2, see docs/ISSUES.md): JSON Lines, I64 as decimal strings.
type Case struct {
	ID int64  `json:"id"`
	Op string `json:"op"`
	A  string `json:"a"`
	B  string `json:"b,omitempty"`
	S  string `json:"s,omitempty"` // stratum label, informational only
}

type Line struct {
	ID  int64  `json:"id"`
	Ok  string `json:"ok,omitempty"`
	Err string `json:"err,omitempty"`
}

func (l Line) Result() Result { return Result{Ok: l.Ok, Err: l.Err} }

func EvalCase(e Engine, c Case) (r Result) {
	defer func() {
		if p := recover(); p != nil {
			r = Fail("panic")
		}
	}()
	return e.Eval(c.Op, c.A, c.B)
}

func scanLines(path string, f func(n int, raw []byte) error) error {
	fh := os.Stdin // "" or "-" reads standard input (used by counterexample replay commands)
	if path != "" && path != "-" {
		var err error
		if fh, err = os.Open(path); err != nil {
			return err
		}
		defer fh.Close()
	}
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	n := 0
	for sc.Scan() {
		n++
		if len(sc.Bytes()) == 0 {
			continue
		}
		if err := f(n, sc.Bytes()); err != nil {
			return fmt.Errorf("%s:%d: %w", path, n, err)
		}
	}
	return sc.Err()
}

func ReadCases(path string) ([]Case, error) {
	var out []Case
	err := scanLines(path, func(_ int, raw []byte) error {
		var c Case
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

func ReadResults(path string) (map[int64]Line, error) {
	out := map[int64]Line{}
	err := scanLines(path, func(_ int, raw []byte) error {
		var l Line
		if err := json.Unmarshal(raw, &l); err != nil {
			return err
		}
		if _, dup := out[l.ID]; dup {
			return fmt.Errorf("duplicate id %d", l.ID)
		}
		out[l.ID] = l
		return nil
	})
	return out, err
}
