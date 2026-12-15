import { useCallback, useEffect, useState } from 'react'
import { useT } from '../i18n/i18n-context'
import { serverErrorText } from '../utils/server-error'
import {
  type AlertWebhookInput,
  type AlertWebhookView,
  getAlertWebhook,
  RequestError,
  removeAlertWebhook,
  saveAlertWebhook,
  testAlertWebhook,
} from './use-mux-api'

export type AlertWebhookTest = 'sending' | 'sent' | { error: string } | null

export interface AlertWebhookState {
  // null while loading
  view: AlertWebhookView | null
  // The server has no destination to offer (alerts_unavailable, view_only)
  unavailable: boolean
  busy: boolean
  error: string | null
  testResult: AlertWebhookTest
  save: (input: AlertWebhookInput) => Promise<boolean>
  remove: () => Promise<boolean>
  test: () => Promise<void>
}

// The server's alert destination: read once when shown, then kept from the
// answers of save and remove. A refusal is a sentence (errors.<code>).
export function useAlertWebhook(): AlertWebhookState {
  const { t } = useT()
  const [view, setView] = useState<AlertWebhookView | null>(null)
  const [unavailable, setUnavailable] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [testResult, setTestResult] = useState<AlertWebhookTest>(null)

  const text = useCallback(
    (err: unknown) =>
      err instanceof RequestError
        ? serverErrorText(err, t)
        : t('errors.unknown'),
    [t],
  )

  useEffect(() => {
    let live = true
    getAlertWebhook()
      .then((v) => live && setView(v))
      .catch((err) => {
        if (!live) return
        // Any refusal of the read hides the section: an older server has
        // no route, a view-only client may not see it.
        setUnavailable(true)
        if (!(err instanceof RequestError)) setError(text(err))
      })
    return () => {
      live = false
    }
  }, [text])

  const save = useCallback(
    async (input: AlertWebhookInput) => {
      setBusy(true)
      setError(null)
      try {
        const next = await saveAlertWebhook(input)
        setView(next)
        // A test result was for the destination as it was.
        setTestResult(null)
        return true
      } catch (err) {
        setError(text(err))
        return false
      } finally {
        setBusy(false)
      }
    },
    [text],
  )

  const remove = useCallback(async () => {
    setBusy(true)
    setError(null)
    try {
      await removeAlertWebhook()
      setTestResult(null)
      // Removed even when reading it again fails
      const fresh = await getAlertWebhook().catch(() => null)
      setView(
        (v) =>
          fresh ??
          (v && {
            ...v,
            configured: false,
            preset: undefined,
            target: undefined,
          }),
      )
      return true
    } catch (err) {
      setError(text(err))
      return false
    } finally {
      setBusy(false)
    }
  }, [text])

  const test = useCallback(async () => {
    setTestResult('sending')
    try {
      await testAlertWebhook()
      setTestResult('sent')
    } catch (err) {
      setTestResult({ error: text(err) })
    }
    // The last result changed on the server.
    getAlertWebhook()
      .then(setView)
      .catch(() => {})
  }, [text])

  return { view, unavailable, busy, error, testResult, save, remove, test }
}
