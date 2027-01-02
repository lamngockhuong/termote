import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  Change,
  MachineCheck,
  MachineListing,
  Read,
  UserKey,
} from '../utils/desktop-tools'
import { authorizeCommand, MachinesSection } from './machines-section'

const mock = vi.hoisted(() => ({
  list: vi.fn<() => Promise<Read<MachineListing>>>(),
  scan: vi.fn<(a: string) => Promise<Change<MachineCheck>>>(),
  check: vi.fn<(cancel?: boolean) => Promise<Change<MachineCheck>>>(),
  add: vi.fn<(l: string) => Promise<Change<string>>>(),
  remove: vi.fn<(id: string) => Promise<Change<boolean>>>(),
  enable: vi.fn<(id: string, on: boolean) => Promise<Change<boolean>>>(),
  key: vi.fn<(create?: boolean) => Promise<Change<UserKey>>>(),
  hosts: vi.fn<() => Promise<Read<string[]>>>(),
  changed: vi.fn(),
  copy: vi.fn<(s: string) => Promise<void>>(),
}))
vi.mock('../utils/desktop-tools', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../utils/desktop-tools')>()),
  fetchMachineListing: () => mock.list(),
  scanMachine: (a: string) => mock.scan(a),
  checkMachine: (c?: boolean) => mock.check(c),
  addMachine: (l: string) => mock.add(l),
  removeMachine: (id: string) => mock.remove(id),
  setMachineEnabled: (id: string, on: boolean) => mock.enable(id, on),
  fetchUserKey: (c?: boolean) => mock.key(c),
  fetchMachineHosts: () => mock.hosts(),
  machinesChanged: () => mock.changed(),
}))
const retry = vi.hoisted(() => vi.fn<(id: string) => Promise<string>>())
vi.mock('../hooks/use-mux-api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../hooks/use-mux-api')>()),
  retryMachine: (id: string) => retry(id),
}))
vi.mock('../utils/copy-text', () => ({
  writeClipboard: (s: string) => mock.copy(s),
}))

const listing = (o: Partial<MachineListing> = {}): Read<MachineListing> => ({
  kind: 'ok',
  value: {
    machines: [
      { id: 'm1', label: 'Pi', status: 'online' },
      { id: 'm2', label: 'Box', status: 'weird' },
    ],
    adding: '',
    ...o,
  },
})

const checked = (o: Partial<MachineCheck> = {}): Change<MachineCheck> => ({
  kind: 'ok',
  value: {
    alias: 'pi',
    login: true,
    version: '',
    questions: [
      { flag: 'allow-install', value: 'latest', text: 'Install Termote?' },
    ],
    message: '',
    ...o,
  },
})

const key = (o: Partial<UserKey> = {}): Change<UserKey> => ({
  kind: 'ok',
  value: {
    found: true,
    created: false,
    path: '/home/u/.ssh/id_ed25519.pub',
    key: 'ssh-ed25519 AAAAC3Nz u@host',
    type: 'ED25519',
    fingerprint: 'SHA256:abc',
    ...o,
  },
})

const click = async (name: string | RegExp) => {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name }))
  })
}

const startAdd = async (alias = 'pi') => {
  await screen.findByText('Pi')
  await click('Add a machine')
  fireEvent.change(screen.getByLabelText('SSH alias or host name'), {
    target: { value: alias },
  })
}

beforeEach(() => {
  for (const f of Object.values(mock)) f.mockReset()
  retry.mockReset()
  mock.list.mockResolvedValue(listing())
  mock.hosts.mockResolvedValue({ kind: 'ok', value: [] })
  mock.copy.mockResolvedValue()
})
afterEach(() => vi.useRealTimers())

describe('authorizeCommand', () => {
  it('quotes a plain key, refuses one a shell would read', () => {
    expect(authorizeCommand('ssh-ed25519 AAAA+/= u@host')).toBe(
      "mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo 'ssh-ed25519 AAAA+/= u@host' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys",
    )
    expect(authorizeCommand("ssh-ed25519 AAAA it's")).toBeNull()
    expect(authorizeCommand('ssh-ed25519 AAAA $(x)')).toBeNull()
  })
})

