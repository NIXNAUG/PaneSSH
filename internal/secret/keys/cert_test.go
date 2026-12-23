package keys

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func signCert(t *testing.T, pub ssh.PublicKey, kind uint32, before uint64) []byte {
	t.Helper()
	_, caPriv, _ := ed25519.GenerateKey(rand.Reader)
	ca, _ := ssh.NewSignerFromKey(caPriv)
	c := &ssh.Certificate{Key: pub, CertType: kind, KeyId: "alice@ops", ValidPrincipals: []string{"alice", "root"},
		ValidAfter: 1700000000, ValidBefore: before}
	if err := c.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	return []byte(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(c))) + " alice@laptop\n")
}
