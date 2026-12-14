import { describe, expect, it } from 'vitest'
import { secretPromptLine } from './secret-prompt'

describe('secretPromptLine', () => {
  it.each([
    '[sudo] password for alice:',
    'doas (alice@box) password:',
    "alice@box.local's password:",
    'alice@10.0.0.2’s password:',
    'Password:',
    'password for alice:',
    "Password for 'https://alice@example.com':",
    'New password:',
    'Current password:',
    'Retype new password:',
    'Enter passphrase for key /home/alice/.ssh/id_ed25519:',
    'Enter passphrase (empty for no passphrase):',
    'Enter same passphrase again:',
    'Bad passphrase, try again for /home/alice/.ssh/id_ed25519:',
    'Enter PIN for Token:',
    'Confirm password:',
  ])('takes %j for a password prompt', (line) => {
    expect(secretPromptLine(`$ cmd\n${line}`)).toBe(line)
  })

  it('reads the last line that is not blank, trimmed', () => {
    expect(secretPromptLine('$ sudo true\n  Password: \n\n  \n')).toBe(
      'Password:',
    )
  })

  it.each([
    'Password changed.',
    'Change password? [y/N]:',
    'Enter password? (y/n):',
    'Remember to set a password: it protects the server',
    'password:x', // something typed after it
    '$ echo password:',
    '',
    `Password for ${'x'.repeat(130)}:`,
  ])('does not take %j for one', (line) => {
    expect(secretPromptLine(`$ cmd\n${line}`)).toBeNull()
  })

  it('answers null for text with no line', () => {
    expect(secretPromptLine('')).toBeNull()
    expect(secretPromptLine('\n\n')).toBeNull()
  })
})
