#!/usr/bin/env bash
# Linux/macOS/WSL only. This cluster has no TCP listener and uses a private socket.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."

root="${XDG_DATA_HOME:-$HOME/.local/share}/react-demo"
data="$root/postgres"
port=54329
bin="${PG_BINDIR:-}"
if [[ -z "$bin" ]] && command -v pg_config >/dev/null; then
  bin="$(pg_config --bindir)"
elif [[ -z "$bin" ]] && command -v pg_ctl >/dev/null; then
  bin="$(dirname "$(command -v pg_ctl)")"
elif [[ -z "$bin" ]]; then
  # A PostgreSQL distribution unpacked under the user's home on Linux.
  for prefix in "$HOME"/.local/opt/postgresql*/usr; do
    for path in "$prefix"/lib/postgresql/*/bin; do
      if [[ -x "$path/pg_ctl" ]]; then
        bin="$path"
        export LD_LIBRARY_PATH="$prefix/lib/$(uname -m)-linux-gnu${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
      fi
    done
  done
fi
if [[ ! -x "$bin/pg_ctl" || ! -x "$bin/initdb" ]]; then
  echo "Set PG_BINDIR to the directory containing pg_ctl and initdb." >&2
  exit 1
fi

ctl() { "$bin/pg_ctl" -D "$data" "$@"; }
dsn() { printf 'postgresql://react_demo@/%s?host=%s&port=%s&sslmode=disable' "$1" "$root" "$port"; }

case "${1:-}" in
  start)
    mkdir -p "$root"
    if [[ ! -O "$root" || -L "$root" ]]; then
      echo "Expected a private directory owned by the current user at $root" >&2
      exit 1
    fi
    chmod 700 "$root"
    if [[ ! -e "$data/PG_VERSION" ]]; then
      "$bin/initdb" -D "$data" -U postgres --encoding=UTF8 --no-locale --auth-local=trust --auth-host=reject
      # Never listen on a shared TCP port or put a socket in a public directory.
      printf "\nlisten_addresses = ''\nunix_socket_directories = '%s'\nunix_socket_permissions = 0700\nport = %s\n" \
        "${root//\'/\'\'}" "$port" >> "$data/postgresql.conf"
    fi
    if ! ctl status >/dev/null; then
      ctl -w start -l "$root/postgres.log"
    fi
    "$bin/psql" -X -v ON_ERROR_STOP=1 -h "$root" -p "$port" -U postgres -d postgres <<'SQL'
SELECT 'CREATE ROLE react_demo LOGIN' WHERE NOT EXISTS
  (SELECT FROM pg_roles WHERE rolname = 'react_demo') \gexec
SELECT 'CREATE DATABASE react_demo OWNER react_demo' WHERE NOT EXISTS
  (SELECT FROM pg_database WHERE datname = 'react_demo') \gexec
SELECT 'CREATE DATABASE react_demo_test OWNER react_demo' WHERE NOT EXISTS
  (SELECT FROM pg_database WHERE datname = 'react_demo_test') \gexec
SQL
    if [[ ! -e .env ]]; then
      printf 'REACT_DEMO_DATABASE_URL="%s"\n' "$(dsn react_demo)" > .env
    fi
    echo "Local database ready. Existing .env files are preserved."
    echo "REACT_DEMO_DATABASE_URL=$(dsn react_demo)"
    ;;
  stop) ctl -w stop -m fast ;;
  status) ctl status ;;
  test)
    shift
    REACT_DEMO_TEST_DATABASE_URL="$(dsn react_demo_test)" go test -count=1 "$@" ./...
    ;;
  *) echo "Usage: $0 {start|status|stop|test [go test flags]}" >&2; exit 2 ;;
esac
