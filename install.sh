#!/usr/bin/env bash
# cp-tunnel-manager — نصب تک‌خطی
#
# عمومی:
#   bash <(curl -fsSL https://raw.githubusercontent.com/mcseali3438-cpu/cp-tunnel-manager/main/install.sh)
#
# مخزن خصوصی (با توکن):
#   GITHUB_TOKEN=ghp_xxx bash <(curl -fsSL -H "Authorization: Bearer ghp_xxx" \
#     https://raw.githubusercontent.com/mcseali3438-cpu/cp-tunnel-manager/main/install.sh)
#
# گزینه‌ها (متغیر محیطی):
#   DEST=/usr/local/bin/cpm     مسیر نصب باینری
#   SRC_DIR=/root/cpm           محل کد
#   REPO=owner/name             مخزن دیگر
#   BRANCH=main                 شاخه دیگر
set -euo pipefail

REPO="${REPO:-mcseali3438-cpu/cp-tunnel-manager}"
BRANCH="${BRANCH:-main}"
DEST="${DEST:-/usr/local/bin/cpm}"
SRC_DIR="${SRC_DIR:-/root/cpm}"
TOKEN="${GITHUB_TOKEN:-${GH_TOKEN:-}}"

say() { printf '%s\n' "$*"; }

# ---------- ۱) پیدا کردن کد ----------
LOCAL=""
if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "$(dirname "${BASH_SOURCE[0]}")/go.mod" ]; then
  LOCAL="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

if [ -n "$LOCAL" ]; then
  DIR="$LOCAL"
  say "==> کد محلی پیدا شد: $DIR"
else
  DIR="$SRC_DIR"
  say "==> دانلود کد از GitHub ($REPO@$BRANCH)"
  mkdir -p "$DIR"
  AUTH=()
  [ -n "$TOKEN" ] && AUTH=(-H "Authorization: Bearer $TOKEN")
  curl -fsSL "${AUTH[@]}" "https://api.github.com/repos/$REPO/tarball/$BRANCH" \
    | tar xz --strip-components=1 -C "$DIR"
  say "==> کد در $DIR استخراج شد"
fi

# ---------- ۲) Go ----------
find_go() {
  for c in go /usr/lib/go-1.18/bin/go /usr/lib/go/bin/go /usr/local/go/bin/go; do
    if command -v "$c" >/dev/null 2>&1; then echo "$c"; return 0; fi
  done
  return 1
}
say "==> بررسی Go"
if ! GO="$(find_go)"; then
  say "    نصب golang…"
  (apt-get update -qq && apt-get install -y golang-go) >/dev/null 2>&1 \
    || (yum install -y golang) >/dev/null 2>&1 \
    || (apk add go) >/dev/null 2>&1 || true
  GO="$(find_go)" || { say "✗ Go نصب نشد. دستی نصب کن: apt-get install -y golang-go"; exit 1; }
fi
say "    $("$GO" version)"

# ---------- ۳) بیلد ----------
say "==> بیلد"
cd "$DIR"
"$GO" build -trimpath -ldflags="-s -w" -o "$DIR/cpm" ./cmd/cpm 2>&1 | sed 's/^/    /'

# ---------- ۴) نصب ----------
say "==> نصب در $DEST"
install -d "$(dirname "$DEST")"
install -m 0755 "$DIR/cpm" "$DEST"
say "✓ نصب شد: $DEST  ($(du -h "$DEST" | cut -f1))"

# ---------- ۵) راهنما ----------
say ""
say "قدم بعدی:"
say "  cd $DIR"
say "  cpm init && cp inventory.example.json inventory.json && chmod 600 inventory.json"
say "  nano inventory.json     # سرورها و پنل‌ها را پر کن"
say "  cpm doctor              # بررسی فقط‌خواندنی"
say "  cpm add de1             # پیاده‌سازی کامل یک خروجی"
