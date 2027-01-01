//go:build linux

package update

import (
	"bytes"
	"os"
	"testing"
)

func TestOpenWrtELFRejectsNonExecutable(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("fixture"), make([]byte, 52)} {
		if ValidateOpenWrtExecutable(bytes.NewReader(b)) == nil {
			t.Fatal("invalid binary accepted")
		}
	}
	// Optional exact real locally built MIPS artifact. Mandatory package-level
	// qualification belongs to the CI and device test, not a fake ELF fixture.
	if path := os.Getenv("FMHC_TEST_MIPS_ELF"); path != "" {
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = ValidateOpenWrtExecutable(f); e != nil {
			t.Fatal(e)
		}
	}
}
