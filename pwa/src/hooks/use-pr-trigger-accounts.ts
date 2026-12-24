import { useEffect, useRef, useState } from 'react'
import {
  fetchPRTriggerAccounts,
  type PRTriggerLook,
  type PRTriggerLookAccounts,
} from './use-mux-api'

// What was read, for the look with this key only
interface Read {
  key: string
  accounts?: PRTriggerLookAccounts
  error?: unknown
}

export interface PRTriggerAccounts {
  // The accounts the look's logins name, in their order (id 0: GitHub has no
  // such account); none before they are read
  accounts?: PRTriggerLookAccounts
  // Why they could not be read
  error?: unknown
  reading: boolean
  // Reads them now
  check: () => void
}

const keyOf = (look: PRTriggerLook) =>
  JSON.stringify([
    look.workspace,
    look.trigger,
    look.logins.map((l) => l.toLowerCase()),
    look.reviewers.map((l) => l.toLowerCase()),
  ])

// The GitHub accounts a trigger's logins name on its repository's host, read
// when check is called and never by themselves: each login costs a call of
// the user's gh. What was read holds for that repository and those logins
// only. known: those the first look is known to name (a saved trigger's).
export function usePRTriggerAccounts(
  look: PRTriggerLook,
  known?: PRTriggerLookAccounts,
): PRTriggerAccounts {
  const key = keyOf(look)
  const [read, setRead] = useState<Read | null>(
    known ? { key, accounts: known } : null,
  )
  // The latest check only lands, and none after the form is gone
  const seq = useRef(0)
  useEffect(
    () => () => {
      seq.current++
    },
    [],
  )
  const check = () => {
    const id = ++seq.current
    const land = (r: Omit<Read, 'key'>) => {
      if (id === seq.current) setRead({ key, ...r })
    }
    setRead({ key })
    fetchPRTriggerAccounts(look).then(
      (accounts) => land({ accounts }),
      (error: unknown) => land({ error }),
    )
  }
  const mine = read?.key === key ? read : null
  return {
    accounts: mine?.accounts,
    error: mine?.error,
    reading: !!mine && !mine.accounts && !mine.error,
    check,
  }
}
