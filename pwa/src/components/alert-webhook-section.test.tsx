import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { AlertWebhookState } from '../hooks/use-alert-webhook'
import type { AlertWebhookView } from '../hooks/use-mux-api'
import { renderWithLocale } from '../i18n/test-utils'
import { AlertWebhookSection } from './alert-webhook-section'

const hook = vi.hoisted(() => ({
  state: null as unknown as AlertWebhookState,
}))
vi.mock('../hooks/use-alert-webhook', () => ({
  useAlertWebhook: () => hook.state,
}))

const empty: AlertWebhookView = {
  configured: false,
  events: {
    blocked: true,
    done: 'long',
    jobReview: true,
    jobCiFailed: true,
    jobMerged: true,
    jobPrReview: true,
    jobDispatchFailed: true,
    scheduleMissed: true,
  },
  link: true,
  reachableLink: false,
}

const saved: AlertWebhookView = {
  ...empty,
  configured: true,
  preset: 'slack',
  target: 'hooks.slack.com/…',
  reachableLink: true,
}

function state(over: Partial<AlertWebhookState> = {}): AlertWebhookState {
  return {
    view: empty,
    unavailable: false,
    busy: false,
    error: null,
    testResult: null,
    save: vi.fn(async () => true),
    remove: vi.fn(async () => true),
    test: vi.fn(async () => {}),
    ...over,
  }
}

const WARNING = /Messages carry the names of this machine/

function choose(value: string) {
  fireEvent.change(screen.getByRole('combobox', { name: 'Also send to' }), {
    target: { value },
  })
}

beforeEach(() => {
  hook.state = state()
  HTMLDialogElement.prototype.showModal = vi.fn().mockImplementation(function (
    this: HTMLDialogElement,
  ) {
    this.setAttribute('open', '')
  })
  HTMLDialogElement.prototype.close = vi.fn()
})

