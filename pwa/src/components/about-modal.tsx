import { ArrowUpRight, ChevronRight } from 'lucide-react'
import { type ReactNode, useId, useRef } from 'react'
import { useT } from '../i18n/i18n-context'
import type { MessageKey } from '../i18n/messages/en'
import { APP_INFO } from '../utils/app-info'
import { BrandMark } from './brand-mark'
import { BuyMeACoffeeIcon, GithubSponsorsIcon, MomoIcon } from './sponsor-icons'
import { FOCUS_RING } from './ui/button'
import { Sheet } from './ui/sheet'

interface Props {
  isOpen: boolean
  onClose: () => void
  // Opens Settings at its About group; without it the row is not shown
  onCheckUpdates?: () => void
  // A newer release than the server runs, named on that row
  updateVersion?: string | null
  // Seven taps on the version within 3 s: the hidden UI debug mode. Left
  // out where the device may not send its measurements.
  onVersionTaps?: () => void
}

// How many taps, and within how long, turn the hidden mode on
export const VERSION_TAPS = 7
export const VERSION_TAPS_MS = 3000

// The frame of a Settings group, so About reads as the same family of lists:
// full width in Terminal, a card in Neutral and Native. overflow-hidden keeps
// a hovered row inside the rounded corners.
const LIST =
  'm-0 list-none overflow-hidden divide-y divide-border border-y border-border p-0 ui-terminal:-mx-4 ui-native:rounded-panel ui-native:border-0 ui-neutral:rounded-panel ui-neutral:border'

// Type and Native fill of a Settings row (SettingRow)
const ROW = `flex w-full min-h-10 items-center justify-between gap-3 px-4 py-2 text-left text-[15px] text-fg hover:bg-surface-raised ui-terminal:font-label ui-terminal:text-[13px] ui-native:bg-surface-raised ui-native:hover:bg-surface pointer-coarse:min-h-touch ${FOCUS_RING} focus-visible:-outline-offset-2`

// The ↗ only shows it to sighted users
function NewTab() {
  const { t } = useT()
  return <span className="sr-only"> {t('settings.newTab')}</span>
}

// The star link first: it is how people who find Termote useful help
// others find it.
const LINKS: { label: MessageKey; href: string }[] = [
  { label: 'settings.star.link', href: APP_INFO.repository },
  { label: 'settings.about.docs', href: APP_INFO.links.docs },
  { label: 'settings.about.changelog', href: APP_INFO.links.changelog },
  { label: 'settings.about.issue', href: APP_INFO.links.issues },
]

const OTHER_APPS: {
  app: { name: string; url: string }
  description: MessageKey
}[] = [
  {
    app: APP_INFO.otherApps.aiTeamKit,
    description: 'settings.about.apps.aiTeamKit',
  },
  {
    app: APP_INFO.otherApps.githubFlex,
    description: 'settings.about.apps.githubFlex',
  },
  {
    app: APP_INFO.otherApps.specpin,
    description: 'settings.about.apps.specpin',
  },
  {
    app: APP_INFO.otherApps.tabRest,
    description: 'settings.about.apps.tabRest',
  },
]

const GROUP_TITLE =
  'm-0 mb-2 px-1 font-label text-[11px] font-semibold uppercase tracking-wider text-fg-subtle'

// Brand colours of the sponsor services as a light tint; the text stays
// readable on it in both themes.
const SPONSOR_LINK = `flex h-10 min-w-0 items-center justify-center gap-1.5 rounded-control px-2 text-sm transition-colors pointer-coarse:h-touch ${FOCUS_RING}`

function ExternalLink({
  href,
  description,
  children,
}: {
  href: string
  description?: string
  children: ReactNode
}) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={ROW}>
      <span>
        {children}
        {description && (
          <span className="mt-0.5 block font-sans text-[13px] text-fg-muted">
            {description}
          </span>
        )}
        <NewTab />
      </span>
      <ArrowUpRight
        size={16}
        aria-hidden="true"
        className="shrink-0 text-fg-subtle"
      />
    </a>
  )
}

