// Lower case without diacritics: "Tiếng Đức" and "tieng duc" compare equal.
// Not the device's locale: a Turkish one would keep "I" from matching "i".
export function fold(text: string): string {
  return text
    .toLowerCase()
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/đ/g, 'd')
}

// The words of a search box, folded; none for an empty or blank one.
export function searchTerms(query: string): string[] {
  return fold(query).split(/\s+/).filter(Boolean)
}
