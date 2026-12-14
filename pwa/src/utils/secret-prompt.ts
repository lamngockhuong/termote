// Whether a pane's last line asks for a password: Chat then types nothing
// there, since a command typed at such a prompt would be taken as the
// password. Narrow on purpose: prose that mentions a password, or a yes/no
// question, is not a prompt. A prompt of another shape is not recognised,
// so this is a guard, not a proof.

// The prompts recognised, each a whole line (without what ends it: ":")
const ASKS = new RegExp(
  `^(?:${[
    // sudo, doas
    /\[sudo\] password for [^:]+/,
    /doas \([^)]+\) password/,
    // ssh to a host
    /[^\s@]+@\S+['’]s password/,
    // su, passwd, login, git over HTTPS
    /(?:new |current |old |retype new |\(current\) unix )?password(?: for (?:['’][^'’]+['’]|[^:]+))?/,
    // ssh-add, ssh-keygen, gpg
    /enter (?:old |new |same )?passphrase(?: again)?(?: for [^:]+)?(?: \(empty for no passphrase\))?/,
    /bad passphrase, try again for [^:]+/,
    // a card or token
    /enter pin(?: for [^:]+)?/,
    /(?:repeat|verify|confirm|retype) (?:new )?password/,
  ]
    .map((ask) => ask.source)
    .join('|')}):$`,
  'i',
)

// A choice asked with the password word in it ("Change password? [y/N]")
const CHOICE = /\?|[([]\s*y\s*\/\s*n/i

// The longest line taken for a prompt: a longer one is output, not a prompt
const MAX_PROMPT = 120

// The password prompt the text ends with, or null
export function secretPromptLine(text: string): string | null {
  const lines = text.split('\n')
  while (lines.length && lines[lines.length - 1].trim() === '') lines.pop()
  const line = (lines[lines.length - 1] ?? '').trim()
  if (!line || line.length > MAX_PROMPT || CHOICE.test(line)) return null
  return ASKS.test(line) ? line : null
}
