package config

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr        string
	DatabaseURL string
	LogLevel    slog.Level
	ClerkIssuer string
	AppOrigin   string
	OwnerID     string
	ClerkJWTKey string
}

func Load() (Config, error) {
	values, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("could not read backend/.env, check its format and permissions")
	}
	return parse(func(key, fallback string) string {
		if value, found := os.LookupEnv(key); found {
			return value
		}
		if value, found := values[key]; found {
			return value
		}
		return fallback
	})
}

func parse(get func(string, string) string) (Config, error) {
	cfg := Config{
		ClerkIssuer: strings.TrimSpace(get("CLERK_ISSUER", "")),
		AppOrigin:   strings.TrimSpace(get("APP_ORIGIN", "")),
		OwnerID:     strings.TrimSpace(get("CLERK_OWNER_ID", "")),
		ClerkJWTKey: strings.TrimSpace(get("CLERK_JWT_KEY", "")),
		Addr:        get("REACT_DEMO_ADDR", "127.0.0.1:8080"),
		DatabaseURL: strings.TrimSpace(get("REACT_DEMO_DATABASE_URL", "")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("REACT_DEMO_DATABASE_URL is required, see backend/.env.example")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host == "" || portErr != nil || n == 0 {
		return Config{}, errors.New("REACT_DEMO_ADDR must specify a host and port")
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(get("REACT_DEMO_LOG_LEVEL", "info"))); err != nil {
		return Config{}, errors.New("invalid REACT_DEMO_LOG_LEVEL")
	}
	return cfg, nil
}
