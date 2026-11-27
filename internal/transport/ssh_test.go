package transport

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestLockedIdentity(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	unlocked, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "fixture", []byte("unlock"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "identity")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, secret            string
		agent                   []ssh.Signer
		wantPassphrase, wantErr bool
	}{
		{"passphrase", "unlock", nil, true, false},
		{"agent", "", []ssh.Signer{unlocked}, false, false},
		{"separate login password with agent", "login", []ssh.Signer{unlocked}, false, false},
		{"needs passphrase", "", nil, false, true},
		{"wrong passphrase", "other", nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signer, used, err := privateSigner(path, tc.secret, tc.agent)
			if (err != nil) != tc.wantErr || used != tc.wantPassphrase {
				t.Fatalf("passphrase=%v, err=%v", used, err)
			}
			if err == nil && ssh.FingerprintSHA256(signer.PublicKey()) != ssh.FingerprintSHA256(unlocked.PublicKey()) {
				t.Fatal("wrong signer")
			}
		})
	}
}
