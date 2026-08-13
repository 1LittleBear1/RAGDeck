package service

import "testing"

func TestModelCredentialCipherRoundTrip(t *testing.T) {
	cipher, err := NewModelCredentialCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cipher.Encrypt("sk-secret")
	if err != nil {
		t.Fatal(err)
	}
	if encoded == "sk-secret" {
		t.Fatal("密文不得等于明文")
	}
	plain, err := cipher.Decrypt(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "sk-secret" {
		t.Fatalf("解密结果 = %q", plain)
	}
}
