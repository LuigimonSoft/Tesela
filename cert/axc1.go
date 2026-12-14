package cert

// axc/1 canonical encoding. Normative text: docs/AXC1-SPEC.md. Reference vectors: spec/axc1-vectors.json.
// Nothing here delegates to encoding/json: escaping, ordering and rejection rules are explicit so that
// an independent implementation (Rust, Python...) can reproduce the bytes exactly.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxDepth = 64
	MaxInt   = int64(1) << 53
)

type Reject struct{ Reason, Detail string }

func (e *Reject) Error() string {
	if e.Detail == "" {
		return "reject:" + e.Reason
	}
	return "reject:" + e.Reason + " (" + e.Detail + ")"
}
func rej(reason, detail string) error { return &Reject{reason, detail} }

// RejectReason returns the informative reason class of err, or "" if err is not a Reject.
func RejectReason(err error) string {
	var r *Reject
	if errors.As(err, &r) {
		return r.Reason
	}
	return ""
}

// ---------- strict decoder ----------

type parser struct {
	b []byte
	i int
}

func (p *parser) ws() {
	for p.i < len(p.b) && (p.b[p.i] == ' ' || p.b[p.i] == '\t' || p.b[p.i] == '\n' || p.b[p.i] == '\r') {
		p.i++
	}
}
func (p *parser) peek() int {
	if p.i >= len(p.b) {
		return -1
	}
	return int(p.b[p.i])
}

// ParseStrict decodes JSON text under axc/1 rules: valid UTF-8, no BOM, no duplicate keys, ASCII keys,
// integers only in [-2^53, 2^53] (never "-0"), no floats, no lone surrogates, nesting depth <= 64.
// Objects become map[string]any, arrays []any, integers int64.
func ParseStrict(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, rej("invalid-utf8", "")
	}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, rej("bom", "")
	}
	p := &parser{b: data}
	p.ws()
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	p.ws()
	if p.i != len(p.b) {
		return nil, rej("trailing-data", "")
	}
	return v, nil
}

func (p *parser) value(d int) (any, error) {
	switch c := p.peek(); {
	case c == '{':
		return p.object(d)
	case c == '[':
		return p.array(d)
	case c == '"':
		return p.str()
	case c == 't':
		return p.lit("true", true)
	case c == 'f':
		return p.lit("false", false)
	case c == 'n':
		return p.lit("null", nil)
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	}
	return nil, rej("syntax", "unexpected token")
}

func (p *parser) lit(word string, v any) (any, error) {
	if bytes.HasPrefix(p.b[p.i:], []byte(word)) {
		p.i += len(word)
		return v, nil
	}
	return nil, rej("syntax", "bad literal")
}

func (p *parser) object(d int) (any, error) {
	if d+1 > MaxDepth {
		return nil, rej("depth", "")
	}
	p.i++
	m := map[string]any{}
	p.ws()
	if p.peek() == '}' {
		p.i++
		return m, nil
	}
	for {
		p.ws()
		if p.peek() != '"' {
			return nil, rej("syntax", "object key expected")
		}
		k, err := p.str()
		if err != nil {
			return nil, err
		}
		ks := k.(string)
		for i := 0; i < len(ks); i++ {
			if ks[i] >= 0x80 {
				return nil, rej("non-ascii-key", "")
			}
		}
		p.ws()
		if p.peek() != ':' {
			return nil, rej("syntax", "':' expected")
		}
		p.i++
		p.ws()
		v, err := p.value(d + 1)
		if err != nil {
			return nil, err
		}
		if _, dup := m[ks]; dup {
			return nil, rej("duplicate-key", ks)
		}
		m[ks] = v
		p.ws()
		switch p.peek() {
		case ',':
			p.i++
		case '}':
			p.i++
			return m, nil
		default:
			return nil, rej("syntax", "',' or '}' expected")
		}
	}
}

func (p *parser) array(d int) (any, error) {
	if d+1 > MaxDepth {
		return nil, rej("depth", "")
	}
	p.i++
	a := []any{}
	p.ws()
	if p.peek() == ']' {
		p.i++
		return a, nil
	}
	for {
		p.ws()
		v, err := p.value(d + 1)
		if err != nil {
			return nil, err
		}
		a = append(a, v)
		p.ws()
		switch p.peek() {
		case ',':
			p.i++
		case ']':
			p.i++
			return a, nil
		default:
			return nil, rej("syntax", "',' or ']' expected")
		}
	}
}

func (p *parser) hex4() (rune, error) {
	if p.i+4 > len(p.b) {
		return 0, rej("syntax", "short \\u escape")
	}
	var r rune
	for _, c := range p.b[p.i : p.i+4] {
		var n byte
		switch {
		case c >= '0' && c <= '9':
			n = c - '0'
		case c >= 'a' && c <= 'f':
			n = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			n = c - 'A' + 10
		default:
			return 0, rej("syntax", "bad hex digit")
		}
		r = r<<4 | rune(n)
	}
	p.i += 4
	return r, nil
}

