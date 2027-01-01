package main

import (
	"encoding/base64"
	"strings"
)

// brandOwlPath is the Prompt Owl symbol as one path whose eyes and beak are
// holes (assets/branding/termote/logo/symbol-knockout.svg; a test keeps the
// two equal). The sign-in and pairing pages carry the mark and their favicon
// inline, so they need no other file.
const brandOwlPath = "M28 20 L166 62 L304 20 L282 68 L297 91 L286 203 Q283 226 261 237 L166 280 L71 237 Q49 226 46 203 L35 91 L50 68 ZM68 103 L112 135 L68 167 L68 146 L88 135 L68 124 ZM264 103 L220 135 L264 167 L264 146 L244 135 L264 124 ZM145 175 L187 175 L166 211 Z"

// brandHead is the favicon link of the server's own pages, drawn as
// icons/favicon.svg is (the owl in white on an ink tile, here one path with
// the eyes cut out), as a data: URL (img-src allows data:). Literal template text, so
// html/template copies it as is.
var brandHead = `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml;base64,` +
	base64.StdEncoding.EncodeToString([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">`+
			`<rect width="64" height="64" rx="14" fill="#101316"/>`+
			`<path transform="translate(.4 3) scale(.19)" fill="#fff" fill-rule="evenodd" d="`+brandOwlPath+`"/></svg>`)) +
	`">`

// brandOwlFace and brandOwlEyes are brandOwlPath cut at each Z: the face
// with the beak, and the two eyes, so the mark can blink as the PWA's does.
var brandOwlFace, brandOwlEyes = splitOwl(brandOwlPath)

// splitOwl splits the owl's path into its face and beak, and its two eyes
// (the path's four subpaths, in that order: face, left eye, right eye, beak).
func splitOwl(d string) (face, eyes string) {
	parts := strings.SplitAfter(d, "Z")
	return parts[0] + parts[3], parts[1] + parts[2]
}

// brandMark is the decorative symbol, in the text colour. It sits beside
// the name, as the horizontal lockup and the app's sidebar have it. The eyes
// are cut out through a mask, which brandMarkCSS squashes now and then (a
// blink). Each page draws one mark, so the mask's id is fixed.
var brandMark = `<svg class="mark" viewBox="28 20 276 260" width="30" height="28" aria-hidden="true" focusable="false">` +
	`<defs><mask id="owl-eyes-mask"><rect x="28" y="20" width="276" height="260" fill="#fff"/>` +
	`<path class="owl-eyes" fill="#000" d="` + brandOwlEyes + `"/></mask></defs>` +
	`<path fill="currentColor" fill-rule="evenodd" d="` + brandOwlFace + `" mask="url(#owl-eyes-mask)"/></svg>`

// brandMarkCSS lays out the mark and the name in one row; shared by the
// style blocks of the sign-in, pairing and sign-in link pages. The row's h1
// or name keeps the page's heading size. The blink matches the PWA's idle one
// (pwa/src/index.css), and stops for reduced motion.
const brandMarkCSS = `  .brand { display: flex; align-items: center; gap: 10px; margin: 0 0 8px; }
  .brand .mark { flex: none; }
  .brand h1 { margin: 0; }
  .brand .name { font-size: 22px; font-weight: 600; }
  .owl-eyes { transform-box: view-box; transform-origin: 0 0; animation: owl-blink 7s ease-in-out infinite; }
  @keyframes owl-blink { 0%, 4%, 8%, 100% { transform: translateY(135px) scaleY(1) translateY(-135px); } 6% { transform: translateY(135px) scaleY(0.12) translateY(-135px); } }
  @media (prefers-reduced-motion: reduce) { .owl-eyes { animation: none; } }
`

// goingOnStyle is the CSS of the two pages a sign-in link goes through
// (loginFilePage, then linkDonePage), in the look of the sign-in page. Both
// go on by themselves; .late, the way out when that does not work, is hidden
// (from the keyboard and screen readers too) with its space kept, then shown
// after 5 seconds, under reduced motion too, as nothing moves.
const goingOnStyle = `<style>
  :root { color-scheme: dark; -webkit-text-size-adjust: 100%; text-size-adjust: 100%; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
    padding: max(16px, env(safe-area-inset-top)) 16px max(16px, env(safe-area-inset-bottom));
    background: #09090b; color: #fafafa;
    font: 16px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  }
  form, main { width: 100%; max-width: 360px; display: flex; flex-direction: column; gap: 12px; }
  h1 { margin: 0 0 8px; font-size: 22px; font-weight: 600; }
  p { margin: 0; color: #a1a1aa; }
  .late {
    font: inherit; font-weight: 600; margin-top: 4px; padding: 10px 12px; border: 0;
    border-radius: 8px; background: #fafafa; color: #09090b; text-align: center; text-decoration: none;
    visibility: hidden; animation: late 0s 5s forwards;
  }
  @keyframes late { to { visibility: visible; } }
` + brandMarkCSS + `</style>`
