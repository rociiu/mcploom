package secrets

import (
	"strings"
	"testing"
)

func newTestCipher(t *testing.T) *Cipher {
	t.Helper()
	keyB64, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	c, err := NewCipherFromString(keyB64)
	if err != nil {
		t.Fatalf("NewCipherFromString: %v", err)
	}
	return c
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	c := newTestCipher(t)
	cases := []string{"", "hunter2", `{"token":"abc","scopes":["a","b"]}`, strings.Repeat("x", 4096)}
	for _, pt := range cases {
		ct, err := c.EncryptString(pt)
		if err != nil {
			t.Fatalf("encrypt %q: %v", pt, err)
		}
		got, err := c.DecryptString(ct)
		if err != nil {
			t.Fatalf("decrypt %q: %v", pt, err)
		}
		if got != pt {
			t.Fatalf("round trip mismatch: got %q want %q", got, pt)
		}
	}
}

func TestEncryptIsNonDeterministic(t *testing.T) {
	c := newTestCipher(t)
	a, _ := c.EncryptString("same")
	b, _ := c.EncryptString("same")
	if a == b {
		t.Fatal("expected distinct ciphertexts for equal plaintext (random nonce)")
	}
}

func TestDecryptRejectsTamperedCiphertext(t *testing.T) {
	c := newTestCipher(t)
	ct, _ := c.EncryptString("secret")
	// Flip a character in the middle of the base64 blob.
	b := []byte(ct)
	mid := len(b) / 2
	if b[mid] == 'A' {
		b[mid] = 'B'
	} else {
		b[mid] = 'A'
	}
	if _, err := c.DecryptString(string(b)); err != ErrMalformedCiphertext {
		t.Fatalf("expected ErrMalformedCiphertext, got %v", err)
	}
}

func TestDecryptWithWrongKeyFails(t *testing.T) {
	c1 := newTestCipher(t)
	c2 := newTestCipher(t)
	ct, _ := c1.EncryptString("secret")
	if _, err := c2.DecryptString(ct); err != ErrMalformedCiphertext {
		t.Fatalf("expected ErrMalformedCiphertext with wrong key, got %v", err)
	}
}

func TestInvalidKeyRejected(t *testing.T) {
	if _, err := NewCipherFromString("too-short"); err != ErrInvalidKey {
		t.Fatalf("expected ErrInvalidKey, got %v", err)
	}
}
