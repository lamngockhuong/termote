// How the website's words are read. Each file beside this one holds a table
// { en: {...}, vi: {...} }, by language tag (src/locales.mjs): strings only,
// with {name} where a value or a link goes, and no HTML.

// The words of a language, English where it has none
export function textsFor(table, lang) {
  return over(table.en, table[lang]);
}

function over(english, words) {
  if (words === undefined) return english;
  if (typeof english === "string") return words;
  return Object.fromEntries(Object.entries(english).map(([key, value]) => [key, over(value, words[key])]));
}

// A text with its {name} values put in, each once: a value is never read for
// placeholders itself
export function fill(text, values) {
  return text.replace(/\{(\w+)\}/g, (_, name) => {
    if (!Object.hasOwn(values, name)) throw new Error(`no value for {${name}} in: ${text}`);
    return values[name];
  });
}

// A text cut at its placeholders, for a component that puts an element in
// each one's place: [{ text }, { slot: name }, { text }...]
export function parts(text) {
  return text.split(/\{(\w+)\}/).map((part, i) => (i % 2 === 1 ? { slot: part } : { text: part }));
}
