package secretbox_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"

	"personalfinance/backend/internal/secretbox"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func TestRoundTripAndTamper(t *testing.T) {
	box, err := secretbox.New(key(1))
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("access-sandbox-1234")
	ad := []byte("item-abc")

	ct, err := box.Seal(secret, ad)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, secret) {
		t.Fatal("ciphertext contains plaintext")
	}
	ct2, _ := box.Seal(secret, ad)
	if bytes.Equal(ct, ct2) {
		t.Fatal("two seals of the same plaintext must differ (random nonce)")
	}

	pt, err := box.Open(ct, ad)
	if err != nil || !bytes.Equal(pt, secret) {
		t.Fatalf("open = %q, %v", pt, err)
	}

	other, _ := secretbox.New(key(2))
	tampered := append([]byte(nil), ct...)
	tampered[len(tampered)-1] ^= 1

	cases := map[string]func() ([]byte, error){
		"wrong key":           func() ([]byte, error) { return other.Open(ct, ad) },
		"wrong context":       func() ([]byte, error) { return box.Open(ct, []byte("item-xyz")) },
		"tampered ciphertext": func() ([]byte, error) { return box.Open(tampered, ad) },
		"truncated":           func() ([]byte, error) { return box.Open(ct[:5], ad) },
		"empty":               func() ([]byte, error) { return box.Open(nil, ad) },
	}
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := open(); !errors.Is(err, secretbox.ErrDecrypt) {
				t.Fatalf("err = %v, want ErrDecrypt", err)
			}
		})
	}
}

func TestNewRejectsBadKeys(t *testing.T) {
	for name, k := range map[string]string{
		"not base64": "!!!",
		"too short":  base64.StdEncoding.EncodeToString(make([]byte, 16)),
		"too long":   base64.StdEncoding.EncodeToString(make([]byte, 33)),
		"empty":      "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := secretbox.New(k); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
