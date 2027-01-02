import {
  AppWindow,
  ArrowUpCircle,
  Command,
  Info,
  LifeBuoy,
  Link,
  LogOut,
  Maximize,
  Minimize,
  MoreHorizontal,
  RotateCcw,
  Settings,
} from 'lucide-react'
import { useState } from 'react'
import { logout } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { signedOut } from '../utils/files-persist'
import { confirmLeave, leavingLoses } from '../utils/leave-guard'
import type { OpenWindowEvent } from '../utils/open-window'
import { Menu, MenuGroup, MenuItem, MenuSeparator } from './ui/menu'

interface FontSizeControls {
  value: number
  onDecrease: () => void
  onIncrease: () => void
}

interface FullscreenControls {
  active: boolean
  onToggle: () => void
  // Its key as shown, if it has one
  key?: string
}

interface Props {
  onOpenAbout: () => void
  onOpenHelp: () => void
  onOpenSettings: () => void
  // Font size in the menu (mobile: the header has no room for the buttons)
  fontSize?: FontSizeControls
  // Copies a link to the session on screen
  onCopyLink?: () => void
  // Opens it in a window of its own (desktop; Shift: a popup)
  onOpenWindow?: (e: OpenWindowEvent) => void
  // Ends the session (only when the server has sign-in on), keeping what
  // this device stores; onLogoutClear removes that too (a shared computer)
  onLogout?: () => void
  onLogoutClear?: () => void
  // A newer release than the server runs: a dot on the trigger and an item
  // that calls onOpenUpdates (Settings at Updates)
  updateVersion?: string | null
  onOpenUpdates?: () => void
  // Desktop, where the header has no button for them: the command palette
  // (its key as shown, if it has one) and fullscreen (where the browser can)
  onOpenPalette?: () => void
  paletteKey?: string
  fullscreen?: FullscreenControls
  // Names the trigger for the tour (data-tour)
  tourAnchor?: string
  // The phone layout, where the guide has the touch gestures: the help item
  // names them
  gestures?: boolean
}

// Each step runs whatever the one before did: a browser that refuses the
// service worker or cache API still signs out.
async function clearCacheAndReload() {
  // Signs out as Log out and clear this device does: the drafts, tabs, tab
  // list and hidden workspaces kept on this device go too.
  signedOut(true)
  if ('serviceWorker' in navigator) {
    await navigator.serviceWorker
      .getRegistrations()
      .then((registrations) =>
        Promise.all(registrations.map((r) => r.unregister())),
      )
      .catch(() => undefined)
  }
  if ('caches' in window) {
    await caches
      .keys()
      .then((names) => Promise.all(names.map((name) => caches.delete(name))))
      .catch(() => undefined)
  }
  // End the session on the server: the cookie is HttpOnly, so the page
  // cannot clear it itself. Without sign-in there is none to end.
  await logout().catch(() => false)
  window.location.reload()
}

