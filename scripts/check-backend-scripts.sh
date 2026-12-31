#!/bin/sh
# Compares the backend installers Termote carries (server/backend_scripts) with
# what upstream publishes now. It only reports: nothing is changed or run.
# Exits 1 when one differs, 2 when one could not be read.
# Usage: scripts/check-backend-scripts.sh
set -eu

dir=$(cd "$(dirname "$0")/../server/backend_scripts" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
status=0
found=0

# The table of README.md: | `file` | source | date | `sha256` |
awk -F'|' '$2 ~ /install[.]/ && $3 ~ /https:/ { gsub(/[ `]/, ""); print $2, $3, $5 }' "$dir/README.md" >"$tmp/list"
while read -r file url want; do
    found=$((found + 1))
    if ! curl -fsSL --proto '=https' --retry 3 --max-time 60 "$url" -o "$tmp/$file"; then
        echo "$file: could not read $url"
        status=2
        continue
    fi
    if command -v sha256sum >/dev/null 2>&1; then
        got=$(sha256sum <"$tmp/$file" | cut -d' ' -f1)
    else
        got=$(shasum -a 256 <"$tmp/$file" | cut -d' ' -f1)
    fi
    if [ "$got" = "$want" ]; then
        echo "$file: the same as upstream's"
    else
        echo "$file: upstream's differs ($url, now $got)"
        diff -u "$dir/$file" "$tmp/$file" || true
        [ "$status" -ne 0 ] || status=1
    fi
done <"$tmp/list"
if [ "$found" -ne 4 ]; then
    echo "expected 4 installers in README.md, found $found"
    exit 2
fi
exit "$status"
