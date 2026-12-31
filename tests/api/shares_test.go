package api_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/limnova/lim-tools-backend/internal/app"
	"github.com/limnova/lim-tools-backend/internal/modules/projects"
	"github.com/limnova/lim-tools-backend/internal/modules/projects/postgres"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

const acceptURL = "/api/v1/shares/accept"
const previewURL = "/api/v1/shares/preview"

func asUser(h http.Handler, user, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		req.Header.Set("Authorization", "Bearer "+user)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthentication(t *testing.T) {
	h := app.NewHandler(nil, nil, slog.New(slog.DiscardHandler), testSession)
	for _, tc := range [][2]string{
		{"GET", collection}, {"HEAD", collection + "/1"}, {"POST", collection},
		{"DELETE", collection + "/1?version=1"}, {"GET", "/api/v1/me"},
		{"GET", collection + "/1/shares"}, {"POST", acceptURL}, {"POST", previewURL},
	} {
		for _, user := range []string{"", "invalid"} {
			rec := asUser(h, user, tc[0], tc[1], "")
			expect(t, rec, 401)
			if rec.Header().Get("Cache-Control") != "private, no-store" || rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Error("missing private response headers")
			}
		}
	}
	expect(t, asUser(h, "", "GET", "/healthz", ""), 200)
	me := decode[identity.Actor](t, asUser(h, "friend", "GET", "/api/v1/me", ""), 200)
	if me.Owner || me.UserID != "user_friend" {
		t.Fatalf("wrong user %+v", me)
	}
	expect(t, asUser(h, "friend", "POST", collection, `{"name":"not allowed"}`), 403)
	expect(t, asUser(h, "friend", "DELETE", collection+"/1?version=1", ""), 403)
	expect(t, asUser(h, "friend", "POST", collection+"/1/shares", `{"label":"guest"}`), 403)
	expect(t, asUser(h, "owner", "POST", collection+"/1/shares", `{"label":"guest","role":"owner"}`), 422)
}

