// The theme library's data at build time (src/components/ThemeLibrary.astro):
// the list (theme-library.json), the files it names (public/themes/) and the
// colors a preview is drawn in, read and derived by the app's own modules, so
// that a card shows what the app will. A file the app would refuse stops the
// build.
import { type DerivedTheme, deriveTheme, type ThemeMode } from "../../pwa/src/themes/derive-theme";
import { type CustomTheme, parseThemeFile } from "../../pwa/src/themes/parse-theme";
import library from "./theme-library.json";

export interface Credit {
  author: string;
  license: string;
  source: string;
  licenseUrl: string;
}

export interface LibraryTheme extends Credit {
  id: string;
  name: string;
  // Its name in the collection it was taken from; none for Termote's own
  from?: string;
  // Whose palette this one is made from, credited too
  basedOn?: Credit;
  // The file as it is served, to the byte
  text: string;
  sides: { mode: ThemeMode; derived: DerivedTheme }[];
}

const FILES = import.meta.glob<string>("../public/themes/*.json", { query: "?raw", import: "default", eager: true });

export function readTheme(id: string, text: string | undefined): CustomTheme {
  if (text === undefined) throw new Error(`theme library: no file public/themes/${id}.json`);
  const parsed = parseThemeFile(text);
  if ("problem" in parsed)
    throw new Error(`theme library: public/themes/${id}.json is refused: ${JSON.stringify(parsed.problem)}`);
  return parsed.theme;
}

// By name, as a reader looks for one
export function libraryThemes(): LibraryTheme[] {
  return library.themes
    .map((listed): LibraryTheme => {
      const text = FILES[`../public/themes/${listed.id}.json`];
      const theme = readTheme(listed.id, text);
      return {
        ...listed,
        name: theme.name,
        text,
        sides: (["dark", "light"] as const).flatMap((mode) => {
          const side = theme[mode];
          return side ? [{ mode, derived: deriveTheme(side, mode) }] : [];
        }),
      };
    })
    .sort((a, b) => a.name.localeCompare(b.name, "en"));
}

// A value as JSON inside a <script>: no "<" in it, so nothing in a theme can
// end the script or open a comment there. JSON.parse gives the value back.
export function scriptJson(value: unknown): string {
  return JSON.stringify(value).replaceAll("<", "\\u003c");
}
