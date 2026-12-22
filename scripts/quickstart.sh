#!/usr/bin/env bash
#
# HHF Portfolio — Linux quick-start installer.
#
# One command, run as root, installs the tracker as a systemd service on port
# 8127 of this machine, which your phone and other computers can open too:
#
#   curl -fsSL https://raw.githubusercontent.com/chinmay28/HHF/main/scripts/quickstart.sh | sudo bash
#
# and the same command with a flag takes it off again, keeping your record:
#
#   curl -fsSL https://raw.githubusercontent.com/chinmay28/HHF/main/scripts/quickstart.sh | sudo bash -s -- --uninstall
#
# Re-running the install upgrades in place. It is meant to be safe to repeat:
#
#   * The record lives at $HHF_DATA_DIR/hhf.json, outside everything this
#     script rewrites, and is copied to $HHF_DATA_DIR/backups before each
#     upgrade.
#   * The new binary is built while the old one keeps serving. If the build
#     fails, the running service is untouched.
#   * After the restart the service is asked for /api/health. If it does not
#     answer, the previous binary is put back and restarted.
#
# The binary is built from source: one static Go binary with the web client
# already inside it. Go is needed only for the build; if there is no Go 1.25
# or later on the machine, one is downloaded into $HHF_PREFIX/go, used for the
# build, and removed again by --uninstall. Nothing else is installed except
# git and curl, and those only when missing, where apt-get is available.
#
# Executing this file from a checkout (sudo ./scripts/quickstart.sh) builds
# that checkout exactly as it stands, committed or not, and never pulls.
#
# Settings, all optional, given as environment variables after sudo
# (curl … | sudo HOST=127.0.0.1 bash):
#
#   HOST            address to listen on (default: 0.0.0.0, every interface)
#   PORT            port to listen on    (default: 8127)
#   HHF_REF         branch, tag or commit to build (default: main)
#   HHF_REPO        git URL to build from (default: https://github.com/chinmay28/HHF.git)
#   HHF_USER        system user the service runs as (default: hhf)
#   HHF_PREFIX      where the binary goes (default: /opt/hhf)
#   HHF_DATA_DIR    where the record goes (default: /var/lib/hhf)
#   INSTALL_GO      auto | never: download Go if missing or old (default: auto)
#   BACKUP_KEEP     pre-upgrade copies of the record to keep (default: 10)
#
# HOST, PORT, HHF_USER, HHF_PREFIX and HHF_DATA_DIR are remembered: on an
# upgrade or an uninstall, one left unset keeps what the installed service
# already uses. In particular, an install made for this machine only stays
# that way until HOST says otherwise.
#
# A NOTE ON HOST AND THE PASSWORD. The default listens on every interface, so
# the tracker can be opened from your phone or another computer at
# http://<this machine's address>:8127. It asks for no password: anyone who
# can reach that port can read and change your record, which suits a home
# network you trust and nothing wider. A password is optional and is set in
# the app, under Settings; it is kept in $HHF_DATA_DIR/hhf.auth.json. If you
# forget it, delete that file and restart the service. HOST=127.0.0.1 keeps
# the tracker on this machine only.
#
# Earlier versions of this script made a password up and kept it in
# $HHF_DATA_DIR/password. An upgrade stops using it and removes that file.

set -euo pipefail

if [ -t 1 ]; then
  C_BLUE=$'\033[1;34m'; C_GREEN=$'\033[1;32m'; C_YELLOW=$'\033[1;33m'; C_RED=$'\033[1;31m'; C_OFF=$'\033[0m'
else
  C_BLUE=''; C_GREEN=''; C_YELLOW=''; C_RED=''; C_OFF=''
fi
log()  { printf '%s==>%s %s\n' "$C_BLUE" "$C_OFF" "$*"; }
ok()   { printf '%s ok %s %s\n' "$C_GREEN" "$C_OFF" "$*"; }
warn() { printf '%swarn%s %s\n' "$C_YELLOW" "$C_OFF" "$*" >&2; }
die()  { printf '%serr %s %s\n' "$C_RED" "$C_OFF" "$*" >&2; exit 1; }

SERVICE=hhf
UNIT_PATH=/etc/systemd/system/${SERVICE}.service
MODULE='module github.com/chinmay28/HHF'
GO_MIN_MINOR=25
GO_INSTALL_VERSION=1.25.5

