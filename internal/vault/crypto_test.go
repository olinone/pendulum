package vault

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("GenerateSalt: %v", err)
	}
	params := KDFParams{Time: 1, Memory: 16 * 1024, Threads: 1, KeyLen: KeyLen}
	key := DeriveKey("master-password", salt, params)
	defer ZeroBytes(key)

	aad := []byte("envs/dev.json")
	plain := []byte("super-secret-token")

	ct, err := Encrypt(key, plain, aad)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	got, err := Decrypt(key, ct, aad)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("expected %q, got %q", plain, got)
	}

	// Wrong AAD must fail authentication.
	if _, err := Decrypt(key, ct, []byte("envs/prod.json")); err == nil {
		t.Fatal("expected decryption failure with mismatched AAD")
	}
}

func TestProductionKDFParams(t *testing.T) {
	prod := ProductionKDFParams()
	wantProd := KDFParams{
		Time:    DefaultArgonTime,
		Memory:  DefaultArgonMemory,
		Threads: DefaultArgonThreads,
		KeyLen:  KeyLen,
	}
	if prod != wantProd {
		t.Fatalf("ProductionKDFParams() = %+v, want %+v", prod, wantProd)
	}
	if prod.Time != 3 || prod.Memory != 64*1024 || prod.Threads != 4 || prod.KeyLen != 32 {
		t.Fatalf("unexpected production KDF constants: %+v", prod)
	}

	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("GenerateSalt: %v", err)
	}
	key := DeriveKey("master-password", salt, prod)
	defer ZeroBytes(key)
	if len(key) != int(KeyLen) || bytes.Equal(key, make([]byte, KeyLen)) {
		t.Fatalf("expected non-zero %d-byte key from production Argon2id", KeyLen)
	}

	gotTest := DefaultKDFParams()
	wantTest := KDFParams{Time: 1, Memory: 64, Threads: 1, KeyLen: KeyLen}
	if gotTest != wantTest {
		t.Fatalf("DefaultKDFParams() under go test = %+v, want %+v", gotTest, wantTest)
	}
}

func TestValidateKDFParams(t *testing.T) {
	if err := ValidateKDFParams(ProductionKDFParams()); err != nil {
		t.Fatalf("ProductionKDFParams should be valid: %v", err)
	}
	if err := ValidateKDFParams(DefaultKDFParams()); err != nil {
		t.Fatalf("DefaultKDFParams should be valid: %v", err)
	}

	invalid := []KDFParams{
		{},
		{Time: 0, Memory: 64, Threads: 1, KeyLen: KeyLen},
		{Time: 1, Memory: 64, Threads: 0, KeyLen: KeyLen},
		{Time: 1, Memory: 4, Threads: 1, KeyLen: KeyLen},
		{Time: 1, Memory: 64, Threads: 1, KeyLen: 16},
		{Time: 1, Memory: 2 * 1024 * 1024, Threads: 1, KeyLen: KeyLen},
	}
	for _, p := range invalid {
		if err := ValidateKDFParams(p); err == nil {
			t.Fatalf("expected ValidateKDFParams(%+v) to fail", p)
		}
	}
}
