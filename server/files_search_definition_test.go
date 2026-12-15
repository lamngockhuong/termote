package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The PWA's Go to definition searches with the patterns of
// pwa/src/utils/definition-patterns.json, a name in place of {N}; one that
// does not fit a query is never sent (definition-langs.ts). Every one that
// fits must be taken by files/search: under searchMaxProg, matching no empty
// text, and finding the declarations it is written for.
func TestSearchDefinitionPattern(t *testing.T) {
	raw, err := os.ReadFile("../pwa/src/utils/definition-patterns.json")
	if err != nil {
		t.Skipf("no PWA source here: %v", err)
	}
	var patterns map[string]string
	if err := json.Unmarshal(raw, &patterns); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"go", "js", "python"} {
		tmpl, ok := patterns[lang]
		if !ok || !strings.Contains(tmpl, "{N}") {
			t.Fatalf("%s: no pattern with {N}", lang)
		}
		fits := 0
		for n := 1; n <= 64; n++ {
			pat := strings.ReplaceAll(tmpl, "{N}", strings.Repeat("a", n))
			if len(pat) > findMaxQuery {
				continue
			}
			fits = n
			if _, err := searchRegexp(pat, true, true, false); err != nil {
				t.Fatalf("%s, a name of %d: %v", lang, n, err)
			}
		}
		// Names up to 40 characters are searched with the pattern
		if fits < 40 {
			t.Errorf("%s: only names up to %d fit a query", lang, fits)
		}
	}

	cases := map[string]struct{ yes, no []string }{
		"go": {
			yes: []string{
				"func Foo() {",
				"func Foo[T any](t T) {",
				"func (s *Server) Foo(a int) error {",
				"type Foo struct {",
				"type Foo[T any] struct {",
				"type Foo = Bar",
				"var Foo = 1",
				"var a, Foo int",
				"const Foo = 3",
				"\tFoo = iota",
				"\tFoo",
				"\tFoo string `json:\"foo\"`",
				"\tFoo, Bar int",
			},
			no: []string{
				"\tx := Foo()",
				"\treturn Foo",
				"\tFoo(x)",
				"\tif Foo == 1 {",
				"func FooBar() {",
				"\ta.Foo = 1",
			},
		},
		"js": {
			yes: []string{
				"function Foo() {",
				"export function Foo(a: number): void {",
				"export default class Foo extends Bar {",
				"export const Foo = 1",
				"const Foo: Type = x",
				"interface Foo {",
				"export type Foo<T> = T[]",
				"enum Foo {",
				"async function* Foo() {",
				"  Foo(a, b) {",
				"  async Foo(): Promise<void> {",
				"  private Foo: string",
				"  Foo?: number",
				"  Foo = 1",
				"  Foo(",
				"  static Foo = 2",
			},
			no: []string{
				"  Foo(a, b)",
				"  x = Foo()",
				"  if (Foo === 1) {",
				"  Foo === 1",
				"  Foo => 1",
				"const FooBar = 1",
				"  a.Foo = 1",
			},
		},
		"python": {
			yes: []string{
				"def Foo(a, b):",
				"async def Foo():",
				"class Foo(Base):",
				"class Foo:",
				"Foo = 1",
				"Foo: int = 1",
				"a, Foo = 1, 2",
				"        self.Foo = x",
				"    Foo: str",
			},
			no: []string{
				"    return Foo",
				"    Foo(x)",
				"    if Foo == 1:",
				"def FooBar():",
				"    x = Foo",
				"    d = {Foo: 1}",
				"    Foo[1:2]",
			},
		},
	}
	for lang, c := range cases {
		re, err := searchRegexp(strings.ReplaceAll(patterns[lang], "{N}", "Foo"), true, true, false)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		for _, line := range c.yes {
			if !re.MatchString(line) {
				t.Errorf("%s: %q not matched", lang, line)
			}
		}
		for _, line := range c.no {
			if re.MatchString(line) {
				t.Errorf("%s: %q matched", lang, line)
			}
		}
	}
}