describe('AlertWebhookSection', () => {
  it('renders nothing while loading or when unavailable', () => {
    hook.state = state({ view: null })
    const { container, rerender } = render(<AlertWebhookSection />)
    expect(container).toBeEmptyDOMElement()
    hook.state = state({ unavailable: true })
    rerender(<AlertWebhookSection />)
    expect(container).toBeEmptyDOMElement()
  })

  it('warns every time a destination is chosen', () => {
    render(<AlertWebhookSection />)
    expect(screen.queryByText(WARNING)).toBeNull()
    for (const p of ['slack', 'ntfy', 'discord', 'telegram', 'json']) {
      choose(p)
      expect(screen.getByRole('note')).toHaveTextContent(WARNING)
    }
    choose('off')
    expect(screen.queryByText(WARNING)).toBeNull()
  })

  it('asks Telegram for a token and a chat id', async () => {
    render(<AlertWebhookSection />)
    choose('telegram')
    const token = screen.getByLabelText('Bot token')
    expect(token).toHaveAttribute('type', 'password')
    expect(token).toHaveAttribute('autocomplete', 'off')
    const save = screen.getByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()
    fireEvent.change(token, { target: { value: ' 1:abc ' } })
    fireEvent.change(screen.getByLabelText('Chat ID'), {
      target: { value: '-100' },
    })
    fireEvent.click(save)
    expect(hook.state.save).toHaveBeenCalledWith({
      preset: 'telegram',
      token: '1:abc',
      chatId: '-100',
      lang: 'en',
    })
  })

  it('keeps the saved URL when its field is left empty', () => {
    hook.state = state({ view: saved })
    render(<AlertWebhookSection />)
    expect(screen.getByText('Saved: hooks.slack.com/…')).toBeInTheDocument()
    expect(screen.getByLabelText('Webhook URL')).toHaveValue('')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(hook.state.save).toHaveBeenCalledWith({
      preset: 'slack',
      url: '',
      lang: 'en',
    })
  })

  it('sends a test only once saved, and shows its result', () => {
    render(<AlertWebhookSection />)
    choose('ntfy')
    expect(screen.getByRole('button', { name: 'Send a test' })).toBeDisabled()
    expect(screen.getByText(/takes \?auth=/)).toBeInTheDocument()
  })

  it('shows the test result and the last failure', () => {
    hook.state = state({
      view: {
        ...saved,
        lastError: 'HTTP 404',
        lastFailureAt: new Date().toISOString(),
      },
      testResult: { error: 'The destination did not take the test message' },
    })
    render(<AlertWebhookSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Send a test' }))
    expect(hook.state.test).toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent(
      'The destination did not take the test message',
    )
    expect(screen.getByText(/Last send failed: HTTP 404/)).toBeInTheDocument()
  })

  it('saves a switch at once, keeping the destination', () => {
    hook.state = state({ view: saved })
    render(<AlertWebhookSection />)
    fireEvent.click(screen.getByRole('switch', { name: 'Checks failed' }))
    expect(hook.state.save).toHaveBeenCalledWith({
      preset: 'slack',
      events: { ...saved.events, jobCiFailed: false },
      link: true,
      lang: 'en',
    })
    fireEvent.click(
      screen.getByRole('switch', { name: 'Termote could not start a job' }),
    )
    expect(hook.state.save).toHaveBeenLastCalledWith(
      expect.objectContaining({
        events: { ...saved.events, jobDispatchFailed: false },
      }),
    )
    fireEvent.click(
      screen.getByRole('switch', { name: 'A scheduled run did not start' }),
    )
    expect(hook.state.save).toHaveBeenLastCalledWith(
      expect.objectContaining({
        events: { ...saved.events, scheduleMissed: false },
      }),
    )
    fireEvent.click(screen.getByRole('switch', { name: 'Link to the pane' }))
    expect(hook.state.save).toHaveBeenLastCalledWith(
      expect.objectContaining({ link: false }),
    )
  })

  it('sends no second save while one is on its way', () => {
    hook.state = state({ view: saved, busy: true })
    render(<AlertWebhookSection />)
    fireEvent.click(screen.getByRole('radio', { name: 'Always' }))
    expect(hook.state.save).not.toHaveBeenCalled()
  })

  it('keeps what was typed when saving fails, and says why', async () => {
    hook.state = state({ save: vi.fn(async () => false), error: 'Refused' })
    render(<AlertWebhookSection />)
    choose('json')
    const url = screen.getByLabelText('Webhook URL')
    fireEvent.change(url, { target: { value: 'https://example.test/h' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(hook.state.save).toHaveBeenCalled())
    expect(url).toHaveValue('https://example.test/h')
    expect(screen.getByRole('alert')).toHaveTextContent('Refused')
  })

  it('keeps a saved Telegram token and shows its chat id', () => {
    hook.state = state({
      view: { ...saved, preset: 'telegram', target: '…', chatId: '-1009' },
    })
    const { rerender } = render(<AlertWebhookSection />)
    expect(screen.getByLabelText('Bot token')).toHaveAttribute(
      'placeholder',
      'Leave empty to keep the saved one',
    )
    expect(screen.getByLabelText('Chat ID')).toHaveAttribute(
      'placeholder',
      '-1009',
    )
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
    hook.state = state({ view: { ...saved, preset: 'telegram', target: '…' } })
    rerender(<AlertWebhookSection />)
    expect(screen.getByLabelText('Chat ID')).toHaveAttribute(
      'placeholder',
      '-1001234567890',
    )
  })

  it('saves the Needs you switch', () => {
    hook.state = state({ view: saved })
    render(<AlertWebhookSection />)
    fireEvent.click(screen.getByRole('switch', { name: 'Needs you' }))
    expect(hook.state.save).toHaveBeenCalledWith(
      expect.objectContaining({
        events: { ...saved.events, blocked: false },
      }),
    )
  })

  it('says Sent after a test went through', () => {
    hook.state = state({ view: saved, testResult: 'sent' })
    render(<AlertWebhookSection />)
    expect(screen.getByRole('status')).toHaveTextContent('Sent')
  })

  it('hides a failure older than the last send that went through', () => {
    const at = (s: number) => new Date(Date.now() - s * 1000).toISOString()
    hook.state = state({
      view: {
        ...saved,
        lastError: 'HTTP 500',
        lastFailureAt: at(60),
        lastSuccessAt: at(10),
      },
    })
    const { rerender } = render(<AlertWebhookSection />)
    expect(screen.queryByText(/Last send failed/)).toBeNull()
    hook.state = state({
      view: { ...saved, lastError: 'HTTP 500', lastFailureAt: 'not a date' },
    })
    rerender(<AlertWebhookSection />)
    expect(screen.queryByText(/Last send failed/)).toBeNull()
    hook.state = state({
      view: {
        ...saved,
        lastError: 'HTTP 500',
        lastFailureAt: at(10),
        lastSuccessAt: at(60),
      },
    })
    rerender(<AlertWebhookSection />)
    expect(screen.getByText(/Last send failed: HTTP 500/)).toBeInTheDocument()
  })

  it('keeps the destination when Off is cancelled or removing fails', async () => {
    hook.state = state({ view: saved, remove: vi.fn(async () => false) })
    render(<AlertWebhookSection />)
    const select = screen.getByRole('combobox', { name: 'Also send to' })
    choose('off')
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))
    expect(hook.state.remove).not.toHaveBeenCalled()
    expect(select).toHaveValue('slack')
    choose('off')
    fireEvent.click(await screen.findByRole('button', { name: 'Stop sending' }))
    await waitFor(() => expect(hook.state.remove).toHaveBeenCalled())
    expect(select).toHaveValue('slack')
  })

  it('says when the links open on this computer only', () => {
    hook.state = state({ view: { ...saved, reachableLink: false } })
    render(<AlertWebhookSection />)
    expect(screen.getByText(/open on this computer only/)).toBeInTheDocument()
  })

  it('says when the messages carry no link', () => {
    hook.state = state({
      view: { ...saved, reachableLink: false, hasLink: false },
    })
    render(<AlertWebhookSection />)
    expect(
      screen.getByText(/The messages carry no link: no address/),
    ).toBeInTheDocument()
    expect(
      screen.getByText(/LAN or Tailscale address and save again/),
    ).toBeInTheDocument()
    expect(
      screen.queryByText(/open on this computer only/),
    ).not.toBeInTheDocument()
  })

  it('asks before removing the saved destination', async () => {
    hook.state = state({ view: saved })
    render(<AlertWebhookSection />)
    choose('off')
    expect(hook.state.remove).not.toHaveBeenCalled()
    fireEvent.click(await screen.findByRole('button', { name: 'Stop sending' }))
    expect(hook.state.remove).toHaveBeenCalled()
  })

  it('speaks Vietnamese', () => {
    hook.state = state({ view: saved })
    renderWithLocale(<AlertWebhookSection />, 'vi')
    expect(screen.getByRole('note')).toHaveTextContent(
      /Chỉ nên gửi vào kênh hoặc cuộc trò chuyện riêng tư/,
    )
    expect(screen.getByRole('button', { name: 'Gửi thử' })).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'Lưu' }))
    expect(hook.state.save).toHaveBeenCalledWith(
      expect.objectContaining({ lang: 'vi' }),
    )
  })
})
