package history

import (
	"strings"
	"testing"
)

// The fast archive parser must accept exactly the previous anchored regex language.
func TestRollupLexicalParity(t *testing.T) {
	for _, n := range []int{24, 32, 40, 64} {
		for _, v := range []string{"", strings.Repeat("a", n), strings.Repeat("1", n), strings.Repeat("f", n), strings.Repeat("A", n), strings.Repeat("0", n-1), strings.Repeat("0", n+1), strings.Repeat("0", n-1) + "\n", strings.Repeat("0", n-1) + "\xff"} {
			var want bool
			switch n {
			case 24:
				want = validDeviceID.MatchString("dev-" + v)
			case 32:
				want = validRunID.MatchString(v)
			case 40:
				want = archiveCommit.MatchString(v)
			case 64:
				want = seriesID.MatchString(v)
			}
			if got := validLowerHex(v, n); got != want {
				t.Fatalf("length %d value %q: got %v want %v", n, v, got, want)
			}
		}
		for b := 0; b < 256; b++ {
			v := strings.Repeat("a", n-1) + string([]byte{byte(b)})
			want := (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f')
			if validLowerHex(v, n) != want {
				t.Fatalf("byte %d in length %d", b, n)
			}
		}
	}
	for _, v := range []string{"dev-" + strings.Repeat("f", 24), "DEV-" + strings.Repeat("f", 24), "dev-", "xdev-" + strings.Repeat("f", 24), ""} {
		if validRollupDeviceID(v) != validDeviceID.MatchString(v) {
			t.Fatalf("device ID %q", v)
		}
	}
	for _, v := range []string{"unknown", "Unknown", strings.Repeat("f", 40), strings.Repeat("f", 41), ""} {
		if validRollupCommit(v) != archiveCommit.MatchString(v) {
			t.Fatalf("commit %q", v)
		}
	}
}

func BenchmarkRollupIdentifierValidation(b *testing.B) {
	id := strings.Repeat("a", 64)
	b.Run("regexp", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if !seriesID.MatchString(id) {
				b.Fatal("invalid ID")
			}
		}
	})
	b.Run("bounded_ascii", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if !validLowerHex(id, 64) {
				b.Fatal("invalid ID")
			}
		}
	})
}
