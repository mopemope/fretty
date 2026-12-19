package assetcredit

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptRole(t *testing.T) {
	data := []byte("model")
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	wrong := fmt.Sprintf("%x", sha256.Sum256([]byte("other")))
	const credit = `"author":"A","source":"https://www.tone3000.com/tones/x-1","license":"T3K"`
	for _, tc := range []struct {
		name, body string
		state      State
		role       string
	}{
		{"cab", `{` + credit + `,"sha256":"` + hash + `","role":"amp_cab"}`, Verified, "amp_cab"},
		{"none", `{` + credit + `,"sha256":"` + hash + `"}`, Verified, ""},
		{"unknown", `{` + credit + `,"sha256":"` + hash + `","role":"pedal"}`, Invalid, ""},
		{"wrong sha", `{` + credit + `,"sha256":"` + wrong + `","role":"amp_cab"}`, Invalid, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asset := filepath.Join(t.TempDir(), "x.nam")
			if err := os.WriteFile(asset, data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(asset+".credit", []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			r, state := ReadReceipt(asset, hash)
			if state != tc.state || r.Role != tc.role {
				t.Fatal(r, state)
			}
			cr, st := Read(asset, hash)
			if st != state || cr != r.Credit {
				t.Fatal(cr, st)
			}
		})
	}
}
