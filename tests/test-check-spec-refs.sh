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
cat > "$WORK/server/ci.yml" <<'YAML'
# commented: out
name: CI
"on":
  push: { branches: [main] }
jobs:
  build-it: &base   # an anchor is no value
    runs-on: linux
    steps:
    - name: One
      run: |
        script: text
    - uses: two
    env:
      GO: "1"
    note: a text
      over lines
  last:
    if: x
YAML
cat > "$WORK/server/x.json" <<'JSON'
{
  // a comment
  "$schema": "https://x.test/a",
  "scripts": { "dev": "vite", },
  "items": [{ "id": 1 }]
}
JSON
cat > "$WORK/server/p.toml" <<'TOML'
id = "a" # hidden = 1
list = [
  "x = [",
  ["y"]
]
text = """
[ghost]
fake = 1
"""
a."b c".d = 1

[tool.lint]
max = 3

[[panes]]
title = "one"
[panes.size]
w = 1

[after]
z = 1
TOML
cat > "$WORK/server/odd.yml" <<'YAML'
text: "hello
ghost: value
# not a comment \"
world"
map: {
ghost: [it's, 'a''
b'], # }
}
"\u0066oo": 1
"\U00000062ar\x31": 1
'it''s':
  under: 1
a.b: 1
c.d:
  e: 1
old:
---
  new:
    in: 1
--- |
  ghost: 1
--- !tag
last: 1
list:
- "one
ghost: 1"
end: 1
YAML
cat > "$WORK/server/odd.toml" <<'TOML'
text = """
hello \"""
ghost = 1
""""
"\u0066oo" = 1
"a.b" = 1
"c.d".e = 1
after = 2
"\U00000062ar" = 1
[["x.y"]]
z = 1
[x.y]
in = 1
TOML
echo '{ "a.b": 1, "c.d": { "e": 1 }, "f": { "g": 1 } }' > "$WORK/server/odd.json"
echo 'a { color: red }' > "$WORK/server/x.css"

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
    '`server/x.css#x`'

check "YAML keys" pass "11 references" \
    '(`server/ci.yml#name`, `#on.push`, `#jobs`, `#jobs.build-it`, `#jobs.build-it.runs-on`, `#jobs.build-it.steps`,
`#jobs.build-it.env.GO`, `#jobs.build-it.note`, `#jobs.last`, `#jobs.last.if`, `#on`)'
check "JSON keys" pass "4 references" '(`server/x.json#$schema`, `#scripts`, `#scripts.dev`, `#items`)'
check "TOML keys" pass "9 references" \
    '(`server/p.toml#id`, `#list`, `#text`, `#a`, `#tool`, `#tool.lint.max`, `#panes`, `#after`, `#after.z`)'
check "YAML values over lines, escaped keys and several documents" pass "11 references" \
    '(`server/odd.yml#text`, `#map`, `#foo`, `#bar1`, `#old`, `#new`, `#new.in`, `#last`, `#list`, `#end`, `#new`)'
check "TOML long strings and escaped keys" pass "5 references" '(`server/odd.toml#text`, `#foo`, `#after`, `#bar`, `#x.y.in`)'
check "a key beside dotted ones" pass "1 references" '`server/odd.json#f.g`'
for ref in ci.yml#build-it ci.yml#jobs.gone ci.yml#commented ci.yml#jobs.build-it.steps.name \
    ci.yml#jobs.build-it.steps.run.script ci.yml#jobs.build-it.last \
    x.json#dev x.json#items.id x.json#scripts.gone \
    p.toml#hidden p.toml#x p.toml#y p.toml#ghost p.toml#fake p.toml#max p.toml#panes.title p.toml#panes.size \
    odd.yml#ghost odd.yml#old.new odd.yml#under odd.yml#a.b odd.yml#c.d odd.yml#c.d.e \
    odd.toml#ghost odd.toml#x.y.z odd.toml#a.b odd.toml#c.d.e odd.json#a.b odd.json#c.d.e; do
    check "no key: $ref" fail "declares no ${ref#*#}:" "\`server/$ref\`"
done

check "other code is no reference" pass "0 references" \
    '`127.0.0.1:7680`, `::1`, `host:8443`, `#/s/main`, `120:5`, `~/notes/a.md`, `notes/a.md`, `a.go`'
check "a hash after prose is no reference" pass "1 references" '`server/a.go#plain` opens `#gone`'
check "a fenced block is left out" pass "0 references" $'```\n`server/a.go:12`\n```'
check "a code span over two lines keeps the pairs" fail "server/a.go:12" $'`a\nb` and `server/a.go:12`'
check "backticks in a double span keep the pairs" fail "server/a.go:12" '`` ```mermaid `` and `server/a.go:12`'

echo ""
echo "Passed: $PASSED, Failed: $FAILED"
[ "$FAILED" -eq 0 ]
