package secret

import "testing"

func TestRoundTrip(t *testing.T) {
	if !Supported() {
		if _, err := Protect("x"); err != ErrUnsupported {
			t.Fatal(err)
		}
		t.Skip("no per-user protection on this system")
	}
	enc, err := Protect("p@ss wörd")
	if err != nil || enc == "" || enc == "p@ss wörd" {
		t.Fatal(enc, err)
	}
	dec, err := Unprotect(enc)
	if err != nil || dec != "p@ss wörd" {
		t.Fatal(dec, err)
	}
	if _, err := Unprotect("bm90IGEgYmxvYg=="); err == nil {
		t.Fatal("garbage decrypted")
	}
}
