#!/bin/bash
# Tests for scripts/check-spec-refs.mjs, the check of the code references in
# docs/features, against a small repository made here.
# Usage: make test-spec-refs

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$(dirname "$TEST_DIR")/scripts/check-spec-refs.mjs"
PASSED=0
FAILED=0

RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/docs/features" "$WORK/server" "$WORK/pwa/src" "$WORK/scripts"

cat > "$WORK/server/a.go" <<'GO'
package main

const (
	first = 1
	second, third = 2, 3
)

var alone = "x"

// store keeps gone things.
type store struct {
	path string
}

type reader interface {
	Read() error
}

func (s *store) remove(id string) error { return nil }

func (b *box[T]) open() {}

func plain() {
	inner := 1
	_ = inner
}
GO
cat > "$WORK/pwa/src/app.tsx" <<'TSX'
// removedName is only in a comment
export const KINDS = ['a'] as const
const LIMIT = 3
interface Props {
  open?: boolean
}
export function App({ open }: Props) {
  const [size, setSize] = useState(LIMIT)
  const onSwipe = () => setSize(1)
  return <GestureOverlay onSwipe={onSwipe} />
}
export const messages = {
  'shell.paste': 'Paste',
}
TSX
printf 'NAME=x\nfetch_it() {\n  :\n}\n' > "$WORK/scripts/get.sh"
printf '# Top\n\n## Known limits (`x`)\n' > "$WORK/docs/guide.md"

# check <name> <pass|fail> <text expected in the output> <spec>
check() {
    printf '%s\n' "$4" > "$WORK/docs/features/spec.md"
    local out got=pass
    out=$(node "$SCRIPT" "$WORK" 2>&1) || got=fail
    if [ "$got" = "$2" ] && [[ "$out" == *"$3"* ]]; then
        echo -e "${GREEN}PASS${NC}: $1"
        PASSED=$((PASSED + 1))
    else
        echo -e "${RED}FAIL${NC}: $1 (expected: $2 with '$3', got: $got: $out)"
        FAILED=$((FAILED + 1))
    fi
}

check "Go declarations" pass "9 references" \
    '(`server/a.go#first`, `#third`, `#alone`, `#store`, `#store.path`, `#reader.Read`, `#store.remove`, `#box.open`, `#plain`)'
check "TypeScript declarations" pass "8 references" \
    '(`pwa/src/app.tsx#LIMIT`, `#Props.open`, `#App`, `#setSize`, `#onSwipe`,
`#GestureOverlay`, `#shell.paste`, `#KINDS`)'
check "shell names and headings" pass "4 references" \
    '`scripts/get.sh#NAME`, `#fetch_it`; `docs/guide.md#known-limits-x`, `docs/guide.md`'
check "a file alone" pass "1 references" 'See `server/a.go`.'

check "a line number" fail 'spec.md:2: `server/a.go:12`: a line number' $'x\n`server/a.go:12`'
check "a line range" fail "a line number" '`server/a.go:12-14`'
check "a line number of the same file" fail '`:20`' '`server/a.go#plain`, `:20`'
check "a line anchor" fail "a line number" '`server/a.go#L12`'
check "a missing file" fail "no file server/b.go" '`server/b.go#plain`'
check "a missing file alone" fail "no file server/b.go" '`server/b.go`'
check "a path not from the root" fail "no file a.go" '`a.go#plain`'
check "a renamed Go function" fail "declares no gone" '`server/a.go#gone`'
check "a Go local is no declaration" fail "declares no inner" '`server/a.go#inner`'
check "a Go method without its type" fail "declares no remove" '`server/a.go#remove`'
check "a name only in a comment" fail "declares no removedName" '`pwa/src/app.tsx#removedName`'
check "the same file, renamed" fail "declares no gone" '`server/a.go#plain`, `#gone`'
check "a name of a kind it cannot read" fail "declares no x" \
    "$(printf '{}' > "$WORK/server/x.json"; echo '`server/x.json#x`')"

check "other code is no reference" pass "0 references" \
    '`127.0.0.1:7680`, `::1`, `host:8443`, `#/s/main`, `120:5`, `~/notes/a.md`, `notes/a.md`, `a.go`'
check "a hash after prose is no reference" pass "1 references" '`server/a.go#plain` opens `#gone`'
check "a fenced block is left out" pass "0 references" $'```\n`server/a.go:12`\n```'
check "a code span over two lines keeps the pairs" fail "server/a.go:12" $'`a\nb` and `server/a.go:12`'
check "backticks in a double span keep the pairs" fail "server/a.go:12" '`` ```mermaid `` and `server/a.go:12`'

echo ""
echo "Passed: $PASSED, Failed: $FAILED"
[ "$FAILED" -eq 0 ]
