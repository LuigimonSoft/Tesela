// Package cert implements RFC 0002 (axc/1): canonical encoding, domain-separated
// hashing, evidence certificates, a verifier that COMPUTES validity, and structural patches.
package cert

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const Enc = "axc/1"

// Hash = SHA-256( "axc/1" 0x00 domain 0x00 u64be(len(data)) data ), rendered "sha256:<hex>".
func Hash(domain string, data []byte) string {
	h := sha256.New()
	h.Write([]byte(Enc))
	h.Write([]byte{0})
	h.Write([]byte(domain))
	h.Write([]byte{0})
	var l [8]byte
	binary.BigEndian.PutUint64(l[:], uint64(len(data)))
	h.Write(l[:])
	h.Write(data)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func HashFile(domain, path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Hash(domain, b), nil
}

// Canonical: UTF-8, object keys sorted bytewise (ASCII-only keys enforced), no insignificant
// whitespace, no HTML escaping, JSON numbers only as integers with |n| <= 2^53 (I64 and seeds travel as strings).
func Canonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var any1 any
	if err := dec.Decode(&any1); err != nil {
		return nil, err
	}
	if err := checkTree(any1); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(any1); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func checkTree(v any) error {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			for i := 0; i < len(k); i++ {
				if k[i] >= 0x80 {
					return fmt.Errorf("non-ASCII key %q", k)
				}
			}
			if err := checkTree(x); err != nil {
				return err
			}
		}
	case []any:
		for _, x := range t {
			if err := checkTree(x); err != nil {
				return err
			}
		}
	case json.Number:
		s := t.String()
		if strings.ContainsAny(s, ".eE") {
			return fmt.Errorf("floating-point number %s not allowed in axc/1", s)
		}
		n, err := t.Int64()
		if err != nil || n > 1<<53 || n < -(1<<53) {
			return fmt.Errorf("integer %s outside ±2^53 must be a string", s)
		}
	}
	return nil
}

// SourceManifest hashes every .go/.mod/.py file under root (excluding results/ and bin/), sorted by path.
func SourceManifest(root string) (string, []string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "results" || rel == "bin" || rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, ".py") || rel == "go.mod" {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	sort.Strings(files)
	var buf bytes.Buffer
	for _, f := range files {
		h, err := HashFile("file", filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			return "", nil, err
		}
		buf.WriteString(f + "\x00" + h + "\n")
	}
	return Hash("manifest", buf.Bytes()), files, nil
}
