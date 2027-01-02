// What a translated text must keep of its English, for scripts/i18n-status.mjs:
// the app's messages, the website's words and the desktop app's texts each
// have rules of their own. Node alone, no package. Each function returns what
// is wrong, an empty list when nothing is.

// Unicode's White_Space, as Go's strings.TrimSpace reads it, and the BOM
const BLANK = /^[\s\u0085]*$/;

const sorted = (list) => [...list].sort();
const same = (a, b) => a.length === b.length && a.every((value, i) => value === b[i]);
const show = (list) => (list.length === 0 ? "none" : list.join(" "));

// What is wrong with a text whatever its English is
function notAText(text) {
  if (typeof text !== "string") return "not a string";
  return BLANK.test(text) ? "empty" : undefined;
}

// Each of parts that the two texts do not hold the same
function differences(english, text, parts) {
  return parts.flatMap(([name, read]) => {
    const [want, got] = [sorted(read(english)), sorted(read(text))];
    return same(want, got) ? [] : [`${name}: ${show(got)}, English: ${show(want)}`];
  });
}

const placeholders = (text) => text.match(/\{\w+\}/g) ?? [];
const messageTags = (text) => text.match(/<\/?\w+>/g) ?? [];

// The first closing tag that does not close the last one open, or the tags
// left open; name reads a tag's name
function unpaired(tags, name) {
  const open = [];
  for (const tag of tags) {
    if (!tag.startsWith("</")) open.push(tag);
    else if (open.length === 0 || name(open.pop()) !== name(tag)) return `${tag} closes no open tag`;
  }
  return open.length > 0 ? `${open.join(" ")} left open` : undefined;
}

// The app's messages: {name} placeholders, and <name>…</name> drawn by <Trans>
// (pwa/src/i18n/trans.tsx), which finds a tag only with its closing one after it
export function messageProblems(english, text) {
  const bad = notAText(text) ?? unpaired(messageTags(text), (tag) => tag.replace(/[</>]/g, ""));
  if (bad) return [bad];
  return differences(english, text, [
    ["placeholders", placeholders],
    ["tags", messageTags],
  ]);
}