describe('MachinesSection', () => {
  const two = (box: string) =>
    listing({
      machines: [
        { id: 'm1', label: 'Pi', status: 'online' },
        { id: 'm2', label: 'Box', status: box },
      ],
    })

  it('disables one machine, which then offers Enable and no Retry', async () => {
    mock.list.mockResolvedValueOnce(two('offline'))
    mock.list.mockResolvedValue(two('disabled'))
    mock.enable.mockResolvedValue({ kind: 'ok', value: false })
    render(<MachinesSection />)
    await screen.findByText('Box')
    await click('Disable Box')
    expect(mock.enable).toHaveBeenCalledWith('m2', false)
    expect(mock.changed).toHaveBeenCalled()
    expect(screen.getByRole('status').textContent).toContain('Box disabled')
    expect(screen.getByText('Disabled')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Enable Box' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Disable Pi' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: /Try connecting/ })).toBeNull()
    expect(retry).not.toHaveBeenCalled()
  })

  it('enables a machine and tries it at once', async () => {
    mock.list.mockResolvedValueOnce(two('disabled'))
    mock.list.mockResolvedValue(two('online'))
    mock.enable.mockResolvedValue({ kind: 'ok', value: true })
    retry.mockResolvedValue('online')
    render(<MachinesSection />)
    await screen.findByText('Box')
    await click('Enable Box')
    expect(mock.enable).toHaveBeenCalledWith('m2', true)
    await waitFor(() => expect(retry).toHaveBeenCalledWith('m2'))
    expect(await screen.findByText('Box is online again.')).toBeTruthy()
  })

  it('tells the sidebar and tries the machine once the section closed', async () => {
    mock.list.mockResolvedValue(two('disabled'))
    let done: (r: Change<boolean>) => void = () => {}
    mock.enable.mockReturnValue(new Promise((r) => (done = r)))
    retry.mockResolvedValue('online')
    const { unmount } = render(<MachinesSection />)
    await screen.findByText('Box')
    await click('Enable Box')
    unmount()
    await act(async () => done({ kind: 'ok', value: true }))
    expect(retry).toHaveBeenCalledWith('m2')
    expect(mock.changed).toHaveBeenCalledTimes(2)
  })

  it('says a Termote is too old to disable a machine', async () => {
    mock.enable.mockResolvedValue({ kind: 'refused', code: 'old', message: '' })
    render(<MachinesSection />)
    await screen.findByText('Pi')
    await click('Disable Pi')
    expect(screen.getByRole('alert').textContent).toContain(
      'too old to disable',
    )
  })

  it('shows nothing until read, then a refusal', async () => {
    let done: (r: Read<MachineListing>) => void = () => {}
    mock.list.mockReturnValue(new Promise((r) => (done = r)))
    const { container } = render(<MachinesSection />)
    expect(container).toBeEmptyDOMElement()
    await act(async () => done({ kind: 'refused', code: 'old', message: '' }))
    expect(screen.getByRole('alert').textContent).toContain('too old to add')
  })

  it('lists the machines with their status, or none', async () => {
    const { unmount } = render(<MachinesSection />)
    expect(await screen.findByText('Pi')).toBeTruthy()
    expect(screen.getByText('Online')).toBeTruthy()
    // A status the page does not know shows as it came
    expect(screen.getByText('weird')).toBeTruthy()
    unmount()
    mock.list.mockResolvedValue(listing({ machines: [] }))
    render(<MachinesSection />)
    expect(await screen.findByText('No machine yet.')).toBeTruthy()
  })

  it('removes one, saying whether its key stayed', async () => {
    mock.remove.mockResolvedValueOnce({ kind: 'ok', value: false })
    render(<MachinesSection />)
    await screen.findByText('Pi')
    await click('Remove Pi')
    expect(mock.remove).toHaveBeenCalledWith('m1')
    expect(mock.changed).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('status').textContent).toBe(
      'Pi removed, and Termote’s key with it.',
    )
    mock.remove.mockResolvedValueOnce({ kind: 'ok', value: true })
    await click('Remove Box')
    expect(screen.getByRole('status').textContent).toContain('key stays')
    // Cancelled in the app's dialog: nothing said
    mock.remove.mockResolvedValueOnce({ kind: 'cancelled' })
    await click('Remove Pi')
    expect(screen.queryByRole('status')).toBeNull()
    mock.remove.mockResolvedValueOnce({
      kind: 'refused',
      code: 'busy',
      message: '',
    })
    await click('Remove Pi')
    expect(screen.getByRole('alert').textContent).toContain(
      'Another change of this Termote',
    )
  })

  it('retries a machine not online, saying the status it reached', async () => {
    const { RequestError } = await import('../hooks/use-mux-api')
    render(<MachinesSection />)
    await screen.findByText('Pi')
    // Only the machine not online offers a retry
    expect(
      screen.queryByRole('button', { name: 'Try connecting to Pi again now' }),
    ).toBeNull()
    retry.mockResolvedValueOnce('online')
    await click('Try connecting to Box again now')
    expect(retry).toHaveBeenCalledWith('m2')
    expect(mock.changed).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('status').textContent).toBe('Box is online again.')
    retry.mockResolvedValueOnce('unauthorized')
    await click('Try connecting to Box again now')
    expect(screen.getByRole('alert').textContent).toBe(
      'Box is still not reachable: Key refused.',
    )
    retry.mockResolvedValueOnce('newer')
    await click('Try connecting to Box again now')
    expect(screen.getByRole('alert').textContent).toContain(': newer.')
    retry.mockRejectedValueOnce(new Error('down'))
    await click('Try connecting to Box again now')
    expect(screen.getByRole('alert').textContent).toBe('Could not retry Box.')
    // View-only: the app says so itself, nothing here
    retry.mockRejectedValueOnce(
      new RequestError(403, 'view_only', 'view-only device'),
    )
    await click('Try connecting to Box again now')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('only tells the sidebar of a retry that ends after the section closed', async () => {
    let done: (s: string) => void = () => {}
    let fail: (e: Error) => void = () => {}
    retry.mockReturnValueOnce(new Promise((r) => (done = r)))
    const { unmount } = render(<MachinesSection />)
    await screen.findByText('Box')
    await click('Try connecting to Box again now')
    unmount()
    await act(async () => done('online'))
    expect(mock.changed).toHaveBeenCalledTimes(1)
    retry.mockReturnValueOnce(new Promise((_, r) => (fail = r)))
    const second = render(<MachinesSection />)
    await screen.findByText('Box')
    await click('Try connecting to Box again now')
    second.unmount()
    await act(async () => fail(new Error('down')))
    expect(mock.changed).toHaveBeenCalledTimes(1)
  })

  it('offers the Hosts of ~/.ssh/config; a pick fills the alias only', async () => {
    mock.hosts.mockResolvedValue({ kind: 'ok', value: ['pi', 'laughtale'] })
    mock.scan.mockResolvedValue(checked({ alias: 'laughtale' }))
    render(<MachinesSection />)
    await screen.findByText('Pi')
    expect(mock.hosts).not.toHaveBeenCalled()
    await click('Add a machine')
    expect(mock.hosts).toHaveBeenCalledTimes(1)
    expect(screen.getByText('From your ~/.ssh/config:')).toBeTruthy()
    await click('laughtale')
    expect(
      (screen.getByLabelText('SSH alias or host name') as HTMLInputElement)
        .value,
    ).toBe('laughtale')
    expect(
      screen
        .getByRole('button', { name: 'laughtale' })
        .getAttribute('aria-pressed'),
    ).toBe('true')
    // Picking connects nothing: the app still asks after Connect
    expect(mock.scan).not.toHaveBeenCalled()
    await click('Connect')
    expect(mock.scan).toHaveBeenCalledWith('laughtale')
    // Once added, the next form waits for a new read: no name of the last one
    mock.add.mockResolvedValue({ kind: 'ok', value: 'laughtale' })
    await click('Add it')
    mock.hosts.mockReturnValueOnce(new Promise(() => {}))
    await click('Add a machine')
    expect(screen.queryByRole('button', { name: 'laughtale' })).toBeNull()
  })

  it('leaves the suggestions out when there are none or they fail', async () => {
    mock.hosts.mockResolvedValue({
      kind: 'refused',
      code: 'failed',
      message: '',
    })
    render(<MachinesSection />)
    await screen.findByText('Pi')
    await click('Add a machine')
    await waitFor(() => expect(mock.hosts).toHaveBeenCalled())
    expect(screen.queryByText('From your ~/.ssh/config:')).toBeNull()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('drops a reply that comes after the form closed', async () => {
    let done: (r: Read<string[]>) => void = () => {}
    mock.hosts.mockReturnValueOnce(new Promise((r) => (done = r)))
    render(<MachinesSection />)
    await screen.findByText('Pi')
    await click('Add a machine')
    await click('Cancel')
    await act(async () => done({ kind: 'ok', value: ['late'] }))
    mock.hosts.mockReturnValueOnce(new Promise(() => {}))
    await click('Add a machine')
    expect(screen.queryByRole('button', { name: 'late' })).toBeNull()
  })

  it('refuses an alias the CLI would, before anything runs', async () => {
    render(<MachinesSection />)
    await startAdd('-oProxyCommand=x')
    await click('Connect')
    expect(mock.scan).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toContain('Not an alias')
    // Enter connects too; cancel closes the form
    fireEvent.keyDown(screen.getByLabelText('SSH alias or host name'), {
      key: 'Escape',
    })
    await click('Cancel')
    expect(screen.queryByLabelText('SSH alias or host name')).toBeNull()
  })

  it('adds a machine: connect, check, questions, add', async () => {
    mock.scan.mockResolvedValue(checked({ version: '2.40.0' }))
    mock.add.mockResolvedValue({ kind: 'ok', value: 'Kitchen' })
    render(<MachinesSection />)
    await startAdd(' pi ')
    // Safari's Enter that confirms an IME word (keyCode 229) does not connect
    await act(async () => {
      fireEvent.keyDown(screen.getByLabelText('SSH alias or host name'), {
        key: 'Enter',
        keyCode: 229,
      })
    })
    expect(mock.scan).not.toHaveBeenCalled()
    await act(async () => {
      fireEvent.keyDown(screen.getByLabelText('SSH alias or host name'), {
        key: 'Enter',
      })
    })
    expect(mock.scan).toHaveBeenCalledWith('pi')
    expect(screen.getByText('Checked pi.')).toBeTruthy()
    expect(screen.getByText('Termote 2.40.0 runs there.')).toBeTruthy()
    expect(screen.getByText('Install Termote?')).toBeTruthy()
    fireEvent.change(screen.getByLabelText('Name in the sidebar (optional)'), {
      target: { value: ' Kitchen ' },
    })
    await click('Add it')
    expect(mock.add).toHaveBeenCalledWith('Kitchen')
    expect(mock.changed).toHaveBeenCalled()
    expect(screen.getByRole('status').textContent).toBe(
      'Kitchen added: it shows in the sidebar.',
    )
    expect(screen.getByRole('button', { name: 'Add a machine' })).toBeTruthy()
  })

  it('a check without Termote nor questions, a name too long, a no', async () => {
    mock.scan.mockResolvedValue(checked({ questions: [] }))
    render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    expect(screen.getByText('Termote is not on that machine yet.')).toBeTruthy()
    fireEvent.change(screen.getByLabelText('Name in the sidebar (optional)'), {
      target: { value: 'é'.repeat(40) },
    })
    await click('Add it')
    expect(mock.add).not.toHaveBeenCalled()
    expect(screen.getByRole('alert').textContent).toContain('1 to 64')
    fireEvent.change(screen.getByLabelText('Name in the sidebar (optional)'), {
      target: { value: '' },
    })
    mock.add.mockResolvedValueOnce({ kind: 'cancelled' })
    await click('Add it')
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByText('Checked pi.')).toBeTruthy()
    mock.add.mockResolvedValueOnce({ kind: 'failed', message: 'boom' })
    await click('Add it')
    expect(screen.getByRole('alert').textContent).toBe('It did not work: boom')
  })

  it('a no in the connect dialog stays on the form; a refusal shows', async () => {
    mock.scan.mockResolvedValueOnce({ kind: 'cancelled' })
    render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    expect(screen.getByLabelText('SSH alias or host name')).toBeTruthy()
    mock.scan.mockResolvedValueOnce({
      kind: 'refused',
      code: 'no_host_key',
      message: '',
    })
    await click('Connect')
    expect(screen.getByRole('alert').textContent).toBe(
      'The machine offered no host key.',
    )
    mock.scan.mockResolvedValueOnce({
      kind: 'refused',
      code: 'cli_refused',
      message: 'ssh: no such host',
    })
    await click('Connect')
    expect(screen.getByRole('alert').textContent).toBe(
      'It did not work: ssh: no such host',
    )
    mock.scan.mockResolvedValueOnce({ kind: 'failed' })
    await click('Connect')
    expect(screen.getByRole('alert').textContent).toBe('It did not work.')
  })

  it('cancels the add: the app forgets it', async () => {
    mock.scan.mockResolvedValue(checked())
    mock.check.mockResolvedValue({ kind: 'cancelled' })
    render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    await click('Cancel')
    expect(mock.check).toHaveBeenCalledWith(true)
    expect(screen.queryByText('Checked pi.')).toBeNull()
  })

  it('goes on with an add left halfway, or cancels it', async () => {
    mock.list.mockResolvedValue(listing({ adding: 'pi' }))
    mock.check.mockResolvedValueOnce(checked())
    render(<MachinesSection />)
    expect(
      await screen.findByText(
        'Adding pi was left halfway: go on from its check, or cancel it.',
      ),
    ).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Add a machine' })).toBeNull()
    await click('Go on')
    expect(mock.check).toHaveBeenCalledWith(undefined)
    expect(screen.getByText('Checked pi.')).toBeTruthy()
    await click('Cancel')
    mock.list.mockResolvedValue(listing())
    expect(mock.check).toHaveBeenLastCalledWith(true)
  })

  it('guides a machine that takes only a password', async () => {
    mock.scan.mockResolvedValue(
      checked({ login: false, questions: [], message: 'Permission denied' }),
    )
    mock.key.mockResolvedValueOnce(key({ found: false }))
    render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    expect(screen.getByText(/The app never types an SSH password/)).toBeTruthy()
    expect(screen.getByText('Permission denied')).toBeTruthy()
    expect(screen.queryByText('Add it')).toBeNull()
    await click('Show my public key')
    expect(mock.key).toHaveBeenLastCalledWith(false)
    expect(screen.getByText(/You have no SSH key yet/)).toBeTruthy()
    // A no in the app's dialog keeps the offer
    mock.key.mockResolvedValueOnce({ kind: 'cancelled' })
    await click('Make a key')
    expect(mock.key).toHaveBeenLastCalledWith(true)
    expect(screen.getByRole('button', { name: 'Make a key' })).toBeTruthy()
    mock.key.mockResolvedValueOnce(key({ created: true }))
    await click('Make a key')
    expect(
      screen.getByText('Key made: /home/u/.ssh/id_ed25519.pub'),
    ).toBeTruthy()
    expect(screen.getAllByText('ssh-ed25519 AAAAC3Nz u@host')).toHaveLength(1)
    expect(screen.getByText(/echo 'ssh-ed25519 AAAAC3Nz u@host'/)).toBeTruthy()
    expect(screen.getByText(/administrators_authorized_keys/)).toBeTruthy()
    await click('Copy the key')
    expect(mock.copy).toHaveBeenCalledWith('ssh-ed25519 AAAAC3Nz u@host')
    // Still no login, then the key is there
    mock.check.mockResolvedValueOnce(checked({ login: false, questions: [] }))
    await click('Try again')
    expect(screen.getByText(/The app never types/)).toBeTruthy()
    mock.check.mockResolvedValueOnce(checked())
    await click('Try again')
    expect(screen.getByRole('button', { name: 'Add it' })).toBeTruthy()
  })

  it('a key with a character a shell reads is added by hand', async () => {
    mock.scan.mockResolvedValue(checked({ login: false, questions: [] }))
    mock.key.mockResolvedValue(key({ key: "ssh-ed25519 AAAA it's" }))
    render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    await click('Show my public key')
    expect(screen.queryByText(/echo '/)).toBeNull()
    expect(screen.getByText(/as one line at the end/)).toBeTruthy()
    mock.check.mockResolvedValueOnce({
      kind: 'refused',
      code: 'no_pending',
      message: '',
    })
    await click('Try again')
    expect(screen.getByRole('alert').textContent).toContain('start again')
  })

  it('a reply after the section closed changes nothing', async () => {
    let done: (r: Change<MachineCheck>) => void = () => {}
    mock.scan.mockReturnValue(new Promise((r) => (done = r)))
    let left: (r: Change<MachineCheck>) => void = () => {}
    mock.check.mockReturnValue(new Promise((r) => (left = r)))
    const { unmount } = render(<MachinesSection />)
    await startAdd()
    await click('Connect')
    expect(screen.getByRole('button', { name: 'Working…' })).toBeTruthy()
    unmount()
    await act(async () => done(checked()))
    // A list read after close is dropped too
    let listed: (r: Read<MachineListing>) => void = () => {}
    mock.list.mockReturnValue(new Promise((r) => (listed = r)))
    const second = render(<MachinesSection />)
    second.unmount()
    await act(async () => listed(listing()))
    // And a cancel answered after close
    mock.list.mockResolvedValue(listing({ adding: 'pi' }))
    const third = render(<MachinesSection />)
    await screen.findByText('Go on')
    mock.check.mockReturnValueOnce(new Promise((r) => (left = r)))
    await click('Cancel')
    third.unmount()
    await act(async () => left({ kind: 'cancelled' }))
    await waitFor(() => expect(mock.check).toHaveBeenCalledWith(true))
  })
})