# unit_value NAME prints what the installed unit sets NAME to: a key of the
# [Service] section (User, ExecStart) or one of its Environment= variables.
unit_value() {
  [ -f "$UNIT_PATH" ] || return 0
  case "$1" in
    User | ExecStart) sed -n "s/^$1=//p" "$UNIT_PATH" | head -n 1 ;;
    *) sed -n "s/^Environment=$1=//p" "$UNIT_PATH" | head -n 1 ;;
  esac
}

# settle NAME ENV-VALUE REMEMBERED DEFAULT prints the first that is set.
settle() {
  if [ -n "$2" ]; then printf '%s' "$2"; elif [ -n "$3" ]; then printf '%s' "$3"; else printf '%s' "$4"; fi
}

is_loopback() {
  case "$1" in
    localhost | 127.* | ::1) return 0 ;;
  esac
  return 1
}

# our_source DIR: is DIR a tree of this project?
our_source() { [ -f "$1/go.mod" ] && [ "$(head -n 1 "$1/go.mod")" = "$MODULE" ]; }

# go_minor GO prints the minor version of a go command, or nothing.
go_minor() { "$1" env GOVERSION 2>/dev/null | sed -n 's/^go1\.\([0-9][0-9]*\).*/\1/p'; }

# find_go prints a go command that is new enough, or fails.
find_go() {
  local g
  for g in "$(command -v go 2>/dev/null || true)" /usr/local/go/bin/go "$PREFIX/go/bin/go"; do
    if [ -n "$g" ] && [ -x "$g" ] && [ "$(go_minor "$g")" -ge "$GO_MIN_MINOR" ] 2>/dev/null; then
      printf '%s' "$g"
      return 0
    fi
  done
  return 1
}

# download_go puts Go $GO_INSTALL_VERSION in $PREFIX/go, checked against the
# digest published beside it.
download_go() {
  local arch tmp name want got
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    armv6l | armv7l) arch=armv6l ;;
    i386 | i686) arch=386 ;;
    *) die "No Go download for this machine ($(uname -m)). Install Go 1.$GO_MIN_MINOR or later and run this again." ;;
  esac
  name="go${GO_INSTALL_VERSION}.linux-${arch}.tar.gz"
  tmp="$(mktemp -d)"
  log "Downloading Go $GO_INSTALL_VERSION for the build"
  curl -fsSL "https://dl.google.com/go/$name" -o "$tmp/go.tgz"
  want="$(curl -fsSL "https://dl.google.com/go/$name.sha256")"
  got="$(sha256sum "$tmp/go.tgz" | cut -d ' ' -f 1)"
  if [ "$want" != "$got" ]; then
    rm -rf "$tmp"
    die "The Go download does not match its published digest; nothing was installed."
  fi
  rm -rf "${PREFIX:?}/go"
  tar -C "$PREFIX" -xzf "$tmp/go.tgz"
  rm -rf "$tmp"
}

# need CMD installs a command with apt-get where it can, and otherwise says
# what is missing.
need() {
  command -v "$1" >/dev/null 2>&1 && return 0
  if command -v apt-get >/dev/null 2>&1; then
    log "Installing $1"
    apt-get install -y "$1" >/dev/null
  else
    die "$1 is needed. Install it and run this again."
  fi
}

healthy() {
  local host="$HOST"
  case "$host" in
    0.0.0.0 | ::) host=127.0.0.1 ;;
  esac
  case "$host" in
    *:*) host="[$host]" ;;
  esac
  for _ in $(seq 1 40); do
    if curl -fsS -o /dev/null "http://$host:$PORT/api/health" 2>/dev/null; then
      return 0
    fi
    sleep 0.5
  done
  return 1
}

write_unit() {
  {
    printf '# Written by scripts/quickstart.sh; re-running it rewrites this file.\n'
    printf '[Unit]\nDescription=HHF Portfolio\nAfter=network-online.target\nWants=network-online.target\n\n'
    printf '[Service]\nUser=%s\nGroup=%s\n' "$SVC_USER" "$SVC_USER"
    printf 'Environment=HHF_HOST=%s\nEnvironment=HHF_PORT=%s\n' "$HOST" "$PORT"
    printf 'Environment=HHF_DATA=%s\nEnvironment=HOME=%s\n' "$DATA_DIR/hhf.json" "$DATA_DIR"
    printf 'ExecStart=%s serve\nRestart=on-failure\nRestartSec=2\n' "$BIN"
    printf 'NoNewPrivileges=true\nProtectSystem=strict\nProtectHome=true\nPrivateTmp=true\nReadWritePaths=%s\n\n' "$DATA_DIR"
    printf '[Install]\nWantedBy=multi-user.target\n'
  } > "$UNIT_PATH"
}

