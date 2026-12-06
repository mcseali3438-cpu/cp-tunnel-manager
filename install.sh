#!/usr/bin/env bash
# نصب cp-tunnel-manager روی همین ماشین (سرور ریله یا هر لینوکس)
# استفاده: bash install.sh
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEST="${DEST:-/usr/local/bin/cpm}"

echo "==> بررسی/نصب Go"
GO=""
for cand in go /usr/lib/go-1.18/bin/go /usr/lib/go/bin/go /usr/local/go/bin/go; do
  if command -v "$cand" >/dev/null 2>&1; then GO="$cand"; break; fi
done
if [ -z "$GO" ]; then
  echo "    نصب golang از مخزن…"
  (apt-get install -y golang-go || yum install -y golang || apk add go) >/dev/null 2>&1
  for cand in go /usr/lib/go-1.18/bin/go /usr/lib/go/bin/go; do
    if command -v "$cand" >/dev/null 2>&1; then GO="$cand"; break; fi
  done
fi
[ -z "$GO" ] && { echo "Go پیدا/نصب نشد — دستی نصب کن: apt-get install -y golang-go"; exit 1; }
echo "    $($GO version)"

echo "==> بیلد"
cd "$DIR"
"$GO" build -trimpath -ldflags="-s -w" -o "$DIR/cpm" ./cmd/cpm

echo "==> نصب در $DEST"
install -m 0755 "$DIR/cpm" "$DEST"
echo "    نصب شد: $DEST"

echo
echo "==> قدم بعدی"
echo "    cd $DIR && cpm init          # ساخت inventory.example.json"
echo "    cp inventory.example.json inventory.json && nano inventory.json"
echo "    cpm doctor                   # بررسی فقط‌خواندنی"
echo "    cpm add de1                  # پیاده‌سازی کامل خروجی de1"
