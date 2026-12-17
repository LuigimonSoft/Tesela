package cert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression for ISSUES I-017: macOS AppleDouble files must not change a certificate's source identity.
func TestManifestIgnoresAppleDoubleFiles(t *testing.T) {
	root, cp := mini(t)
	os.WriteFile(filepath.Join(root, "core", "._gen.go"), []byte("\x00\x05\x16\x07 resource fork"), 0o644)
	os.WriteFile(filepath.Join(root, "._helper.py"), []byte("junk"), 0o644)
	if vd, _ := VerifyFile(cp, root); !vd.AllOK {
		t.Fatalf("AppleDouble files must not make a certificate obsolete: %+v", vd.Items)
	}
}

func TestManifestStillCountsRealSourcesIncludingUnderscoreFiles(t *testing.T) {
	for _, name := range []string{"real.py", "_helper.go", "core/extra.go"} {
		root, cp := mini(t)
		os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("x\n"), 0o644)
		vd, _ := VerifyFile(cp, root)
		if vd.AllOK || !strings.Contains(strings.Join(vd.Items[0].Reasons, ";"), "extra=[") {
			t.Fatalf("a new source file %q must change the identity and be named: %+v", name, vd.Items[0].Reasons)
		}
	}
}
