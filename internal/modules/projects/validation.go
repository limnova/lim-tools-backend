package projects

import (
	"crypto/sha256"
	"strings"
	"unicode/utf8"
)

func normalizeText(raw string, maxRunes int, invalidErr error) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes || strings.ContainsRune(value, 0) {
		return "", invalidErr
	}
	return value, nil
}

func normalizeName(raw string) (string, error) {
	return normalizeText(raw, MaxNameLength, ErrInvalidName)
}

func normalizeLabel(raw string) (string, error) {
	return normalizeText(raw, MaxLabelLength, ErrInvalidShareLabel)
}

func normalizeRole(role ShareRole, defaultRole ShareRole) (ShareRole, error) {
	if role == "" {
		role = defaultRole
	}
	if !role.Valid() {
		return "", ErrInvalidShareRole
	}
	return role, nil
}

func hashToken(token string) ([]byte, error) {
	if token == "" || len(token) > MaxTokenLength {
		return nil, ErrInvitation
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], nil
}
