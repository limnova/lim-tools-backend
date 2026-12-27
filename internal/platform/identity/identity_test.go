package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func TestVerifyClerk(t *testing.T) {
	const issuer = "https://sample.clerk.accounts.dev"
	const origin = "http://localhost:5173"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	public := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data}))
	verify, err := NewClerk(issuer, origin, "user_owner", public)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][4]string{
		{"", origin, "user_owner", public}, {issuer, "http://example.com", "user_owner", public},
		{issuer, origin + "/", "user_owner", public}, {issuer, origin, "", public}, {issuer, origin, "user_owner", ""},
	} {
		if _, err := NewClerk(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Error("accepted invalid config")
		}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	for _, tc := range []struct {
		name         string
		claim        string
		value        any
		valid, owner bool
	}{
		{"owner", "sub", "user_owner", true, true},
		{"guest-cannot-self-promote", "owner", true, true, false},
		{"wrong-party", "azp", "http://localhost:9000", false, false},
		{"missing-party", "azp", nil, false, false},
		{"wrong-instance", "iss", "https://other.clerk.accounts.dev", false, false},
		{"no-session", "sid", "", false, false},
		{"no-subject", "sub", "", false, false},
		{"no-expiry", "exp", nil, false, false},
		{"slight-issuer-clock-skew", "iat", now + 2, true, false},
		{"issued-too-far-ahead", "iat", now + 5, false, false},
		{"just-expired", "exp", now - 1, false, false},
		{"not-yet-valid", "nbf", now + 2, false, false},
		{"expired", "exp", now - 10, false, false},
		{"future", "nbf", now + 120, false, false},
		{"pending", "sts", "pending", false, false},
		{"impersonation", "act", map[string]string{"sub": "user_actor"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := map[string]any{"sub": "user_friend", "sid": "sess_1", "iss": issuer, "azp": origin, "iat": now, "exp": now + 60, "v": 2}
			claims[tc.claim] = tc.value
			token, err := jwt.Signed(signer).Claims(claims).Serialize()
			if err != nil {
				t.Fatal(err)
			}
			actor, err := verify(t.Context(), token)
			if (err == nil) != tc.valid || actor.Owner != tc.owner {
				t.Fatalf("unexpected actor %+v, %v", actor, err)
			}
			if _, err := verify(t.Context(), token+"tampered"); err == nil {
				t.Error("invalid signature accepted")
			}
		})
	}
}