// The website's words: {name} placeholders and no HTML
export function siteTextProblems(english, text) {
  const bad = notAText(text) ?? (/<\/?[a-z]|&[a-z#]\w*;/i.test(text) ? "holds HTML" : undefined);
  return bad ? [bad] : differences(english, text, [["placeholders", placeholders]]);
}

// The desktop app's texts, which it writes into the HTML of its own pages as
// they are. The rules of desktop/internal/core/texts_test.go, line for line:
// both are held to desktop/internal/core/testdata/text-cases.json.

// Equal to plainTexts there
const PLAIN_TEXTS = new Set(["shortcut.failedBody", "update.msg.noBrew"]);

const CODE = /<code>([^<>]*)<\/code>/gu;
const TAG = /<\/?[a-zA-Z](?:[^<>"']|"[^"]*"|'[^']*')*>/gu;

// Go's (?i) reads U+017F as an s and U+212A as a k, and its \b knows ASCII
// alone; /i does neither here, so the cases are written out.
const S = "[sS\\u017f]";
const LETTERS = "a-zA-Z\\u017f\\u212a";
const anyCase = (word) => [...word].map((c) => (c === "s" ? S : `[${c}${c.toUpperCase()}]`)).join("");
const DOMAINS = ["app", "com", "dev", "io", "net", "org", "sh"].map(anyCase).join("|");
const HOST = `[${LETTERS}0-9-]+`;
const ADDRESS = new RegExp(
  `(?:[${LETTERS}][${LETTERS}0-9+.\\-]*://|${HOST}(?:\\.${HOST})*\\.(?:${DOMAINS})\\b)` +
    `[${LETTERS}0-9._~\\/?#@!$&*+,;=%\\[\\]:\\-]*`,
  "gu",
);

const VERB = /^%([-+# 0-9.]*)(?:\[([^\]]*)\])?(.)?/su;

// text with each verb written by the argument it takes (%[2]s), as Go's fmt
// counts them, and those verbs; bad names a % that is none
function explicitVerbs(text) {
  const verbs = [];
  let out = "";
  let arg = 1;
  for (let i = 0; i < text.length; ) {
    if (text[i] !== "%") {
      out += text[i++];
      continue;
    }
    const [whole, flags, index, letter] = VERB.exec(text.slice(i));
    if (index !== undefined) {
      arg = /^[-+]?\d+$/.test(index) ? Number(index) : 0;
      if (!Number.isSafeInteger(arg) || arg < 1) return { bad: whole };
    }
    let verb = "%%";
    if (letter !== undefined && "vTtbcdoOqxXUeEfFgGsp".includes(letter)) verb = `%${flags}[${arg++}]${letter}`;
    else if (whole !== "%%") return { bad: whole };
    verbs.push(verb);
    out += verb;
    i += whole.length;
  }
  return { out, verbs };
}

// The parts of a text that are the same in every language, or its problem
function partsOf(raw) {
  const { out: text, verbs, bad } = explicitVerbs(raw);
  if (bad !== undefined) return { problem: `a % that is no verb: ${bad}` };
  const tags = text.match(TAG) ?? [];
  const problem = unpaired(tags, (tag) =>
    tag
      .split(/[</> \t\n]/)
      .find((part) => part !== "")
      .toLowerCase(),
  );
  if (problem) return { problem };
  return {
    verbs,
    tags,
    code: [...text.matchAll(CODE)].map((m) => m[1]),
    urls: (text.match(ADDRESS) ?? []).map((url) => url.replace(/[.,:;!?]+$/, "")),
    stray: text.replace(CODE, "").replace(TAG, "").match(/[<>&]/g) ?? [],
  };
}

export function desktopTextProblems(key, english, text) {
  const bad = notAText(text);
  if (bad) return [bad];
  const want = partsOf(english);
  if (want.problem) return [`English: ${want.problem}`];
  const got = partsOf(text);
  if (got.problem) return [got.problem];
  const problems =
    !PLAIN_TEXTS.has(key) && got.stray.length > 0 ? [`holds ${show(got.stray)} outside a tag`] : [];
  for (const [name, part] of [
    ["verbs", "verbs"],
    ["tags", "tags"],
    ["<code>", "code"],
    ["addresses", "urls"],
    ["< > &", "stray"],
  ]) {
    if (!same(sorted(want[part]), sorted(got[part])))
      problems.push(`${name}: ${show(got[part])}, English: ${show(want[part])}`);
  }
  return problems;
}

// What is wrong with a file of the desktop app's texts as a whole: a section
// too many or missing, a value that is no string, a key twice (the later one
// would win in silence)
export function desktopFileProblem(source) {
  let file;
  try {
    file = JSON.parse(source);
  } catch (err) {
    return err.message;
  }
  const tokens = source.match(/"(?:[^"\\]|\\.)*"|[{}[\]:,]/g) ?? [];
  const open = [];
  for (const [i, token] of tokens.entries()) {
    if (token === "{" || token === "[") open.push(new Set());
    else if (token === "}" || token === "]") open.pop();
    else if (token.startsWith('"') && tokens[i + 1] === ":") {
      const key = JSON.parse(token);
      if (open.at(-1).has(key)) return `${token} twice`;
      open.at(-1).add(key);
    }
  }
  const isObject = (value) => value !== null && typeof value === "object" && !Array.isArray(value);
  if (!isObject(file) || !same(sorted(Object.keys(file)), ["native", "notify"]))
    return "its sections are not native and notify";
  for (const [name, section] of Object.entries(file)) {
    if (!isObject(section)) return `${name} is not an object`;
    const key = Object.keys(section).find((k) => typeof section[k] !== "string");
    if (key !== undefined) return `${name} ${key} is not a string`;
  }
  return undefined;
}
