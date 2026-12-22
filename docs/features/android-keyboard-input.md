---
title: "Android keyboard input in the terminal"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-15
updated: 2026-12-16
---

# Android keyboard input in the terminal

On an Android phone, typing and deleting in the terminal with the phone's own keyboard (Gboard,
Samsung Keyboard, SwiftKey) reaches the pane character for character: each letter as typed, each
Backspace as one deletion, a suggestion or autocorrect as the deletions and letters it really
changed, and a Vietnamese tone mark as a change to the word being typed. Without it, the terminal
library guesses keys from the keyboard's text edits and gets them wrong.

Related: [virtual-keyboard.md](virtual-keyboard.md) (the IME text input, another way to type
composed text), [terminal-stream.md](terminal-stream.md), [mux-backends.md](mux-backends.md).

## Where it is reached

| Entry point                                    | Who                                   | Note                                                                                                                                                                            |
| ---------------------------------------------- | ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Typing in the terminal with the phone keyboard | Any device whose browser says Android | Turned on when the terminal opens, if the user agent or its platform names Android (`pwa/src/components/terminal-view.tsx#TerminalView`, `pwa/src/utils/platform.ts#isAndroid`) |

No setting turns it on or off. Other platforms keep the terminal library's own input handling, plus
a separate fix for desktop input methods that replace text, which is off on Android
(`pwa/src/components/terminal-view.tsx#TerminalView`).

## Behaviour

### Why it exists

Android keyboards send almost every key as a text edit of the terminal's hidden text field (a
`keydown` with key code 229), not as a key. The terminal library then sends one delete however many
characters went, the whole field again after an autocorrect, nothing while a word is composed, and
nothing for a Backspace once the field is empty (`pwa/src/utils/android-input.ts`). What each
keyboard sends was measured on a phone (`docs/android-device-testing.md`, Keyboards).

### What is sent

- Every edit of the field is sent as the difference between the text before it and after it: one
  delete (DEL, `\x7f`) for each character after their common start, then the rest of the new text
  (`pwa/src/utils/android-input.ts#textareaEdit`, `#flush`). Example: the field holds `teh`,
  autocorrect makes it `the`: two deletes then `he`.
- Characters are counted as code points, so an emoji is one delete
  (`pwa/src/utils/android-input.ts#textareaEdit`).
- The edit is sent at once, also while a word is still being composed, so each letter shows in the
  pane as it is typed (`pwa/src/utils/android-input.ts#listeners`).
- It is sent as typed input, so it takes the terminal's ordinary input path: a view-only device
  sends nothing (`pwa/src/utils/android-input.ts#flush`,
  `pwa/src/components/terminal-view.tsx#TerminalView`).
- An edit in the middle of the word is retyped from the end, where the terminal's cursor is
  (`pwa/src/utils/android-input.ts#textareaEdit`).

### Backspace always has something to delete

The field always starts with one space, so a Backspace on an empty line still produces an edit, and
the space reads to the keyboard as the start of a word (`pwa/src/utils/android-input.ts#SENTINEL`).
The field is reset to that space:

- when it gains focus, since the library empties it on blur
  (`pwa/src/utils/android-input.ts#listeners`);
- when a key-up finds it empty, as after Enter or Ctrl+C
  (`pwa/src/utils/android-input.ts#listeners`);
- when a deletion empties it, which also ends a composition the keyboard may never end
  (`pwa/src/utils/android-input.ts#listeners`).

### The word being typed stays in the field

A keyboard that replaces a word with a suggestion, or adds a tone mark, deletes as many characters
as it changes, so the field keeps the current word (`pwa/src/utils/android-input.ts`). After a word
ends with a space, the field keeps that word and the space, but not the words before it, so the
keyboard does not read an empty field as the start of a sentence and capitalise the next word
(`pwa/src/utils/android-input.ts#settle`). A SwiftKey tone mark arrives as a short composition ended
at once; the word goes on after it (`pwa/src/utils/android-input.ts#listeners`).

### Real keys

Keys that come as real keys from the phone's keyboard or a hardware keyboard (Enter, and Gboard's
Backspace) are still sent by the terminal library (`pwa/src/utils/android-input.ts#listeners`).
After such a key, a Backspace removes the last character of the kept word and any other key (not
Shift, Ctrl, Alt, Meta or Caps Lock) starts a new word (`pwa/src/utils/android-input.ts#MODIFIERS`,
`#listeners`).

The key toolbar's keys do not pass through the terminal's text field: they go straight to the stream
(`pwa/src/utils/terminal-bridge.ts#sendKeyToTerminal`,
`pwa/src/components/terminal-view.tsx#TerminalView`). So the field does not follow them: after a
toolbar Backspace or Enter, the keyboard's next suggestion edit is worked out against the word kept
before it. The source comment at `pwa/src/utils/android-input.ts` says otherwise. See Open
questions.

## Permissions

| Role               | May             | May not                                                                   |
| ------------------ | --------------- | ------------------------------------------------------------------------- |
| Full-access device | Type and delete | -                                                                         |
| View-only device   | -               | Send anything typed (`pwa/src/components/terminal-view.tsx#TerminalView`) |

## Validation and messages

None: no message is shown.

## Data touched

None. Typed input goes over the terminal stream ([terminal-stream.md](terminal-stream.md)).

## Known limits

- Detection is by the user agent string and, where present, `userAgentData.platform`; a browser that
  names Android in neither keeps the library's own handling (`pwa/src/utils/platform.ts#isAndroid`).
- The handling was measured with Samsung Keyboard, Gboard and SwiftKey in Chrome
  (`docs/android-device-testing.md`, Keyboards). Other keyboards and browsers are not described.
- Testing it needs a real phone; an emulator or a desktop browser does not send what a phone
  keyboard sends (`docs/android-device-testing.md`, introduction).
- A tap on the phone terminal is a gesture, not a focus; the keyboard opens from the toolbar's
  keyboard key ([gestures.md](gestures.md), [virtual-keyboard.md](virtual-keyboard.md)).

## Open questions

1. The sticky Ctrl of the toolbar moves focus to a separate hidden input that takes one letter
   (`pwa/src/App.tsx#handleCtrlInput`); that input is not covered by this handling. Does Ctrl+letter
   from an Android keyboard work with all three measured keyboards? (Lam Ngoc Khuong)
2. Is any keyboard or browser other than the three measured in Chrome (Firefox for Android, Samsung
   Internet) a supported target? (Lam Ngoc Khuong)
3. The user guide has no page on Android typing; should the keyboard page state what this changes
   for a user (for example that autocorrect edits are sent as deletes and retyping)? (Lam Ngoc Khuong)
4. After a key toolbar Backspace or Enter, the kept word is stale, so the next suggestion edit may
   delete or retype the wrong characters (`pwa/src/utils/terminal-bridge.ts#sendKeyToTerminal`,
   `pwa/src/utils/android-input.ts#listeners`). Should toolbar keys reset or update the kept word?
   (Lam Ngoc Khuong)