uninstall() {
  log "Uninstalling HHF Portfolio"
  local prior_bin
  prior_bin="$(unit_value ExecStart)"
  prior_bin="${prior_bin%% *}"

  # Nothing is removed from a directory that nothing says is ours: either it
  # holds the marker every install writes, or the unit runs a binary from it.
  if [ -d "$PREFIX" ] && [ ! -f "$PREFIX_MARK" ]; then
    case "$prior_bin" in
      "$PREFIX"/*) ;;
      *) die "Nothing says $PREFIX was installed by this script (no $PREFIX_MARK). Nothing was removed." ;;
    esac
  fi

  if command -v systemctl >/dev/null 2>&1; then
    systemctl disable --now "${SERVICE}.service" >/dev/null 2>&1 || true
  fi
  rm -f "$UNIT_PATH"
  if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload >/dev/null 2>&1 || true
    systemctl reset-failed "${SERVICE}.service" >/dev/null 2>&1 || true
  fi
  ok "service stopped and removed"

  # Piece by piece and by name, so that a data directory placed under the
  # prefix, or anything else put there by hand, stays.
  if [ -d "$PREFIX" ]; then
    rm -f "$PREFIX/bin/hhf" "$PREFIX/bin/hhf.prev" "$PREFIX/bin/hhf.new" "$PREFIX/${SERVICE}.service.prev"
    rmdir "$PREFIX/bin" 2>/dev/null || true
    if [ -d "$PREFIX/src/.git" ] && our_source "$PREFIX/src"; then
      rm -rf "${PREFIX:?}/src"
    fi
    if [ -f "$PREFIX/go/VERSION" ]; then
      rm -rf "${PREFIX:?}/go"
    fi
    if [ -d "$PREFIX/build" ]; then
      # Go's module cache is read-only on disk.
      chmod -R u+w "$PREFIX/build" 2>/dev/null || true
      rm -rf "${PREFIX:?}/build"
    fi
    rm -f "$PREFIX_MARK"
    if rmdir "$PREFIX" 2>/dev/null; then
      ok "removed $PREFIX"
    else
      warn "kept $PREFIX: it still holds files this script did not put there."
    fi
  fi

  echo
  if [ -d "$DATA_DIR" ]; then
    log "Removed. Your record is still at $DATA_DIR/hhf.json, with copies in $DATA_DIR/backups."
    log "To delete it and the service user as well:"
    log "  sudo rm -rf $DATA_DIR && sudo userdel $SVC_USER"
  else
    log "Removed. There was no data directory at $DATA_DIR."
  fi
}

install_service() {
  command -v systemctl >/dev/null 2>&1 || die "systemd is required (no systemctl found). Without it: go install github.com/chinmay28/HHF/cmd/hhf@main"
  case "$PORT" in
    '' | *[!0-9]*) die "PORT must be a number, not '$PORT'." ;;
  esac
  [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] || die "PORT must be from 1 to 65535, not '$PORT'."
  case "$HOST" in
    '' | *[!0-9A-Za-z.:-]*) die "HOST must be an address or a host name, not '$HOST'." ;;
  esac

  # Where the source comes from: the checkout this file was run from, or a
  # clone of $REPO at $REF.
  local src="" self="${BASH_SOURCE[0]:-}"
  if [ -n "$self" ] && [ -f "$self" ]; then
    local here
    here="$(cd "$(dirname "$self")/.." && pwd)"
    if our_source "$here"; then
      src="$here"
    fi
  fi

  log "Installing HHF Portfolio"
  need curl
  install -d -m 755 "$PREFIX" "$PREFIX/bin"
  [ -f "$PREFIX_MARK" ] || printf 'Written by scripts/quickstart.sh: %s is an HHF Portfolio install prefix, and --uninstall removes what the script put here.\n' "$PREFIX" > "$PREFIX_MARK"

  if [ -n "$src" ]; then
    log "Building the checkout at $src as it stands"
  else
    need git
    src="$PREFIX/src"
    if [ -e "$src" ] && ! { [ -d "$src/.git" ] && our_source "$src"; }; then
      die "$src exists and is not this script's clone of the project. Move it away and run this again."
    fi
    log "Fetching $REPO at $REF"
    [ -d "$src/.git" ] || git init -q "$src"
    git -C "$src" remote remove origin 2>/dev/null || true
    git -C "$src" remote add origin "$REPO"
    git -C "$src" fetch -q --depth 1 origin "$REF"
    git -C "$src" checkout -q --detach FETCH_HEAD
    our_source "$src" || die "$REPO at $REF is not the HHF project."
  fi

  local go
  if ! go="$(find_go)"; then
    [ "$INSTALL_GO" = auto ] || die "Go 1.$GO_MIN_MINOR or later is needed for the build, and INSTALL_GO=never."
    download_go
    go="$PREFIX/go/bin/go"
  fi
  ok "$("$go" version)"

  # Built beside the running binary, which keeps serving until the swap.
  local version
  version="$(git -c safe.directory='*' -C "$src" describe --tags --always --dirty 2>/dev/null || echo dev)"
  log "Building hhf $version"
  install -d -m 755 "$PREFIX/build"
  (
    cd "$src"
    HOME="$PREFIX/build" GOCACHE="$PREFIX/build/cache" GOPATH="$PREFIX/build/gopath" \
      GOTOOLCHAIN=local GOFLAGS=-buildvcs=false CGO_ENABLED=0 \
      "$go" build -trimpath -ldflags "-s -w -X main.version=$version" -o "$BIN.new" ./cmd/hhf
  )
  "$BIN.new" version >/dev/null || die "The new binary does not run; the installed one is untouched."
  ok "built $("$BIN.new" version)"

  if id -u "$SVC_USER" >/dev/null 2>&1; then
    ok "user '$SVC_USER' exists"
  else
    useradd --system --home-dir "$DATA_DIR" --no-create-home --shell "$(command -v nologin || echo /usr/sbin/nologin)" "$SVC_USER"
    ok "created system user '$SVC_USER'"
  fi
  install -d -o "$SVC_USER" -g "$SVC_USER" -m 700 "$DATA_DIR"

  # A copy of the record before anything that reads it is replaced.
  if [ -f "$DATA_DIR/hhf.json" ]; then
    install -d -o "$SVC_USER" -g "$SVC_USER" -m 700 "$DATA_DIR/backups"
    local copy
    copy="$DATA_DIR/backups/hhf-$(date +%Y%m%d-%H%M%S).json"
    cp -p "$DATA_DIR/hhf.json" "$copy"
    ok "copied the record to $copy"
    # Newest first; everything past BACKUP_KEEP goes.
    find "$DATA_DIR/backups" -maxdepth 1 -name 'hhf-*.json' -printf '%T@ %p\n' | sort -rn \
      | tail -n "+$((BACKUP_KEEP + 1))" | cut -d ' ' -f 2- | while IFS= read -r old; do rm -f "$old"; done
  fi

  local had_prev=0
  if [ -x "$BIN" ]; then
    cp -p "$BIN" "$BIN.prev"
    had_prev=1
  fi
  mv -f "$BIN.new" "$BIN"
  # The previous version runs under the unit it was installed with.
  rm -f "$UNIT_PREV"
  if [ -f "$UNIT_PATH" ]; then
    cp -p "$UNIT_PATH" "$UNIT_PREV"
  fi
  write_unit
  systemctl daemon-reload
  systemctl enable "${SERVICE}.service" >/dev/null 2>&1
  systemctl restart "${SERVICE}.service"

  if ! healthy; then
    if [ "$had_prev" = 1 ]; then
      warn "The new version did not answer; putting the previous one back."
      mv -f "$BIN.prev" "$BIN"
      if [ -f "$UNIT_PREV" ]; then
        mv -f "$UNIT_PREV" "$UNIT_PATH"
        systemctl daemon-reload
      fi
      systemctl restart "${SERVICE}.service"
      if healthy; then
        die "Rolled back to the previous version, which is running. See: journalctl -u $SERVICE -n 50"
      fi
    fi
    die "The service did not answer at port $PORT. See: journalctl -u $SERVICE -n 50"
  fi
  rm -f "$UNIT_PREV"
  ok "the service answers"

  # A password made up by an earlier version of this script is no longer
  # used: a password is now the investor's to set, in Settings.
  if [ -f "$OLD_PASS_FILE" ]; then
    rm -f "$OLD_PASS_FILE"
    ok "removed the generated password ($OLD_PASS_FILE): none is asked for now"
  fi

  echo
  if is_loopback "$HOST"; then
    log "HHF Portfolio is running at http://127.0.0.1:$PORT (this machine only)."
    log "  To open it from your phone or another computer,"
    log "  run this again with HOST=0.0.0.0 after sudo."
  else
    local shown="$HOST"
    case "$HOST" in
      0.0.0.0 | ::)
        # The address other devices would use, if the machine has one.
        shown="$(hostname -I 2>/dev/null | cut -d ' ' -f 1 || true)"
        [ -n "$shown" ] || shown='<this machine>'
        ;;
    esac
    log "HHF Portfolio is running at http://$shown:$PORT"
    if [ -f "$AUTH_FILE" ]; then
      log "  It asks for the password you set in Settings."
      log "  Forgotten it? sudo rm $AUTH_FILE && sudo systemctl restart $SERVICE"
    else
      log "  It asks for no password: anyone on your network can open it."
      log "  To set one, open Settings in the app."
    fi
    log "  For this machine only: run this again with HOST=127.0.0.1 after sudo."
  fi
  log "  Record:    $DATA_DIR/hhf.json"
  log "  Logs:      journalctl -u $SERVICE -f"
  log "  Upgrade:   run this command again"
  log "  Uninstall: the same command, ending in: sudo bash -s -- --uninstall"
}

main() {
  [ "$(id -u)" -eq 0 ] || die "Run as root: curl -fsSL …/quickstart.sh | sudo bash   (or: sudo ./scripts/quickstart.sh)"

  local action
  case "${1:-}" in
    --uninstall) action=uninstall ;;
    '') action=install ;;
    *) die "Unknown option: $1 (only --uninstall is supported)" ;;
  esac

  REPO="${HHF_REPO:-https://github.com/chinmay28/HHF.git}"
  REF="${HHF_REF:-main}"
  INSTALL_GO="${INSTALL_GO:-auto}"
  BACKUP_KEEP="${BACKUP_KEEP:-10}"

  # What the installed service already uses stands unless the environment
  # says otherwise.
  local prior_bin prior_data
  prior_bin="$(unit_value ExecStart)"
  prior_bin="${prior_bin%% *}"
  prior_data="$(unit_value HHF_DATA)"
  HOST="$(settle HOST "${HOST:-}" "$(unit_value HHF_HOST)" 0.0.0.0)"
  PORT="$(settle PORT "${PORT:-}" "$(unit_value HHF_PORT)" 8127)"
  SVC_USER="$(settle HHF_USER "${HHF_USER:-}" "$(unit_value User)" hhf)"
  PREFIX="$(settle HHF_PREFIX "${HHF_PREFIX:-}" "${prior_bin%/bin/hhf}" /opt/hhf)"
  DATA_DIR="$(settle HHF_DATA_DIR "${HHF_DATA_DIR:-}" "${prior_data%/hhf.json}" /var/lib/hhf)"

  local dir
  for dir in "$PREFIX" "$DATA_DIR"; do
    case "$dir" in
      / | /bin | /etc | /home | /root | /usr | /usr/local | /var) die "'$dir' is not a directory to install into." ;;
      /*) ;;
      *) die "'$dir' must be an absolute path." ;;
    esac
  done
  case "$BACKUP_KEEP" in
    '' | *[!0-9]*) die "BACKUP_KEEP must be a number, not '$BACKUP_KEEP'." ;;
  esac

  BIN="$PREFIX/bin/hhf"
  PREFIX_MARK="$PREFIX/.hhf-prefix"
  UNIT_PREV="$PREFIX/${SERVICE}.service.prev"
  OLD_PASS_FILE="$DATA_DIR/password"
  AUTH_FILE="$DATA_DIR/hhf.auth.json"

  if [ "$action" = uninstall ]; then
    uninstall
  else
    install_service
  fi
}

# Everything above is definitions, so a download cut short runs nothing.
main "$@"
