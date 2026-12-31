package projects

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/limnova/lim-tools-backend/internal/platform/identity"
)

func TestNameValidation(t *testing.T) {
	maxName := strings.Repeat("项", MaxNameLength)
	name, err := normalizeName("  " + maxName + "\t")
	if err != nil || name != maxName {
		t.Fatalf("valid Unicode name rejected: %v", err)
	}
	for _, invalid := range []string{"\t \n", "a\x00b", "\xff", maxName + "目"} {
		if _, err := normalizeName(invalid); !errors.Is(err, ErrInvalidName) {
			t.Errorf("invalid name accepted: %q", invalid)
		}
	}
}

func TestLabelValidation(t *testing.T) {
	maxLabel := strings.Repeat("友", MaxLabelLength)
	label, err := normalizeLabel("  " + maxLabel + "\t")
	if err != nil || label != maxLabel {
		t.Fatalf("valid Unicode label rejected: %v", err)
	}
	for _, invalid := range []string{"", " \t\n", "a\x00b", "\xff", maxLabel + "人"} {
		if _, err := normalizeLabel(invalid); !errors.Is(err, ErrInvalidShareLabel) {
			t.Errorf("invalid label accepted: %q", invalid)
		}
	}
}

func TestRoleValidation(t *testing.T) {
	role, err := normalizeRole("", RoleViewer)
	if err != nil || role != RoleViewer {
		t.Fatalf("default role failed: %q, %v", role, err)
	}
	for _, valid := range []ShareRole{RoleViewer, RoleEditor} {
		got, err := normalizeRole(valid, "")
		if err != nil || got != valid {
			t.Errorf("valid role rejected: %q, %v", valid, err)
		}
	}
	for _, invalid := range []ShareRole{"", "owner", "admin"} {
		if _, err := normalizeRole(invalid, ""); !errors.Is(err, ErrInvalidShareRole) {
			t.Errorf("invalid role accepted: %q", invalid)
		}
	}
}

func TestInvalidPageNeverReachesRepository(t *testing.T) {
	service := NewService(nil)
	owner := identity.Actor{UserID: "user_owner", Owner: true}
	for _, pair := range [][2]int{{-1, 20}, {0, 0}, {0, MaxPageLimit + 1}} {
		if _, err := service.List(t.Context(), owner, int64(pair[0]), pair[1]); !errors.Is(err, ErrInvalidPage) {
			t.Errorf("invalid page accepted: %v", pair)
		}
	}
}

func TestAuthorizationGuards(t *testing.T) {
	service := NewService(nil)
	ctx := context.Background()
	owner := identity.Actor{UserID: "user_owner", Owner: true}
	guest := identity.Actor{UserID: "user_guest"}
	anon := identity.Actor{}

	if _, err := service.Create(ctx, guest, "demo"); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest create allowed: %v", err)
	}
	if err := service.Delete(ctx, guest, 1, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest delete allowed: %v", err)
	}
	if _, err := service.Invite(ctx, guest, 1, "friend", RoleViewer); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest invite allowed: %v", err)
	}
	if _, err := service.ListShares(ctx, guest, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest list shares allowed: %v", err)
	}
	if _, err := service.ChangeShareRole(ctx, guest, 1, 1, RoleEditor); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest change role allowed: %v", err)
	}
	if err := service.RevokeShare(ctx, guest, 1, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest revoke allowed: %v", err)
	}
	if _, err := service.PreviewInvitation(ctx, owner, "tok"); !errors.Is(err, ErrForbidden) {
		t.Errorf("owner preview allowed: %v", err)
	}
	if _, err := service.PreviewInvitation(ctx, anon, "tok"); !errors.Is(err, ErrForbidden) {
		t.Errorf("anonymous preview allowed: %v", err)
	}
	if _, err := service.AcceptInvitation(ctx, owner, "tok"); !errors.Is(err, ErrForbidden) {
		t.Errorf("owner accept allowed: %v", err)
	}
	if _, err := service.AcceptInvitation(ctx, anon, "tok"); !errors.Is(err, ErrForbidden) {
		t.Errorf("anonymous accept allowed: %v", err)
	}
}
