package api_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/limnova/lim-tools-backend/internal/app"
	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

func testSession(_ context.Context, token string) (identity.Actor, error) {
	switch token {
	case "owner", "private-token":
		return identity.Actor{UserID: "user_owner", Owner: true}, nil
	case "friend", "other":
		return identity.Actor{UserID: "user_" + token}, nil
	default:
		return identity.Actor{}, errors.New("unknown test session")
	}
}

// Existing project contract tests run as the owner, through the same middleware.
func ownerHandler(repo projects.Repository, ping func(context.Context) error, log *slog.Logger) http.Handler {
	h := app.NewHandler(repo, ping, log, testSession)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", "Bearer owner")
		}
		h.ServeHTTP(w, r)
	})
}