func testShares(t *testing.T, db *sql.DB) {
	h := app.NewHandler(postgres.New(db), nil, slog.New(slog.DiscardHandler), testSession)
	do := func(user, method, path, body string) *httptest.ResponseRecorder {
		return asUser(h, user, method, path, body)
	}
	create := func(name string) string {
		project := decode[projects.Project](t, do("owner", "POST", collection, `{"name":"`+name+`"}`), 201)
		if project.Access != "owner" {
			t.Fatalf("bad owner project %+v", project)
		}
		return fmt.Sprintf("%s/%d", collection, project.ID)
	}
	private := create("private")
	shared := create("shared")
	shares := shared + "/shares"
	invite := func() projects.Invitation {
		result := decode[projects.Invitation](t, do("owner", "POST", shares, `{"label":" My friend "}`), 201)
		if result.Token == "" || result.Share.Role != "viewer" || result.Share.Label != "My friend" {
			t.Fatal("invalid invitation")
		}
		return result
	}
	claim := func(user, token string) *httptest.ResponseRecorder {
		return do(user, "POST", acceptURL, `{"token":"`+token+`"}`)
	}
	preview := func(token string) *httptest.ResponseRecorder {
		return do("friend", "POST", previewURL, `{"token":"`+token+`"}`)
	}
	page := func(user string) projects.Page {
		return decode[projects.Page](t, do(user, "GET", collection+"?limit=1", ""), 200)
	}
	if len(page("friend").Items) != 0 {
		t.Fatal("private project leaked")
	}
	expect(t, do("friend", "GET", private, ""), 404)
	expect(t, do("friend", "HEAD", private, ""), 404)
	expect(t, do("friend", "PUT", private, `{"name":"leak","version":1}`), 404)
	expect(t, do("friend", "GET", shares, ""), 403)
	invitation := invite()
	id := invitation.Share.ID
	grant := fmt.Sprintf("%s/%d", shares, id)
	list := do("owner", "GET", shares, "")
	expect(t, list, 200)
	if strings.Contains(list.Body.String(), invitation.Token) || strings.Contains(list.Body.String(), "token") {
		t.Fatal("secret exposed in list")
	}
	expect(t, claim("owner", invitation.Token), 403)
	for range 2 {
		details := decode[map[string]any](t, preview(invitation.Token), 200)
		if len(details) != 2 || details["name"] != "shared" || details["role"] != "viewer" {
			t.Fatal("preview should only return the project name and role")
		}
		expect(t, do("friend", "GET", shared, ""), 404)
	}
	expect(t, claim("friend", invitation.Token), 200)
	expect(t, preview(invitation.Token), 410)
	expect(t, claim("other", invitation.Token), 410)
	if len(page("other").Items) != 0 {
		t.Fatal("reused invitation")
	}
	guestPage := page("friend")
	if len(guestPage.Items) != 1 || guestPage.Items[0].Name != "shared" || guestPage.Items[0].Access != "viewer" || guestPage.NextAfter != 0 {
		t.Fatalf("incorrect page: %+v", guestPage)
	}
	expect(t, do("friend", "PUT", shared, `{"name":"rename","version":1}`), 403)
	expect(t, do("friend", "DELETE", grant, ""), 403)
	expect(t, do("friend", "PUT", grant, `{"role":"editor"}`), 403)
	expect(t, do("owner", "PUT", fmt.Sprintf("%s/shares/%d", private, id), `{"role":"editor"}`), 404)
	expect(t, do("owner", "PUT", grant, `{"role":"editor"}`), 200)
	edited := decode[projects.Project](t, do("friend", "PUT", shared, `{"name":"rename","version":1}`), 200)
	if edited.Access != "editor" || edited.Version != 2 {
		t.Fatal("bad editor response")
	}
	expect(t, do("friend", "DELETE", shared+"?version=2", ""), 403)
	expect(t, claim("friend", invite().Token), 409)
	expect(t, do("owner", "PUT", grant, `{"role":"viewer"}`), 200)
	expect(t, do("friend", "PUT", shared, `{"name":"no","version":2}`), 403)
	expect(t, do("owner", "DELETE", grant, ""), 204)
	expect(t, do("friend", "GET", shared, ""), 404)
	expired := invite()
	if _, err := db.ExecContext(t.Context(), "UPDATE project_shares SET expires_at=now()-interval '1 minute' WHERE id=$1", expired.Share.ID); err != nil {
		t.Fatal(err)
	}
	expect(t, claim("other", expired.Token), 410)
	expect(t, preview(expired.Token), 410)
	revoked := invite()
	expect(t, do("owner", "DELETE", fmt.Sprintf("%s/%d", shares, revoked.Share.ID), ""), 204)
	expect(t, claim("other", revoked.Token), 410)
	expect(t, preview(revoked.Token), 410)
	race := invite()
	status := make(chan int, 2)
	for _, user := range []string{"friend", "other"} {
		go func() { status <- claim(user, race.Token).Code }()
	}
	a, b := <-status, <-status
	if !(a == 200 && b == 410 || a == 410 && b == 200) {
		t.Fatalf("double claim: %d %d", a, b)
	}
	var active int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM project_shares WHERE user_id IS NOT NULL AND token_hash IS NULL").Scan(&active); err != nil || active != 1 {
		t.Fatalf("accepted rows: %d %v", active, err)
	}
	// Verify server-side expired flag and UTC timestamps on share listing.
	expiredCheck := invite()
	if _, err := db.ExecContext(t.Context(), "UPDATE project_shares SET expires_at=now()-interval '1 minute' WHERE id=$1", expiredCheck.Share.ID); err != nil {
		t.Fatal(err)
	}
	sharePage := decode[struct{ Items []projects.Share }](t, do("owner", "GET", shares, ""), 200)
	var sawExpired, sawAccepted bool
	for _, item := range sharePage.Items {
		if item.ExpiresAt.Location().String() != "UTC" {
			t.Errorf("expiresAt not UTC: %v", item.ExpiresAt)
		}
		if item.ID == expiredCheck.Share.ID && item.Expired {
			sawExpired = true
		}
		if item.AcceptedAt != nil {
			if item.AcceptedAt.Location().String() != "UTC" {
				t.Errorf("acceptedAt not UTC: %v", item.AcceptedAt)
			}
			if item.Expired {
				t.Errorf("accepted share marked expired: %+v", item)
			}
			sawAccepted = true
		}
	}
	if !sawExpired || !sawAccepted {
		t.Fatalf("expected both expired and accepted shares, got %+v", sharePage.Items)
	}
	expect(t, do("owner", "DELETE", shared+"?version=2", ""), 204)
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM project_shares").Scan(&active); err != nil || active != 0 {
		t.Fatalf("orphaned shares %d %v", active, err)
	}
}

func TestInvalidBearerHeaders(t *testing.T) {
	h := app.NewHandler(nil, nil, slog.New(slog.DiscardHandler), testSession)
	for _, headers := range [][]string{{"Bearer owner", "Bearer friend"}, {"Basic owner"}, {"Bearer  owner"}, {"Bearer owner,friend"}} {
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.Header["Authorization"] = headers
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		expect(t, rec, 401)
		if !json.Valid(rec.Body.Bytes()) {
			t.Fatal("invalid problem response")
		}
	}
}