func (p *parser) str() (any, error) {
	p.i++
	var sb strings.Builder
	for {
		if p.i >= len(p.b) {
			return nil, rej("syntax", "unterminated string")
		}
		c := p.b[p.i]
		switch {
		case c == '"':
			p.i++
			return sb.String(), nil
		case c < 0x20:
			return nil, rej("control-char", "")
		case c == '\\':
			p.i++
			if p.i >= len(p.b) {
				return nil, rej("syntax", "unterminated escape")
			}
			e := p.b[p.i]
			p.i++
			switch e {
			case '"', '\\', '/':
				sb.WriteByte(e)
			case 'b':
				sb.WriteByte(8)
			case 'f':
				sb.WriteByte(12)
			case 'n':
				sb.WriteByte(10)
			case 'r':
				sb.WriteByte(13)
			case 't':
				sb.WriteByte(9)
			case 'u':
				r, err := p.hex4()
				if err != nil {
					return nil, err
				}
				if r >= 0xD800 && r <= 0xDBFF {
					if p.i+2 > len(p.b) || p.b[p.i] != '\\' || p.b[p.i+1] != 'u' {
						return nil, rej("lone-surrogate", "")
					}
					p.i += 2
					lo, err := p.hex4()
					if err != nil {
						return nil, err
					}
					if lo < 0xDC00 || lo > 0xDFFF {
						return nil, rej("lone-surrogate", "")
					}
					r = 0x10000 + (r-0xD800)<<10 + (lo - 0xDC00)
				} else if r >= 0xDC00 && r <= 0xDFFF {
					return nil, rej("lone-surrogate", "")
				}
				sb.WriteRune(r)
			default:
				return nil, rej("syntax", "bad escape")
			}
		default:
			sb.WriteByte(c)
			p.i++
		}
	}
}

func isDigit(c int) bool { return c >= '0' && c <= '9' }

func (p *parser) number() (any, error) {
	start := p.i
	if p.peek() == '-' {
		p.i++
	}
	switch c := p.peek(); {
	case c == '0':
		p.i++
		if isDigit(p.peek()) {
			return nil, rej("syntax", "leading zero")
		}
	case c >= '1' && c <= '9':
		for isDigit(p.peek()) {
			p.i++
		}
	default:
		return nil, rej("syntax", "digit expected")
	}
	if c := p.peek(); c == '.' || c == 'e' || c == 'E' {
		return nil, rej("float", "")
	}
	txt := string(p.b[start:p.i])
	if txt == "-0" {
		return nil, rej("negative-zero", "")
	}
	n, err := strconv.ParseInt(txt, 10, 64)
	if err != nil || n > MaxInt || n < -MaxInt {
		return nil, rej("int-range", txt)
	}
	return n, nil
}

// ---------- canonical encoder ----------

// Canonical encodes a generic value tree (nil, bool, string, integers, map[string]any, []any).
// Floats are accepted only if integral and within range (they arise from encoding/json decoding in callers).
func Canonical(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := enc(&buf, v, 0); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CanonicalJSON = ParseStrict followed by Canonical.
func CanonicalJSON(data []byte) ([]byte, error) {
	v, err := ParseStrict(data)
	if err != nil {
		return nil, err
	}
	return Canonical(v)
}

func encInt(buf *bytes.Buffer, n int64) error {
	if n > MaxInt || n < -MaxInt {
		return rej("int-range", strconv.FormatInt(n, 10))
	}
	buf.WriteString(strconv.FormatInt(n, 10))
	return nil
}

func enc(buf *bytes.Buffer, v any, d int) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		buf.WriteString(strconv.FormatBool(t))
	case string:
		return encStr(buf, t)
	case int:
		return encInt(buf, int64(t))
	case int32:
		return encInt(buf, int64(t))
	case int64:
		return encInt(buf, t)
	case uint64:
		if t > uint64(MaxInt) {
			return rej("int-range", strconv.FormatUint(t, 10))
		}
		return encInt(buf, int64(t))
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t != math.Trunc(t) {
			return rej("float", "")
		}
		if t == 0 && math.Signbit(t) {
			return rej("negative-zero", "")
		}
		if math.Abs(t) > float64(MaxInt) {
			return rej("int-range", "")
		}
		return encInt(buf, int64(t))
	case json.Number:
		s := t.String()
		if strings.ContainsAny(s, ".eE") {
			return rej("float", "")
		}
		n, err := t.Int64()
		if err != nil {
			return rej("int-range", s)
		}
		return encInt(buf, n)
	case map[string]any:
		if d+1 > MaxDepth {
			return rej("depth", "")
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			for i := 0; i < len(k); i++ {
				if k[i] >= 0x80 {
					return rej("non-ascii-key", "")
				}
			}
			keys = append(keys, k)
		}
		sort.Strings(keys) // bytewise; keys are ASCII so this equals code-point order
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := encStr(buf, k); err != nil {
				return err
			}
			buf.WriteByte(':')
			if err := enc(buf, t[k], d+1); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	case []any:
		if d+1 > MaxDepth {
			return rej("depth", "")
		}
		buf.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := enc(buf, x, d+1); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	default:
		return rej("unsupported-type", fmt.Sprintf("%T", v))
	}
	return nil
}

const hexLower = "0123456789abcdef"

// encStr: escape only '"', '\', and C0 controls (short forms \b \t \n \f \r, else \u00xx lowercase).
// Everything else, including DEL, U+2028, U+2029 and non-BMP, is written as raw UTF-8 (RFC 8785 compatible).
func encStr(buf *bytes.Buffer, s string) error {
	if !utf8.ValidString(s) {
		return rej("invalid-utf8", "")
	}
	buf.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			buf.WriteString(`\"`)
		case c == '\\':
			buf.WriteString(`\\`)
		case c == 8:
			buf.WriteString(`\b`)
		case c == 9:
			buf.WriteString(`\t`)
		case c == 10:
			buf.WriteString(`\n`)
		case c == 12:
			buf.WriteString(`\f`)
		case c == 13:
			buf.WriteString(`\r`)
		case c < 0x20:
			buf.WriteString(`\u00`)
			buf.WriteByte(hexLower[c>>4])
			buf.WriteByte(hexLower[c&15])
		default:
			buf.WriteByte(c)
		}
	}
	buf.WriteByte('"')
	return nil
}
