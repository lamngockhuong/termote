import { useState } from 'react'
import { LANGUAGES } from '../i18n'
import { loadLocale } from '../i18n/catalogs'
import { useT, useWantedLocale } from '../i18n/i18n-context'
import { Banner } from './ui/banner'
import { Button } from './ui/button'

// Says that the language picked could not be loaded and the app is in English
// meanwhile, often for want of a network, with a button that asks for it
// again. hidden: another banner speaks for it.
export function CatalogNotice({ hidden = false }: { hidden?: boolean }) {
  const { t } = useT()
  const { wanted, status } = useWantedLocale()
  const [trying, setTrying] = useState(false)
  const retry = async () => {
    setTrying(true)
    await loadLocale(wanted)
    setTrying(false)
  }
  return (
    // Mounted before the banner, so the news is announced
    <div role="status" className="shrink-0">
      {status === 'missing' && !hidden && (
        <Banner
          live={false}
          variant="warning"
          action={
            <Button size="sm" disabled={trying} onClick={retry}>
              {t(trying ? 'shell.catalog.retrying' : 'shell.catalog.retry')}
            </Button>
          }
        >
          {t('shell.catalog.missing', { language: LANGUAGES[wanted].name })}
        </Banner>
      )}
    </div>
  )
}
