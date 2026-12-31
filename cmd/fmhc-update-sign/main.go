// The signer runs only on a trusted publishing host, never on a router.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

func fail(s string) { fmt.Fprintln(os.Stderr, s); os.Exit(1) }
func main() {
	generate := flag.String("generate-key", "", "new private directory to hold a signing seed and public key")
	input := flag.String("manifest", "", "unsigned manifest template JSON")
	pkg := flag.String("package", "", "exact qualified portable OpenWrt ZIP")
	out := flag.String("out", "", "new output directory")
	flag.Parse()
	if *generate != "" {
		if *input != "" || *pkg != "" || *out != "" {
			fail("incompatible arguments")
		}
		if err := os.Mkdir(*generate, 0700); err != nil {
			fail("key directory must be new")
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fail("key generation failed")
		}
		if err = os.WriteFile(filepath.Join(*generate, "signing-seed.txt"), []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0600); err != nil {
			fail("seed write failed")
		}
		if err = os.WriteFile(filepath.Join(*generate, "public-key.txt"), []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0600); err != nil {
			fail("public key write failed")
		}
		fmt.Println("Key files generated. Never commit signing-seed.txt.")
		return
	}
	if *input == "" || *pkg == "" || *out == "" {
		fail("manifest, package and out required")
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("FMHC_UPDATE_SIGNING_SEED")))
	if err != nil || len(seed) != ed25519.SeedSize {
		fail("signing secret missing or invalid")
	}
	os.Unsetenv("FMHC_UPDATE_SIGNING_SEED")
	private := ed25519.NewKeyFromSeed(seed)
	for i := range seed {
		seed[i] = 0
	}
	if !update.MatchesTrustAnchor(private.Public().(ed25519.PublicKey)) {
		fail("signing key does not match embedded public key")
	}
	raw, err := os.ReadFile(*input)
	if err != nil || len(raw) > 64<<10 {
		fail("manifest template unreadable")
	}
	var m update.Manifest
	if json.Unmarshal(raw, &m) != nil || m.Files != nil {
		fail("manifest template invalid")
	}
	files, err := update.InspectPackage(*pkg, m)
	if err != nil {
		fail(err.Error())
	}
	m.Files = files
	now := time.Now().UTC()
	if err = m.Validate(now); err != nil {
		fail(err.Error())
	}
	raw, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		fail("manifest encoding failed")
	}
	raw = append(raw, '\n')
	signature := ed25519.Sign(private, raw)
	if _, err = update.Verify(raw, signature, private.Public().(ed25519.PublicKey), m.MinUpdater, now); err != nil {
		fail(err.Error())
	}
	if err = os.Mkdir(*out, 0700); err != nil {
		fail("output directory must be new")
	}
	if err = os.WriteFile(filepath.Join(*out, "openwrt.json"), raw, 0644); err != nil {
		fail("manifest write failed")
	}
	if err = os.WriteFile(filepath.Join(*out, "openwrt.json.sig"), []byte(base64.StdEncoding.EncodeToString(signature)+"\n"), 0644); err != nil {
		fail("signature write failed")
	}
	fmt.Println("FMHC_SIGNED_MANIFEST=PASS")
}
