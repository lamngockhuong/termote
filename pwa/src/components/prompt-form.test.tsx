import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { PromptField } from '../hooks/use-mux-api'
import { PromptForm } from './prompt-form'

const onSend = vi.fn()

function renderForm(fields: PromptField[], busy = false) {
  return render(<PromptForm fields={fields} busy={busy} onSend={onSend} />)
}

const send = async () => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
  })
}

const type = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })

beforeEach(() => vi.clearAllMocks())

// OpenCode's question tool: one question, its options and other text
const question: PromptField = {
  key: 'q0',
  type: 'string',
  title: 'Color',
  description: 'Which color?',
  options: [
    { value: 'Red', label: 'Red', detail: 'warm' },
    { value: 'Blue', label: 'Blue' },
  ],
  custom: true,
}

describe('PromptForm', () => {
  it('a Claude Code question takes a note and shows previews', async () => {
    renderForm([
      {
        ...question,
        notes: true,
        options: [
          { value: 'Red', label: 'Red', preview: '+--+\n|R |' },
          { value: 'Blue', label: 'Blue' },
        ],
      },
      {
        key: 'q1',
        type: 'multiselect',
        title: 'Size',
        options: [{ value: 'S', label: 'S' }],
      },
    ])
    expect(screen.getByText(/\+--\+/).tagName).toBe('PRE')
    fireEvent.click(screen.getByRole('radio', { name: /Red/ }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'S' }))
    // The note is behind its button until asked for
    expect(screen.queryByLabelText('Note for Color')).toBeNull()
    fireEvent.click(screen.getAllByRole('button', { name: 'Add a note' })[0])
    expect(screen.getByLabelText('Note for Color')).toHaveFocus()
    type('Note for Color', 'x'.repeat(1025))
    await send()
    expect(onSend).not.toHaveBeenCalled()
    type('Note for Color', 'warm please')
    expect(screen.queryByLabelText('Note for Size')).toBeNull()
    await send()
    expect(onSend).toHaveBeenCalledWith(
      { q0: 'Red', q1: ['S'] },
      { q0: 'warm please' },
    )
  })

  it("a note of a field without a title is named by the field's key", () => {
    renderForm([{ ...question, title: undefined, notes: true }])
    fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
    expect(screen.getByLabelText('Note for q0')).toBeInTheDocument()
  })

  it('a question is a group of options with its own text, sent as picked', async () => {
    renderForm([question])
    const group = screen.getByRole('group', { name: /Color/ })
    expect(group).toHaveTextContent('Which color?')
    expect(screen.getByText('warm')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('radio', { name: /Blue/ }))
    await send()
    expect(onSend).toHaveBeenCalledWith({ q0: 'Blue' }, {})
  })

  it('other text replaces the option picked, and an option replaces it back', async () => {
    renderForm([question])
    fireEvent.click(screen.getByRole('radio', { name: /Red/ }))
    // A row like the options until chosen; then a field, typed into at once
    expect(screen.queryByLabelText('Other answer')).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Other…' }))
    expect(screen.getByLabelText('Other answer')).toHaveFocus()
    type('Other answer', 'Green')
    expect(screen.getByRole('radio', { name: 'Other…' })).toBeChecked()
    expect(screen.getByRole('radio', { name: /Red/ })).not.toBeChecked()
    await send()
    expect(onSend).toHaveBeenLastCalledWith({ q0: 'Green' }, {})
    fireEvent.click(screen.getByRole('radio', { name: /Red/ }))
    await send()
    expect(onSend).toHaveBeenLastCalledWith({ q0: 'Red' }, {})
    // Other again, with the text typed before
    expect(screen.queryByLabelText('Other answer')).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'Other…' }))
    expect(screen.getByLabelText('Other answer')).toHaveValue('Green')
    await send()
    expect(onSend).toHaveBeenLastCalledWith({ q0: 'Green' }, {})
  })

  it('a default that is other text shows its field without taking the focus', () => {
    renderForm([{ ...question, default: 'Teal' }])
    expect(screen.getByLabelText('Other answer')).not.toHaveFocus()
  })

  it('an arrow onto Other picks it without moving the focus into its text', () => {
    renderForm([question])
    const other = screen.getByRole('radio', { name: 'Other…' })
    other.focus()
    fireEvent.keyDown(other, { key: 'ArrowDown' })
    fireEvent.click(other)
    expect(other).toHaveFocus()
    expect(screen.getByLabelText('Other answer')).toBeInTheDocument()
  })

  it('a default that is not an option starts as other text', () => {
    renderForm([{ ...question, default: 'Teal' }])
    expect(screen.getByLabelText('Other answer')).toHaveValue('Teal')
    expect(screen.getByRole('radio', { name: 'Other…' })).toBeChecked()
  })

  it('a digit picks the answer of that number: of the only question, or of the group focused', () => {
    const { unmount } = renderForm([question])
    const form = screen.getByRole('group', { name: /Color/ }).closest('form')
    fireEvent.keyDown(form as HTMLFormElement, { key: '2' })
    expect(screen.getByRole('radio', { name: /Blue/ })).toBeChecked()
    unmount()
    renderForm([
      { key: 'name', type: 'string', title: 'Name' },
      question,
      { ...question, key: 'q9', title: 'Shade' },
    ])
    // Not from a text field, nor from outside a group when there are several
    fireEvent.keyDown(screen.getByLabelText('Name'), { key: '1' })
    fireEvent.keyDown(screen.getByRole('button', { name: 'Send' }), {
      key: '1',
    })
    expect(screen.queryAllByRole('radio', { checked: true })).toHaveLength(0)
    const shade = screen.getByRole('group', { name: /Shade/ })
    fireEvent.keyDown(within(shade).getByRole('radio', { name: /Red/ }), {
      key: '2',
    })
    expect(within(shade).getByRole('radio', { name: /Blue/ })).toBeChecked()
    expect(screen.getAllByRole('radio', { checked: true })).toHaveLength(1)
  })

  it('a field without other text has no Other', () => {
    renderForm([{ ...question, custom: false, default: 'Red' }])
    expect(screen.queryByLabelText('Other answer')).not.toBeInTheDocument()
    expect(screen.getByRole('radio', { name: /Red/ })).toBeChecked()
  })

  it('a multiselect ticks several, adds and drops other text', async () => {
    renderForm([
      {
        key: 'q1',
        type: 'multiselect',
        title: 'Sizes',
        options: [
          { value: 'S', label: 'Small' },
          { value: 'M', label: 'Medium' },
        ],
        custom: true,
        default: ['S'],
      },
    ])
    expect(screen.getByRole('checkbox', { name: 'Small' })).toBeChecked()
    fireEvent.click(screen.getByRole('checkbox', { name: 'Medium' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Small' }))
    // Its field to add other text is behind a row of its own
    expect(screen.queryByLabelText('Other answer')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Other…' }))
    expect(screen.getByLabelText('Other answer')).toHaveFocus()
    const add = screen.getByRole('button', { name: 'Add' })
    expect(add).toBeDisabled()
    type('Other answer', 'XL')
    fireEvent.click(add)
    expect(screen.getByLabelText('Other answer')).toHaveValue('')
    expect(screen.getByRole('checkbox', { name: 'XL' })).toBeChecked()
    // The same text again cannot be added twice
    type('Other answer', 'XL')
    expect(add).toBeDisabled()
    await send()
    expect(onSend).toHaveBeenLastCalledWith({ q1: ['M', 'XL'] }, {})
    fireEvent.click(screen.getByRole('checkbox', { name: 'XL' }))
    await send()
    expect(onSend).toHaveBeenLastCalledWith({ q1: ['M'] }, {})
    // Enter adds the text typed; with nothing to add it is the form's
    type('Other answer', 'XS')
    // Safari's Enter that confirms an IME word (keyCode 229) adds nothing
    fireEvent.keyDown(screen.getByLabelText('Other answer'), {
      key: 'Enter',
      keyCode: 229,
    })
    expect(screen.getByLabelText('Other answer')).toHaveValue('XS')
    fireEvent.keyDown(screen.getByLabelText('Other answer'), { key: 'Enter' })
    expect(screen.getByRole('checkbox', { name: 'XS' })).toBeChecked()
    expect(screen.getByLabelText('Other answer')).toHaveValue('')
    fireEvent.keyDown(screen.getByLabelText('Other answer'), { key: 'Enter' })
    expect(screen.getAllByRole('checkbox', { checked: true })).toHaveLength(2)
  })

  it('fields of every kind, each with its own input, sent typed', async () => {
    renderForm([
      {
        key: 'name',
        type: 'string',
        title: 'Name',
        required: true,
        placeholder: 'my-svc',
        default: 'svc',
      },
      { key: 'email', type: 'string', title: 'Email', format: 'email' },
      { key: 'site', type: 'string', format: 'uri' },
      {
        key: 'replicas',
        type: 'integer',
        title: 'Replicas',
        minimum: 1,
        maximum: 5,
        default: 2,
      },
      { key: 'ratio', type: 'number', title: 'Ratio' },
      {
        key: 'public',
        type: 'boolean',
        title: 'Public',
        description: 'Expose it',
      },
    ])
    expect(screen.getByLabelText(/Name/)).toHaveAttribute(
      'placeholder',
      'my-svc',
    )
    expect(screen.getByLabelText(/Name/)).toHaveValue('svc')
    expect(screen.getByText('(required)', { exact: false })).toBeInTheDocument()
    expect(screen.getByLabelText('Email')).toHaveAttribute('type', 'email')
    // A field without a title is named by its key
    expect(screen.getByLabelText('site')).toHaveAttribute('type', 'url')
    const replicas = screen.getByLabelText('Replicas')
    expect(replicas).toHaveAttribute('type', 'number')
    expect(replicas).toHaveAttribute('inputmode', 'numeric')
    expect(replicas).toHaveAttribute('step', '1')
    expect(replicas).toHaveAttribute('min', '1')
    expect(screen.getByLabelText('Ratio')).toHaveAttribute(
      'inputmode',
      'decimal',
    )
    expect(screen.getByLabelText('Ratio')).toHaveAttribute('step', 'any')
    expect(screen.getByLabelText(/Public/)).not.toBeChecked()
    type('Ratio', '0.5')
    fireEvent.click(screen.getByLabelText(/Public/))
    await send()
    expect(onSend).toHaveBeenCalledWith(
      {
        name: 'svc',
        replicas: 2,
        ratio: 0.5,
        public: true,
      },
      {},
    )
  })

  it('a required checkbox is marked as other fields are', () => {
    renderForm([
      { key: 'ok', type: 'boolean', title: 'Agree', required: true },
      { key: 'opt', type: 'boolean', title: 'Optional' },
    ])
    expect(screen.getByLabelText(/Agree/)).toHaveAccessibleName(
      /^Agree\s*\(required\)$/,
    )
    expect(screen.getByLabelText('Optional')).toHaveAccessibleName('Optional')
    expect(screen.getByLabelText(/Agree/)).not.toHaveAttribute('aria-invalid')
  })

  it('sums up the fields to fix in a live region once a send fails', async () => {
    renderForm([
      { key: 'name', type: 'string', title: 'Name', required: true },
      { key: 'n', type: 'integer', title: 'N', maximum: 5 },
    ])
    const summary = screen.getByText(
      (_, el) => el?.getAttribute('aria-live') === 'polite',
    )
    expect(summary).toBeEmptyDOMElement()
    type('N', '9')
    await send()
    expect(summary).toHaveTextContent('2 fields need a fix before sending.')
    // Focus still goes to the first field to fix
    expect(screen.getByLabelText(/Name/)).toHaveFocus()
    type(/Name/, 'svc')
    expect(summary).toHaveTextContent('1 field needs a fix before sending.')
    type('N', '3')
    expect(summary).toBeEmptyDOMElement()
    await send()
    expect(onSend).toHaveBeenCalledWith({ name: 'svc', n: 3 }, {})
  })

  it('date fields use the date inputs', () => {
    renderForm([
      { key: 'd', type: 'string', format: 'date' },
      { key: 'dt', type: 'string', format: 'date-time' },
      { key: 'b', type: 'boolean', default: true },
    ])
    expect(screen.getByLabelText('d')).toHaveAttribute('type', 'date')
    expect(screen.getByLabelText('dt')).toHaveAttribute(
      'type',
      'datetime-local',
    )
    expect(screen.getByLabelText('b')).toBeChecked()
  })

  it('shows what is missing or out of range only once a send is tried', async () => {
    renderForm([
      { key: 'name', type: 'string', title: 'Name', required: true },
      { key: 'n', type: 'integer', title: 'N', minimum: 1, maximum: 5 },
      { key: 'x', type: 'number', title: 'X', minimum: 0 },
      { key: 'y', type: 'number', title: 'Y', maximum: 1 },
      {
        key: 'r',
        type: 'multiselect',
        title: 'R',
        options: [
          { value: 'a', label: 'A' },
          { value: 'b', label: 'B' },
          { value: 'c', label: 'C' },
        ],
        minItems: 1,
        maxItems: 2,
      },
      {
        key: 'few',
        type: 'multiselect',
        title: 'Few',
        options: [{ value: 'a', label: 'A1' }],
        minItems: 2,
      },
      {
        key: 'one',
        type: 'multiselect',
        title: 'One',
        options: [
          { value: 'a', label: 'A2' },
          { value: 'b', label: 'B2' },
        ],
        maxItems: 1,
      },
    ])
    type('N', '9')
    type('X', '-1')
    type('Y', '2')
    for (const name of ['A', 'B', 'C', 'A1', 'A2', 'B2'])
      fireEvent.click(screen.getByRole('checkbox', { name }))
    expect(screen.queryByText('This field needs an answer.')).toBeNull()
    await send()
    expect(onSend).not.toHaveBeenCalled()
    expect(screen.getByText('This field needs an answer.')).toBeInTheDocument()
    expect(screen.getByLabelText(/Name/)).toHaveAttribute(
      'aria-invalid',
      'true',
    )
    expect(screen.getByLabelText(/Name/)).toHaveAccessibleDescription(
      'This field needs an answer.',
    )
    // The first field to fix takes the focus
    expect(screen.getByLabelText(/Name/)).toHaveFocus()
    expect(screen.getByText('Enter a number from 1 to 5.')).toBeInTheDocument()
    expect(
      screen.getByText('Enter a number of at least 0.'),
    ).toBeInTheDocument()
    expect(screen.getByText('Enter a number of at most 1.')).toBeInTheDocument()
    expect(screen.getByText('Choose 1 to 2.')).toBeInTheDocument()
    expect(screen.getByText('Choose at least 2.')).toBeInTheDocument()
    expect(screen.getByText('Choose at most 1.')).toBeInTheDocument()
    expect(screen.getByRole('group', { name: /^R/ })).toHaveAttribute(
      'aria-invalid',
      'true',
    )
  })

  it('a group to fix gives its first input the focus; text out of its length is marked', async () => {
    renderForm([
      {
        key: 'r',
        type: 'multiselect',
        title: 'R',
        options: [{ value: 'a', label: '' }],
        required: true,
      },
      { key: 'a', type: 'string', title: 'A', minLength: 3, maxLength: 5 },
      { key: 'b', type: 'string', title: 'B', minLength: 3 },
      { key: 'c', type: 'string', title: 'C', maxLength: 2 },
    ])
    // An option without a label is named by its value
    const a = screen.getByRole('checkbox', { name: 'a' })
    type('A', 'xy')
    type('B', 'xy')
    type('C', 'xyz')
    await send()
    expect(a).toHaveFocus()
    expect(screen.getByText('Enter 3 to 5 characters.')).toBeInTheDocument()
    expect(screen.getByText('Enter at least 3 characters.')).toBeInTheDocument()
    expect(screen.getByText('Enter at most 2 characters.')).toBeInTheDocument()
  })

  it('a condition on a multiselect holds while the value is picked', async () => {
    renderForm([
      {
        key: 'm',
        type: 'multiselect',
        title: 'M',
        options: [
          { value: 'a', label: 'A' },
          { value: 'b', label: 'B' },
        ],
      },
      {
        key: 'x',
        type: 'string',
        title: 'X',
        when: [{ key: 'm', op: 'eq', value: 'a' }],
      },
      {
        key: 'y',
        type: 'string',
        title: 'Y',
        when: [{ key: 'm', op: 'neq', value: 'a' }],
      },
    ])
    expect(screen.queryByLabelText('X')).toBeNull()
    fireEvent.click(screen.getByRole('checkbox', { name: 'B' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'A' }))
    expect(screen.getByLabelText('X')).toBeInTheDocument()
    expect(screen.queryByLabelText('Y')).toBeNull()
  })

  it('refuses a number that is not whole, and text over the limit', async () => {
    renderForm([
      { key: 'n', type: 'integer', title: 'N' },
      { key: 'x', type: 'number', title: 'X' },
      { key: 's', type: 'string', title: 'S' },
    ])
    type('N', '2.5')
    type('S', 'x'.repeat(1025))
    await send()
    expect(onSend).not.toHaveBeenCalled()
    expect(screen.getByText('Enter a whole number.')).toBeInTheDocument()
    expect(
      screen.getByText('Too long: the limit is 1024 bytes.'),
    ).toBeInTheDocument()
  })

  it('a field shows only while its conditions hold, and is sent only then', async () => {
    renderForm([
      { key: 'public', type: 'boolean', title: 'Public' },
      {
        key: 'domain',
        type: 'string',
        title: 'Domain',
        required: true,
        when: [{ key: 'public', op: 'eq', value: true }],
      },
      {
        key: 'reason',
        type: 'string',
        title: 'Reason',
        when: [{ key: 'public', op: 'neq', value: true }],
      },
    ])
    expect(screen.queryByLabelText(/Domain/)).toBeNull()
    type('Reason', 'internal')
    await send()
    expect(onSend).toHaveBeenLastCalledWith(
      { public: false, reason: 'internal' },
      {},
    )
    fireEvent.click(screen.getByLabelText('Public'))
    expect(screen.queryByLabelText('Reason')).toBeNull()
    type(/Domain/, 'd.com')
    await send()
    expect(onSend).toHaveBeenLastCalledWith(
      { public: true, domain: 'd.com' },
      {},
    )
  })

  it('locks every input while sending', () => {
    renderForm([question, { key: 'b', type: 'boolean' }], true)
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
    expect(screen.getByRole('radio', { name: /Red/ })).toBeDisabled()
    expect(screen.getByRole('radio', { name: 'Other…' })).toBeDisabled()
    expect(screen.getByLabelText('b')).toBeDisabled()
  })

  it('marks hidden characters in what the agent wrote', () => {
    renderForm([
      {
        key: 'k',
        type: 'string',
        title: 'Pick\u202e',
        placeholder: 'p\u200b',
      },
    ])
    expect(screen.getByLabelText(/Pick/)).toHaveAccessibleName(/U\+202E/)
    expect(screen.getByLabelText(/Pick/).getAttribute('placeholder')).toMatch(
      /U\+200B/,
    )
  })

  describe('as tabs (a Claude Code question held for its hook)', () => {
    it('keeps a question held under the tabs when nothing around it scrolls', () => {
      vi.stubGlobal(
        'ResizeObserver',
        class {
          observe() {}
          disconnect() {}
        },
      )
      try {
        render(
          <PromptForm fields={[question]} busy={false} tabs onSend={onSend} />,
        )
        expect(
          screen.getByRole('group', { name: /Which color/ }).firstElementChild,
        ).toHaveClass('sticky')
      } finally {
        vi.unstubAllGlobals()
      }
    })

    it('holds a question under the tabs only while it leaves its answers room', () => {
      // The question's height, and the box its answers scroll in
      let questionHeight = 60
      const observers: (() => void)[] = []
      class FakeResizeObserver {
        constructor(private cb: () => void) {
          observers.push(() => this.cb())
        }
        observe() {}
        disconnect() {}
      }
      vi.stubGlobal('ResizeObserver', FakeResizeObserver)
      const heights = vi
        .spyOn(HTMLElement.prototype, 'offsetHeight', 'get')
        .mockImplementation(function (this: HTMLElement) {
          return this.id.endsWith('-question') ? questionHeight : 0
        })
      const boxHeight = vi
        .spyOn(HTMLElement.prototype, 'clientHeight', 'get')
        .mockImplementation(function (this: HTMLElement) {
          return this.dataset.box === '' ? 400 : 0
        })
      try {
        render(
          <div data-box="" style={{ overflowY: 'auto' }}>
            <PromptForm fields={[question]} busy={false} tabs onSend={onSend} />
          </div>,
        )
        const heading = () =>
          screen.getByRole('group', { name: /Which color/ }).firstElementChild
        // Short: held over the answers scrolled under it
        expect(heading()).toHaveClass('sticky')
        // As tall as most of the box (a long question on a phone): it
        // scrolls with its answers rather than covering them
        questionHeight = 300
        act(() => {
          for (const o of observers) o()
        })
        expect(heading()).not.toHaveClass('sticky')
      } finally {
        heights.mockRestore()
        boxHeight.mockRestore()
        vi.unstubAllGlobals()
      }
    })

    const fields: PromptField[] = [
      {
        key: 'q0',
        type: 'string',
        title: 'Color',
        description: 'Which color?',
        required: true,
        custom: true,
        notes: true,
        options: [
          { value: 'Red', label: 'Red' },
          { value: 'Blue', label: 'Blue' },
        ],
      },
      {
        key: 'q1',
        type: 'multiselect',
        title: 'Sizes',
        required: true,
        custom: true,
        notes: true,
        options: [
          { value: 'S', label: 'Small' },
          { value: 'L', label: 'Large' },
        ],
      },
    ]
    const renderTabs = () =>
      render(<PromptForm fields={fields} busy={false} tabs onSend={onSend} />)
    // The tab shown, without its done mark
    const selected = () =>
      screen
        .getByRole('tab', { selected: true })
        .textContent?.replace(/^✓|\s*\(answered\)$/g, '')
    // A label finds the hidden panels' fields too: the first question's
    const other = () => screen.getAllByLabelText('Other answer')[0]
    const radio = (name: string) => screen.getByRole('radio', { name })

    it('shows one question at a time behind its tab, then a tab to send', () => {
      renderTabs()
      const tabs = screen.getAllByRole('tab')
      expect(tabs.map((t) => t.textContent)).toEqual([
        'Color',
        'Sizes',
        'Submit',
      ])
      expect(selected()).toBe('Color')
      expect(tabs[0]).toHaveAttribute('tabindex', '0')
      expect(tabs[1]).toHaveAttribute('tabindex', '-1')
      expect(screen.getByRole('group', { name: /Color/ })).toBeVisible()
      expect(
        screen.getByRole('group', { name: /Sizes/, hidden: true }),
      ).not.toBeVisible()
      // One main button: Next on a question, Send on the last tab
      expect(screen.queryByRole('button', { name: 'Send' })).toBeNull()
      expect(screen.getByRole('button', { name: 'Next' })).toBeVisible()
      // Any tab is reached with a tap
      fireEvent.click(tabs[2])
      expect(selected()).toBe('Submit')
      expect(screen.getByText('Review your answers')).toBeVisible()
      expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
      expect(screen.getByRole('button', { name: 'Send' })).toBeVisible()
    })

    it('a single choice picked moves on and marks its tab done', () => {
      renderTabs()
      fireEvent.click(radio('Blue'))
      expect(selected()).toBe('Sizes')
      expect(screen.getByRole('tab', { selected: true })).toHaveFocus()
      expect(
        screen.getByRole('tab', { name: 'Color (answered)' }),
      ).toBeInTheDocument()
      // Picked again from its tab, the same option still moves on
      fireEvent.click(screen.getByRole('tab', { name: /Color/ }))
      fireEvent.click(radio('Blue'))
      expect(selected()).toBe('Sizes')
    })

    it('several choices stay until Next; other text does not move on', () => {
      renderTabs()
      fireEvent.click(radio('Other…'))
      fireEvent.change(other(), { target: { value: 'Green' } })
      expect(selected()).toBe('Color')
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      expect(selected()).toBe('Sizes')
      fireEvent.click(screen.getByRole('checkbox', { name: 'Small' }))
      expect(selected()).toBe('Sizes')
      fireEvent.click(screen.getByRole('button', { name: 'Next' }))
      expect(selected()).toBe('Submit')
      expect(screen.getByRole('button', { name: /^Color/ })).toHaveTextContent(
        'Green',
      )
      expect(screen.getByRole('button', { name: /^Sizes/ })).toHaveTextContent(
        'Small',
      )
    })

    it('the arrows move between tabs, but not out of a text field', () => {
      renderTabs()
      const red = radio('Red')
      fireEvent.keyDown(red, { key: 'ArrowRight' })
      expect(selected()).toBe('Sizes')
      fireEvent.keyDown(screen.getByRole('tab', { selected: true }), {
        key: 'ArrowRight',
      })
      expect(selected()).toBe('Submit')
      // No further than the ends
      fireEvent.keyDown(screen.getByRole('tab', { selected: true }), {
        key: 'ArrowRight',
      })
      expect(selected()).toBe('Submit')
      fireEvent.keyDown(screen.getByRole('tab', { selected: true }), {
        key: 'ArrowLeft',
      })
      fireEvent.keyDown(screen.getByRole('tab', { selected: true }), {
        key: 'ArrowLeft',
      })
      fireEvent.keyDown(screen.getByRole('tab', { selected: true }), {
        key: 'ArrowLeft',
      })
      expect(selected()).toBe('Color')
      // Typing, or another key, or a modifier: the tab stays
      fireEvent.click(radio('Other…'))
      fireEvent.keyDown(other(), {
        key: 'ArrowRight',
      })
      fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
      fireEvent.keyDown(screen.getByLabelText('Note for Color'), {
        key: 'ArrowRight',
      })
      fireEvent.keyDown(red, { key: 'ArrowRight', shiftKey: true })
      fireEvent.keyDown(red, { key: 'Enter' })
      expect(selected()).toBe('Color')
    })

    it("a digit picks the shown question's answer of that number", () => {
      renderTabs()
      const tab = () => screen.getByRole('tab', { selected: true })
      // From the tab row: the second option, which moves on
      fireEvent.keyDown(tab(), { key: '2' })
      expect(selected()).toBe('Sizes')
      fireEvent.click(screen.getByRole('tab', { name: /Color/ }))
      expect(radio('Blue')).toBeChecked()
      // With a modifier, or a number without an answer: nothing
      fireEvent.keyDown(tab(), { key: '1', ctrlKey: true })
      fireEvent.keyDown(tab(), { key: '9' })
      expect(radio('Blue')).toBeChecked()
      expect(selected()).toBe('Color')
      // Other's number opens its field to type in
      fireEvent.keyDown(tab(), { key: '3' })
      expect(other()).toHaveFocus()
      // Typed text keeps its digits
      fireEvent.keyDown(other(), { key: '1' })
      expect(radio('Other…')).toBeChecked()
      fireEvent.click(screen.getByRole('tab', { name: /Sizes/ }))
      // Several choices: a digit ticks and unticks, and stays
      fireEvent.keyDown(tab(), { key: '2' })
      expect(screen.getByRole('checkbox', { name: 'Large' })).toBeChecked()
      fireEvent.keyDown(tab(), { key: '2' })
      expect(screen.getByRole('checkbox', { name: 'Large' })).not.toBeChecked()
      fireEvent.keyDown(tab(), { key: '3' })
      expect(screen.getAllByLabelText('Other answer')[1]).toHaveFocus()
      expect(selected()).toBe('Sizes')
    })

    it('the main button goes to the row of actions given', async () => {
      const row = document.createElement('div')
      document.body.append(row)
      try {
        render(
          <PromptForm
            fields={fields.map((f) => ({ ...f, required: false }))}
            busy={false}
            tabs
            actions={row}
            onSend={onSend}
          />,
        )
        const next = screen.getByRole('button', { name: 'Next' })
        expect(row).toContainElement(next)
        fireEvent.click(next)
        expect(selected()).toBe('Sizes')
        fireEvent.click(screen.getByRole('button', { name: 'Next' }))
        await act(async () => {
          fireEvent.click(screen.getByRole('button', { name: 'Send' }))
        })
        expect(onSend).toHaveBeenCalledWith({}, {})
      } finally {
        row.remove()
      }
    })

    it('an option reached with an arrow is not taken as picked', () => {
      renderTabs()
      const blue = radio('Blue')
      fireEvent.keyDown(blue, { key: 'ArrowDown' })
      fireEvent.click(blue)
      expect(selected()).toBe('Color')
      fireEvent.keyUp(blue, { key: 'ArrowDown' })
      // Space picks it
      fireEvent.keyDown(blue, { key: ' ' })
      fireEvent.click(blue)
      expect(selected()).toBe('Sizes')
    })

    it('Enter in a question moves on; on the send tab it sends', async () => {
      renderTabs()
      fireEvent.click(radio('Other…'))
      fireEvent.change(other(), { target: { value: 'Green' } })
      fireEvent.submit(other())
      expect(selected()).toBe('Sizes')
      fireEvent.click(screen.getByRole('checkbox', { name: 'Large' }))
      fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
      await act(async () => {
        fireEvent.submit(screen.getByRole('button', { name: 'Send' }))
      })
      expect(onSend).toHaveBeenCalledWith({ q0: 'Green', q1: ['L'] }, {})
    })

    it('the send tab lists what is missing, and a row goes to its question', async () => {
      renderTabs()
      fireEvent.click(radio('Red'))
      fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
      expect(screen.getByText('Not answered')).toHaveClass('text-warning')
      await send()
      expect(onSend).not.toHaveBeenCalled()
      expect(
        screen.getByText('1 question needs an answer or a fix before sending.'),
      ).toBeInTheDocument()
      // Still on the send tab
      expect(selected()).toBe('Submit')
      fireEvent.click(screen.getByRole('button', { name: /Sizes/ }))
      expect(selected()).toBe('Sizes')
      expect(screen.getByRole('tab', { selected: true })).toHaveFocus()
      // The problem shows at the question too, once a send was tried
      expect(
        screen.getByText('This field needs an answer.'),
      ).toBeInTheDocument()
      fireEvent.click(screen.getByRole('checkbox', { name: 'Small' }))
      fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
      type('Note for Sizes', 'snug')
      fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
      expect(screen.getByText('Note: snug')).toBeVisible()
      await send()
      expect(onSend).toHaveBeenCalledWith(
        { q0: 'Red', q1: ['S'] },
        { q1: 'snug' },
      )
    })

    it('the row scrolls to the tab shown, not while text is typed', () => {
      const scroll = vi.fn()
      Element.prototype.scrollIntoView = scroll
      try {
        renderTabs()
        fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
        // Opened: the note is shown whole, under the card's actions
        expect(scroll).toHaveBeenCalledTimes(1)
        expect(scroll.mock.contexts[0]).toBe(
          screen.getByLabelText('Note for Color'),
        )
        type('Note for Color', 'warm')
        expect(scroll).toHaveBeenCalledTimes(1)
        fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
        expect(scroll).toHaveBeenCalledTimes(2)
        expect(scroll.mock.contexts[1]).toBe(
          screen.getByRole('tab', { name: 'Submit' }),
        )
      } finally {
        delete (Element.prototype as Partial<Element>).scrollIntoView
      }
    })

    it('a question not required may be left unanswered', async () => {
      render(
        <PromptForm
          fields={fields.map((f) => ({ ...f, required: false, notes: false }))}
          busy={false}
          tabs
          onSend={onSend}
        />,
      )
      fireEvent.click(radio('Red'))
      fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
      // Said, but not as a problem
      expect(screen.getByText('Not answered')).toHaveClass('text-fg-muted')
      await send()
      expect(onSend).toHaveBeenCalledWith({ q0: 'Red' }, {})
    })

    it('a question without a note sends without one', async () => {
      render(
        <PromptForm
          fields={[{ ...fields[0], notes: false }]}
          busy={false}
          tabs
          onSend={onSend}
        />,
      )
      expect(screen.queryByRole('button', { name: 'Add a note' })).toBeNull()
      fireEvent.click(radio('Red'))
      expect(selected()).toBe('Submit')
      await send()
      expect(onSend).toHaveBeenCalledWith({ q0: 'Red' }, {})
    })

    it('a note too long shows on the send tab beside its answer', async () => {
      renderTabs()
      fireEvent.click(screen.getByRole('button', { name: 'Add a note' }))
      type('Note for Color', 'x'.repeat(1025))
      fireEvent.click(radio('Red'))
      // Not done while its note is too long
      expect(screen.getByRole('tab', { name: 'Color' })).toBeInTheDocument()
      fireEvent.click(screen.getByRole('checkbox', { name: 'Large' }))
      fireEvent.click(screen.getByRole('tab', { name: 'Submit' }))
      const row = screen.getByRole('button', { name: /^Color/ })
      expect(row).toHaveTextContent('Red')
      expect(row).toHaveTextContent('Too long: the limit is 1024 bytes.')
      await send()
      expect(onSend).not.toHaveBeenCalled()
    })
  })
})