// The header's overflow menu: the palette and fullscreen (desktop), font
// size (mobile) and the dialogs. The theme is in Settings and the palette.
export function SettingsMenu({
  onOpenAbout,
  onOpenHelp,
  onOpenSettings,
  fontSize,
  onCopyLink,
  onOpenWindow,
  onLogout,
  onLogoutClear,
  updateVersion,
  onOpenUpdates,
  onOpenPalette,
  paletteKey,
  fullscreen,
  tourAnchor,
  gestures = false,
}: Props) {
  const { t } = useT()
  const update = updateVersion && onOpenUpdates
  const [clearing, setClearing] = useState(false)

  const handleClearCache = async () => {
    // Before anything goes: the drafts kept on this device go too
    if (leavingLoses('clear') && !(await confirmLeave('clear'))) return
    setClearing(true)
    await clearCacheAndReload()
  }

  return (
    <Menu
      tourAnchor={tourAnchor}
      label={
        update
          ? t('shell.menu.moreUpdate', { version: updateVersion })
          : t('shell.menu.more')
      }
      trigger={
        <span className="relative inline-flex">
          <MoreHorizontal size={20} aria-hidden="true" />
          {update && (
            <span
              aria-hidden="true"
              className="absolute -right-0.5 -top-0.5 size-2 rounded-full bg-accent"
            />
          )}
        </span>
      }
    >
      {update && (
        <>
          <MenuItem
            icon={<ArrowUpCircle size={17} className="text-accent" />}
            onSelect={onOpenUpdates}
          >
            {t('shell.menu.update', { version: updateVersion })}
          </MenuItem>
          <MenuSeparator />
        </>
      )}
      {(onOpenPalette || fullscreen) && (
        <>
          {onOpenPalette && (
            <MenuItem
              icon={<Command size={17} />}
              onSelect={onOpenPalette}
              shortcut={paletteKey ? { label: paletteKey } : undefined}
            >
              {t('common.commandPalette')}
            </MenuItem>
          )}
          {fullscreen && (
            <MenuItem
              icon={
                fullscreen.active ? (
                  <Minimize size={17} />
                ) : (
                  <Maximize size={17} />
                )
              }
              onSelect={fullscreen.onToggle}
              shortcut={fullscreen.key ? { label: fullscreen.key } : undefined}
            >
              {fullscreen.active
                ? t('shell.header.exitFullscreen')
                : t('shell.header.enterFullscreen')}
            </MenuItem>
          )}
          <MenuSeparator />
        </>
      )}
      {fontSize && (
        <>
          <MenuGroup label={t('shell.menu.fontSize', { n: fontSize.value })}>
            <MenuItem
              icon={<span className="inline-block w-5 text-center">A−</span>}
              onSelect={fontSize.onDecrease}
              keepOpen
            >
              {t('shell.header.fontSmaller')}
            </MenuItem>
            <MenuItem
              icon={<span className="inline-block w-5 text-center">A+</span>}
              onSelect={fontSize.onIncrease}
              keepOpen
            >
              {t('shell.header.fontLarger')}
            </MenuItem>
          </MenuGroup>
          <MenuSeparator />
        </>
      )}
      <MenuItem icon={<Settings size={17} />} onSelect={onOpenSettings}>
        {t('common.settings')}
      </MenuItem>
      <MenuItem icon={<LifeBuoy size={17} />} onSelect={onOpenHelp}>
        {t(gestures ? 'shell.menu.helpGestures' : 'shell.menu.help')}
      </MenuItem>
      <MenuItem icon={<Info size={17} />} onSelect={onOpenAbout}>
        {t('shell.menu.about')}
      </MenuItem>
      {onCopyLink && (
        <MenuItem icon={<Link size={17} />} onSelect={onCopyLink}>
          {t('shell.menu.copyLink')}
        </MenuItem>
      )}
      {onOpenWindow && (
        <MenuItem
          icon={<AppWindow size={17} />}
          onSelect={onOpenWindow}
          title={t('shell.menu.popupHint')}
        >
          {t('shell.menu.newWindow')}
        </MenuItem>
      )}
      {onLogout && (
        <MenuItem icon={<LogOut size={17} />} onSelect={onLogout}>
          {t('shell.menu.logout')}
        </MenuItem>
      )}
      {onLogoutClear && (
        <MenuItem
          icon={<LogOut size={17} />}
          onSelect={onLogoutClear}
          title={t('shell.menu.logoutClearHint')}
        >
          {t('shell.menu.logoutClear')}
        </MenuItem>
      )}
      <MenuSeparator />
      <MenuItem
        icon={<RotateCcw size={17} />}
        onSelect={handleClearCache}
        disabled={clearing}
        keepOpen
        danger
      >
        {clearing ? t('shell.menu.clearing') : t('shell.menu.clearCache')}
      </MenuItem>
    </Menu>
  )
}
