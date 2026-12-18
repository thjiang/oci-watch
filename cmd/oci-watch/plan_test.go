package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"oci-watch/internal/capacity"
	"strings"
	"testing"
)

func TestPublicKeys(t *testing.T) {
	key := func(n byte) string {
		k, err := ssh.NewPublicKey(ed25519.PublicKey(bytes.Repeat([]byte{n}, ed25519.PublicKeySize)))
		if err != nil {
			t.Fatal(err)
		}
		return string(ssh.MarshalAuthorizedKey(k))
	}
	a, b := key(1), key(2)
	for _, s := range []string{"", a + a, a + "bad", a + b + a, "no-pty " + a + b} {
		if _, ok := keys(strings.NewReader(s)); ok {
			t.Fatal("accepted invalid keys")
		}
	}
	for i, input := range []string{a, a + b, a + b + key(3)} {
		if n, ok := keys(strings.NewReader(input)); !ok || n != i+1 {
			t.Fatal(n)
		}
	}
	if n, ok := keys(strings.NewReader("# comment\n" + a + b)); !ok || n != 2 {
		t.Fatal(n)
	}
}
func TestPlanOutput(t *testing.T) {
	p := capacity.October(capacity.Target{})
	p.ValidateLocal(2, true)
	var buf bytes.Buffer
	if writePlan(&buf, p, true) != 0 || !json.Valid(buf.Bytes()) || !strings.Contains(buf.String(), `"dryRun":true`) {
		t.Fatal(buf.String())
	}
	buf.Reset()
	p.Outcome = "BLOCKED"
	if writePlan(&buf, p, false) != 1 || !strings.Contains(buf.String(), "DRY RUN") {
		t.Fatal(buf.String())
	}
}
