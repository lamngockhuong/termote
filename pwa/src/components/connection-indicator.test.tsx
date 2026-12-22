import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ConnectionDot, ConnectionIndicator } from './connection-indicator'

describe('ConnectionIndicator', () => {
  it('renders connecting state', () => {
    render(<ConnectionIndicator state="connecting" />)
    expect(screen.getByLabelText('Connecting...')).toBeInTheDocument()
    expect(screen.getByLabelText('Connecting...')).toBeDisabled()
  })

  it('renders connected state', () => {
    render(<ConnectionIndicator state="connected" />)
    expect(screen.getByLabelText('Connected')).toBeInTheDocument()
    expect(screen.getByLabelText('Connected')).toBeDisabled()
  })

  it('renders disconnected state and is clickable', () => {
    const onRetry = vi.fn()
    render(<ConnectionIndicator state="disconnected" onRetry={onRetry} />)
    const btn = screen.getByLabelText('Disconnected')
    expect(btn).toBeInTheDocument()
    expect(btn).not.toBeDisabled()
    fireEvent.click(btn)
    expect(onRetry).toHaveBeenCalledTimes(1)
  })

  it('renders error state and is clickable', () => {
    const onRetry = vi.fn()
    render(<ConnectionIndicator state="error" onRetry={onRetry} />)
    const btn = screen.getByLabelText('Connection error')
    expect(btn).not.toBeDisabled()
    fireEvent.click(btn)
    expect(onRetry).toHaveBeenCalledTimes(1)
  })

  it('names an evicted stream, and retries it on click', () => {
    const onRetry = vi.fn()
    render(<ConnectionIndicator state="evicted" onRetry={onRetry} />)
    fireEvent.click(screen.getByLabelText('Disconnected by a newer window'))
    expect(onRetry).toHaveBeenCalledTimes(1)
  })

  it('does not call onRetry when connected (onClick is undefined)', () => {
    const onRetry = vi.fn()
    render(<ConnectionIndicator state="connected" onRetry={onRetry} />)
    fireEvent.click(screen.getByLabelText('Connected'))
    expect(onRetry).not.toHaveBeenCalled()
  })

  it('does not call onRetry when connecting', () => {
    const onRetry = vi.fn()
    render(<ConnectionIndicator state="connecting" onRetry={onRetry} />)
    fireEvent.click(screen.getByLabelText('Connecting...'))
    expect(onRetry).not.toHaveBeenCalled()
  })

  it('renders without onRetry prop', () => {
    render(<ConnectionIndicator state="disconnected" />)
    expect(screen.getByLabelText('Disconnected')).toBeInTheDocument()
  })

  it.each(['disconnected', 'error', 'evicted', 'exited'] as const)(
    'shows the WifiOff icon while %s',
    (state) => {
      const { container } = render(<ConnectionIndicator state={state} />)
      expect(container.querySelector('svg.lucide-wifi-off')).toBeInTheDocument()
    },
  )

  it.each(['connected', 'connecting'] as const)(
    'shows the Wifi icon while %s',
    (state) => {
      const { container } = render(<ConnectionIndicator state={state} />)
      expect(container.querySelector('svg.lucide-wifi')).toBeInTheDocument()
      expect(container.querySelector('svg.lucide-wifi-off')).toBeNull()
    },
  )

  it('ConnectionDot shows the state without a control', () => {
    const { container } = render(<ConnectionDot state="error" />)
    const dot = container.firstElementChild!
    expect(dot).toHaveAttribute('data-state', 'error')
    expect(dot).toHaveAttribute('aria-hidden', 'true')
    expect(screen.queryByRole('button')).toBeNull()
  })
})
