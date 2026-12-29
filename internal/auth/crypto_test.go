package auth

import "testing"

func TestEncryptDecryptSecret(t *testing.T) {
	master := "super-secret-master-key-for-byok"
	secret := "sk-proj-abc123xyz"

	ct, nonce, err := EncryptSecret(secret, master)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if ct == secret || ct == "" || nonce == "" {
		t.Fatalf("unexpected ciphertext or nonce")
	}

	got, err := DecryptSecret(ct, nonce, master)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if got != secret {
		t.Fatalf("expected %q, got %q", secret, got)
	}

	if _, err := DecryptSecret(ct, nonce, "wrong-master-key"); err == nil {
		t.Fatal("expected decryption with wrong master key to fail")
	}
}
