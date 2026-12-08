import type { InstallKind } from '../hooks/use-mux-api'
import type { MessageKey } from '../i18n/messages/en'

// How to update each kind of install. The container's image comes from the
// host's Termote, so it is updated there and the container made again. A
// checkout's commands differ by OS (make, termote.sh or termote.ps1): it
// gets a hint and the release notes only. An unknown install (a binary copied
// by hand) cannot update itself: it gets the installer's lines, which lay out
// an install `termote update` takes from then on; the page does not know the
// host's OS, so both are named, and neither runs from here.
// A kind this page does not know (a newer server) reads as unknown.
export const UPDATE_HOW: Record<
  InstallKind,
  {
    where: MessageKey
    command?: string
    reinstall?: { label: MessageKey; text: string }[]
  }
> = {
  release: {
    where: 'settings.updates.howRelease',
    command: 'termote update',
  },
  homebrew: {
    where: 'settings.updates.howRelease',
    command: 'brew upgrade termote && termote restart',
  },
  container: {
    where: 'settings.updates.howContainer',
    command: 'termote update && termote container up',
  },
  checkout: {
    where: 'settings.updates.howCheckout',
  },
  unknown: {
    where: 'settings.updates.howUnknown',
    reinstall: [
      {
        label: 'settings.updates.reinstallUnix',
        text: 'curl -fsSL https://termote.ohnice.app/install.sh | sh',
      },
      {
        label: 'settings.updates.reinstallWindows',
        text: 'irm https://termote.ohnice.app/install.ps1 | iex',
      },
    ],
  },
}
