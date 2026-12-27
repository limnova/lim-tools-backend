// Package identity verifies a Clerk session before any business handler runs.
package identity

import (
	"context"
	"crypto/rsa"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
)

type Actor struct {
	UserID string `json:"userId"`
	Owner  bool   `json:"owner"`
}

type Verify func(context.Context, string) (Actor, error)

type contextKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, contextKey{}, actor)
}

func From(ctx context.Context) Actor {
	actor, _ := ctx.Value(contextKey{}).(Actor)
	return actor
}

var userID = regexp.MustCompile(`^user_[a-zA-Z0-9_-]{1,120}$`)
var invalidSession = errors.New("invalid Clerk session")

func validOrigin(raw string, local bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || (local && u.Scheme == "http" &&
		(u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}

type sessionStatus struct {
	Status string `json:"sts"`
}

func NewClerk(issuer, origin, owner, publicKey string) (Verify, error) {
	if !validOrigin(issuer, false) || !validOrigin(origin, true) || !userID.MatchString(owner) {
		return nil, errors.New("configure CLERK_ISSUER, APP_ORIGIN and CLERK_OWNER_ID in backend/.env")
	}
	key, err := clerk.JSONWebKeyFromPEM(strings.ReplaceAll(publicKey, `\n`, "\n"))
	if err != nil {
		return nil, errors.New("CLERK_JWT_KEY must contain the Clerk JWT public key (PEM)")
	}
	if pub, ok := key.Key.(*rsa.PublicKey); !ok || pub.N.BitLen() < 2048 {
		return nil, errors.New("CLERK_JWT_KEY must be an RSA public key of at least 2048 bits")
	}
	return func(ctx context.Context, token string) (Actor, error) {
		var status sessionStatus
		claims, err := jwt.Verify(ctx, &jwt.VerifyParams{
			Token: token, JWK: key,
			Leeway:                  2 * time.Second,
			AuthorizedPartyHandler:  func(party string) bool { return party == origin },
			CustomClaimsConstructor: func(context.Context) any { return &status },
		})
		if err != nil || claims.Issuer != issuer || claims.SessionID == "" ||
			claims.Expiry == nil || claims.IssuedAt == nil || !userID.MatchString(claims.Subject) ||
			(status.Status != "" && status.Status != "active") || len(claims.Actor) != 0 {
			return Actor{}, invalidSession
		}
		// Allow a small clock difference for iat only. Keep exp and nbf strict.
		now := time.Now().Unix()
		if *claims.Expiry <= now || (claims.NotBefore != nil && *claims.NotBefore > now) {
			return Actor{}, invalidSession
		}
		return Actor{UserID: claims.Subject, Owner: claims.Subject == owner}, nil
	}, nil
}
