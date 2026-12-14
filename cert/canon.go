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