export function AboutModal({
  isOpen,
  onClose,
  onCheckUpdates,
  updateVersion,
  onVersionTaps,
}: Props) {
  const { t } = useT()
  const appsId = useId()
  const supportId = useId()
  const taps = useRef<number[]>([])
  const tapVersion = () => {
    const now = Date.now()
    taps.current = [
      ...taps.current.filter((at) => now - at < VERSION_TAPS_MS),
      now,
    ]
    if (taps.current.length >= VERSION_TAPS) {
      taps.current = []
      onVersionTaps?.()
    }
  }
  return (
    <Sheet
      isOpen={isOpen}
      onClose={onClose}
      title={t('settings.about.title', { name: APP_INFO.displayName })}
    >
      <div className="flex flex-col gap-5 p-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <div className="flex flex-col items-center gap-1 pt-2 text-center">
          <BrandMark className="mb-1 size-12 text-fg" blink="idle" />
          <p className="m-0 text-xl font-semibold text-fg ui-terminal:font-label">
            {APP_INFO.displayName}
          </p>
          <p
            className="m-0 font-label text-xs text-fg-subtle"
            // A hidden way in: no role, no focus, nothing that shows it
            onClick={onVersionTaps ? tapVersion : undefined}
          >
            v{APP_INFO.version} · {APP_INFO.license}
          </p>
          <p className="m-0 mt-2 max-w-xs text-sm text-fg-muted">
            {t('settings.about.description')}
          </p>
        </div>

        <ul className={LIST}>
          <li>
            <a
              href={APP_INFO.author.url}
              target="_blank"
              rel="noopener noreferrer"
              className={ROW}
            >
              <span className="text-fg-muted">
                {t('settings.about.author')}
              </span>
              <span className="flex min-w-0 items-center gap-1 text-accent">
                <span className="truncate">
                  {APP_INFO.author.name}
                  <NewTab />
                </span>
                <ArrowUpRight
                  size={16}
                  aria-hidden="true"
                  className="shrink-0"
                />
              </span>
            </a>
          </li>
          {onCheckUpdates && (
            <li>
              <button type="button" onClick={onCheckUpdates} className={ROW}>
                {t('settings.updates.check')}
                <span className="flex min-w-0 items-center gap-1">
                  {updateVersion && (
                    <span className="truncate text-[13px] text-accent">
                      {t('settings.about.available', {
                        version: updateVersion,
                      })}
                    </span>
                  )}
                  <ChevronRight
                    size={16}
                    aria-hidden="true"
                    className="shrink-0 text-fg-subtle"
                  />
                </span>
              </button>
            </li>
          )}
        </ul>

        <ul className={LIST}>
          {LINKS.map((link) => (
            <li key={link.label}>
              <ExternalLink href={link.href}>{t(link.label)}</ExternalLink>
            </li>
          ))}
        </ul>

        {/* Above the other apps, whose list would push it out of sight */}
        <section aria-labelledby={supportId}>
          <h3
            id={supportId}
            className={`${GROUP_TITLE} flex items-center gap-1.5`}
          >
            <GithubSponsorsIcon size={12} className="text-danger" />
            {t('settings.about.support')}
          </h3>
          <div className="grid grid-cols-3 gap-2">
            <a
              href={APP_INFO.sponsor.momo}
              target="_blank"
              rel="noopener noreferrer"
              className={`${SPONSOR_LINK} bg-[#A50064]/[0.07] text-[#A50064] hover:bg-[#A50064]/15 dark:bg-[#A50064]/15 dark:text-[#d64b9a] dark:hover:bg-[#A50064]/25`}
              // i18n-ignore: a service's name
              title="MoMo"
            >
              <MomoIcon size={16} /> MoMo
              <NewTab />
            </a>
            <a
              href={APP_INFO.sponsor.github}
              target="_blank"
              rel="noopener noreferrer"
              className={`${SPONSOR_LINK} bg-[#db61a2]/[0.07] text-[#b02f77] hover:bg-[#db61a2]/15 dark:bg-[#db61a2]/15 dark:text-[#ea8fbe] dark:hover:bg-[#db61a2]/25`}
              // i18n-ignore: a service's name
              title="GitHub Sponsors"
            >
              <GithubSponsorsIcon size={16} /> {t('settings.about.sponsor')}
              <NewTab />
            </a>
            <a
              href={APP_INFO.sponsor.buyMeACoffee}
              target="_blank"
              rel="noopener noreferrer"
              className={`${SPONSOR_LINK} bg-[#FFDD00]/15 text-[#7a6500] hover:bg-[#FFDD00]/25 dark:bg-[#FFDD00]/10 dark:text-[#FFDD00] dark:hover:bg-[#FFDD00]/20`}
              // i18n-ignore: a service's name
              title="Buy Me a Coffee"
            >
              <BuyMeACoffeeIcon size={16} /> {t('settings.about.coffee')}
              <NewTab />
            </a>
          </div>
        </section>

        <section aria-labelledby={appsId}>
          <h3 id={appsId} className={GROUP_TITLE}>
            {t('settings.about.apps')}
          </h3>
          <ul className={LIST}>
            {OTHER_APPS.map(({ app, description }) => (
              <li key={app.url}>
                <ExternalLink href={app.url} description={t(description)}>
                  {app.name}
                </ExternalLink>
              </li>
            ))}
            <li>
              <ExternalLink href={APP_INFO.links.otherApps}>
                {t('settings.about.apps.all')}
              </ExternalLink>
            </li>
          </ul>
        </section>
      </div>
    </Sheet>
  )
}
