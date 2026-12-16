package projects

import (
	"errors"
	"strings"
	"testing"
)

func TestNameValidation(t *testing.T) {
	maxName := strings.Repeat("项", 100)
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

func TestInvalidPageNeverReachesRepository(t *testing.T) {
	service := NewService(nil)
	for _, pair := range [][2]int{{-1, 20}, {0, 0}, {0, 101}} {
		if _, err := service.List(t.Context(), int64(pair[0]), pair[1]); !errors.Is(err, ErrInvalidPage) {
			t.Errorf("invalid page accepted: %v", pair)
		}
	}
}
