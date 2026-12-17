// Package cert implements RFC 0002 (axc/1): canonical encoding, domain-separated
// hashing, evidence certificates, a verifier that COMPUTES validity, and structural patches.
package cert

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	Enc = "axc/1"
	// EncRev is the normative revision of axc/1 (docs/AXC1-SPEC.md §10). Certificates carry it, covered by their id.
	EncRev = "1.2"
	// HashLabel marks DOMAIN-SEPARATED hashes. A conventional SHA-256 (sha256sum) is written "sha256:<hex>" and is a different value.
	HashLabel = "axc1-sha256:"
)

// Hash = SHA-256( "axc/1" 0x00 domain 0x00 u64be(len(data)) data ), rendered "axc1-sha256:<hex>".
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
	return HashLabel + hex.EncodeToString(h.Sum(nil))
}

func HashFile(domain, path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Hash(domain, b), nil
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
			// AppleDouble files ("._name") are macOS resource-fork metadata created when files are copied to some
			// file systems; they are not source (Go's toolchain ignores any file starting with '.' or '_'). Counting
			// them made an Apple M4 certificate differ from a Linux one although all 24 real source files were
			// byte-identical (ISSUES I-017). Files starting with a plain '_' are still counted: that is conservative.
			if !strings.HasPrefix(filepath.Base(rel), "._") {
				files = append(files, rel)
			}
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

// SourceInventory returns the manifest hash plus the per-file list it was computed from, so a verifier can say
// WHICH file differs instead of only "manifest changed".
func SourceInventory(root string) (string, []any, error) {
	m, files, err := SourceManifest(root)
	if err != nil {
		return "", nil, err
	}
	var entries []any
	for _, f := range files {
		h, err := HashFile("file", filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			return "", nil, err
		}
		entries = append(entries, map[string]any{"path": f, "hash": h})
	}
	if entries == nil {
		entries = []any{}
	}
	return m, entries, nil
}

// SpecPins returns the hashes that pin the normative axc/1 text and its reference vectors.
func SpecPins(root string) (spec, vectors string, err error) {
	if spec, err = HashFile("file", filepath.Join(root, "docs", "AXC1-SPEC.md")); err != nil {
		return
	}
	vectors, err = HashFile("file", filepath.Join(root, "spec", "axc1-vectors.json"))
	return
}
