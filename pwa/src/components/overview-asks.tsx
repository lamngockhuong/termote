import {
  ChevronDown,
  ChevronUp,
  EyeOff,
  MessageCircleQuestion,
} from 'lucide-react'
import {
  type FormEvent,
  type KeyboardEvent,
  useEffect,
  useId,
  useRef,
  useState,
} from 'react'
import { openLink } from '../hooks/use-agent-notifications'
import { answerQuestion, dismissQuestion } from '../hooks/use-jobs'
import { type Ask, RequestError } from '../hooks/use-mux-api'
import { useT } from '../i18n/i18n-context'
import { OVERVIEW_PLAN_HASH } from '../utils/deep-link'
import { errorKey, serverErrorText } from '../utils/server-error'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { statusAge } from './agent-card'
import { ReviewAskFiles } from './review-ask-files'
import { Button, FOCUS_RING } from './ui/button'

interface Props {
  // Every ask read, answered ones too: only the open ones show
  asks: Ask[]
  // View-only: how many wait, and their ids, never what they ask
  readOnly: boolean
  // This browser may answer a review (signed in): otherwise a review only
  // says so, its files still readable
  canReview?: boolean
  // The machine open in this page keeps no asks yet (an older Termote):
  // says to update it instead
  outdated?: boolean
  // Now on the server's clock (ms)
  now: number
  // Opens the details of the job an ask is about, by its id; absent when
  // that job cannot be opened here
  onOpenJob?: (jobId: string) => void
  // The job ids onOpenJob can open
  openableJobs?: ReadonlySet<string>
  // Opens the pane an ask was asked from, by its id; absent where that pane
  // is the one already open (a chat)
  onOpenPane?: (paneId: string) => void
  // The pane ids onOpenPane can open
  openablePanes?: ReadonlySet<string>
  // Shows only the oldest open ask, the others behind a toggle: a chat's
  // composer has little height to spare, and a second scrolled list above
  // it hides the conversation
  collapsible?: boolean
  // Offers to hide the cards for now, leaving the title and how many wait: a
  // phone's chat has no height for them while the user reads. A new ask
  // shows them again
  hideable?: boolean
  // More classes of its card: a chat's centered column
  className?: string
}

// The note an answer or a dismissal leaves; reviewPost: an approved draft
// review of a pull request trigger's job, which Termote posted on the pull
// request ('posted'; one it could not post is a refusal, review_not_posted)
interface Notice {
  text: string
  reviewPost?: string
}

// How long the note that an answer went out, or that a question was
// dismissed, stays (ms)
const NOTICE_MS = 8000

const FIELD =
  'w-full min-w-0 rounded-control border border-border bg-bg px-2.5 py-2 text-sm text-fg outline-none placeholder:text-fg-subtle focus:border-accent disabled:opacity-50'

// The questions orchestrator agents, and the agents of their jobs, asked
// the user (termote agents ask), above the Plan's columns. A full client
// answers one with a choice or with text, or dismisses it after a
// confirmation on its card; the server records it, then types it into the
// asker's input box, now or once that agent is at rest. A review asks for
// files of a job's worktree to be approved or sent back with a note. An
// answer on its way is listed below the questions until it got there; a
// view-only device only learns that some wait. What an agent wrote is shown as plain
// text: never markdown, never a link, its unsafe characters marked.
export function OverviewAsks({
  asks,
  readOnly,
  canReview = false,
  outdated = false,
  now,
  onOpenJob,
  openableJobs,
  collapsible = false,
  onOpenPane,
  openablePanes,
  hideable = false,
  className = '',
}: Props) {
  const { t } = useT()
  const titleId = useId()
  // What the last answer sent or dismissal says, kept a moment after its
  // ask is gone
  const [notice, setNotice] = useState<Notice | null>(null)
  const [expanded, setExpanded] = useState(false)
  // The open asks' ids when the user hid them
  const [hiddenIds, setHiddenIds] = useState<ReadonlySet<string> | null>(null)

  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(null), NOTICE_MS)
    return () => clearTimeout(timer)
  }, [notice])

  const open = asks.filter((a) => a.state === 'open')
  // Answered or dismissed here, not typed into the asker's box yet
  const onTheirWay = readOnly
    ? []
    : asks.filter(
        (a) =>
          a.state !== 'open' &&
          (a.delivery === 'pending' ||
            // A dismissal the agent never got needs nothing of the user
            (a.delivery === 'undeliverable' && a.state === 'answered')),
      )
  // Hidden while every open ask was there when the user hid them
  const hidden =
    hideable &&
    !readOnly &&
    hiddenIds !== null &&
    open.length > 0 &&
    open.every((a) => hiddenIds.has(a.id))
  const folds = collapsible && open.length > 1
  // Folds again once only one is left, so the next batch starts folded
  useEffect(() => {
    if (!folds) setExpanded(false)
  }, [folds])
  if (open.length === 0 && onTheirWay.length === 0 && !notice && !outdated)
    return null
  const shown = folds && !expanded ? open.slice(0, 1) : open

  return (
    <section
      aria-labelledby={titleId}
      className={`flex flex-col gap-2 rounded-panel border border-danger/40 bg-surface p-3 ui-terminal:bg-bg ${className}`}
    >
      {/* The toggle sits by the title, which stays at the top of a scrolled
          chat box, so folding again never needs a scroll to the end. It
          sticks over the box's top padding (ChatAsks' py-2), or the cards
          would show through that strip above it */}
      <div
        className={`flex items-center justify-between gap-2 ${folds && !hidden ? 'sticky -top-2 z-10 -my-2 bg-surface py-2 ui-terminal:bg-bg' : ''}`}
      >
        <h4
          id={titleId}
          className="m-0 flex items-center gap-1.5 text-[12px] font-semibold text-fg-muted"
        >
          <MessageCircleQuestion
            size={14}
            aria-hidden="true"
            className="text-danger"
          />
          {t('jobs.asks.title')}
          {(folds || hidden) && <span>· {open.length}</span>}
        </h4>
        <span className="flex-1" />
        {!readOnly && folds && !hidden && (
          <button
            type="button"
            aria-expanded={expanded}
            onClick={() => setExpanded((v) => !v)}
            className={`flex shrink-0 items-center gap-1 rounded-control text-[12px] text-accent hover:underline ${FOCUS_RING}`}
          >
            {expanded ? (
              <ChevronUp size={14} aria-hidden="true" />
            ) : (
              <ChevronDown size={14} aria-hidden="true" />
            )}
            {expanded
              ? t('jobs.asks.less')
              : t('jobs.asks.more', { count: open.length - 1 })}
          </button>
        )}
        {hideable && !readOnly && open.length > 0 && (
          <button
            type="button"
            aria-expanded={!hidden}
            onClick={() =>
              setHiddenIds(hidden ? null : new Set(open.map((a) => a.id)))
            }
            className={`flex shrink-0 items-center gap-1 rounded-control text-[12px] text-accent hover:underline ${FOCUS_RING}`}
          >
            {hidden ? (
              <ChevronDown size={14} aria-hidden="true" />
            ) : (
              <EyeOff size={14} aria-hidden="true" />
            )}
            {hidden
              ? t('jobs.asks.show', { count: open.length })
              : t('jobs.asks.hide')}
          </button>
        )}
      </div>
      {outdated && (
        <p className="m-0 text-[13px] text-fg-muted">
          {t('jobs.asks.outdated')}
        </p>
      )}
      {readOnly
        ? open.length > 0 && (
            <>
              <p className="m-0 text-[13px] text-fg-muted">
                {t('jobs.asks.viewOnly', { count: open.length })}
              </p>
              <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
                {open.map((a) => (
                  <li
                    key={a.id}
                    className="rounded-control border border-border px-2 py-0.5 font-term text-[12px] text-fg-muted"
                  >
                    {visibleUnsafe(a.id)}
                  </li>
                ))}
              </ul>
            </>
          )
        : open.length > 0 &&
          !hidden && (
            <ul className="m-0 flex list-none flex-col gap-2 p-0">
              {shown.map((a) => (
                <li key={a.id}>
                  <AskCard
                    ask={a}
                    now={now}
                    canReview={canReview}
                    onOpenJob={
                      a.job && !a.machine && openableJobs?.has(a.job)
                        ? onOpenJob
                        : undefined
                    }
                    onOpenPane={
                      a.live?.status === 'running' &&
                      a.live.paneId &&
                      openablePanes?.has(a.live.paneId)
                        ? onOpenPane
                        : undefined
                    }
                    onDone={(text, reviewPost) =>
                      setNotice({ text, reviewPost })
                    }
                  />
                </li>
              ))}
            </ul>
          )}
      {onTheirWay.length > 0 && (
        <ul
          aria-label={t('jobs.asks.delivery.title')}
          className="m-0 flex list-none flex-col gap-1 p-0 text-[12px] text-fg-muted"
        >
          {onTheirWay.map((a) => (
            <li key={a.id} data-testid="ask-delivery" className="break-words">
              <span className="font-term font-semibold text-fg">
                {visibleUnsafe(a.id)}
              </span>{' '}
              {a.delivery === 'undeliverable'
                ? t('jobs.asks.delivery.failed')
                : a.state === 'dismissed'
                  ? t('jobs.asks.delivery.dismissedPending')
                  : t('jobs.asks.delivery.pending')}
            </li>
          ))}
        </ul>
      )}
      {notice && (
        <p role="status" className="m-0 text-[12px] text-fg-muted">
          {notice.text}
        </p>
      )}
      {notice?.reviewPost === 'posted' && (
        <p role="status" className="m-0 text-[12px] text-success">
          {t('jobs.asks.review.posted')}
        </p>
      )}
    </section>
  )
}

interface CardProps {
  ask: Ask
  now: number
  canReview: boolean
  onOpenJob?: (jobId: string) => void
  onOpenPane?: (paneId: string) => void
  // What the answer or the dismissal done says
  // (reviewPost: an approved draft review, posted)
  onDone: (notice: string, reviewPost?: string) => void
}

function AskCard({
  ask,
  now,
  canReview,
  onOpenJob,
  onOpenPane,
  onDone,
}: CardProps) {
  const { t } = useT()
  const ids = useId()
  const [text, setText] = useState('')
  // A review's note, sent with Approve or Request changes
  const [note, setNote] = useState('')
  const [sending, setSending] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  // Bumped when the server says the review's files changed: the open one
  // is read again
  const [reload, setReload] = useState(0)
  // Asking on the card whether to dismiss it
  const [confirming, setConfirming] = useState(false)
  const dismissRef = useRef<HTMLButtonElement>(null)
  const cancelRef = useRef<HTMLButtonElement>(null)
  // Focus follows the confirmation: into it when it opens, back to the
  // button that opened it when it is cancelled
  const reopened = useRef(false)
  useEffect(() => {
    if (confirming) {
      cancelRef.current?.focus()
      reopened.current = true
    } else if (reopened.current) {
      reopened.current = false
      dismissRef.current?.focus()
    }
  }, [confirming])
  const id = visibleUnsafe(ask.id)
  const ref = ask.live?.ref ?? ask.agent?.ref
  const paneId = ask.live?.paneId
  const age = statusAge(ask.created, false, now, t)
  const gone = ask.live?.status === 'gone'
  const review = ask.kind === 'review'
  const choices = review ? [] : (ask.choices ?? [])
  const jobId = ask.job
  const jobTitle = ask.jobTitle ? visibleUnsafe(ask.jobTitle) : undefined

  const send = async (
    answer: { choice: number; text?: string } | { text: string },
  ) => {
    setSending(true)
    setProblem(null)
    try {
      const r = await answerQuestion(ask, answer)
      setText('')
      setNote('')
      onDone(
        !r.delivered
          ? t('jobs.asks.recorded')
          : r.queued
            ? t('jobs.asks.queued')
            : t('jobs.asks.sent'),
        r.reviewPost,
      )
    } catch (err) {
      if (err instanceof RequestError && err.code === 'review_not_posted') {
        // An approved draft the server could not post: the question stays
        // open to approve again
        setProblem(
          t('jobs.asks.review.notPosted', {
            reason: t(errorKey(err.reason ?? '')),
          }),
        )
        return
      }
      if (err instanceof RequestError && err.code === 'review_files_changed') {
        // Not what was read: read the open file again, and name the
        // changed ones
        setReload((n) => n + 1)
        const files = (err.files ?? []).map((f) => visibleUnsafe(f))
        setProblem(
          files.length > 0
            ? t('jobs.asks.review.changed', { files: files.join(', ') })
            : serverErrorText(err, t),
        )
        return
      }
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.asks.failed'),
      )
    } finally {
      setSending(false)
    }
  }
  const dismiss = async () => {
    setSending(true)
    setProblem(null)
    try {
      await dismissQuestion(ask)
      onDone(t('jobs.asks.dismissed', { id }))
    } catch (err) {
      setProblem(
        err instanceof RequestError
          ? serverErrorText(err, t)
          : t('jobs.asks.dismissFailed'),
      )
      setSending(false)
    }
  }
  const confirmKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && !sending) {
      e.preventDefault()
      e.stopPropagation()
      setConfirming(false)
    }
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!sending && !confirming && text.trim()) void send({ text })
  }

  return (
    <article
      aria-label={id}
      className="flex flex-col gap-2 rounded-panel border border-border bg-bg p-3 text-[13px]"
    >
      <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px] text-fg-muted">
        <span className="font-term font-semibold text-fg">{id}</span>
        {ref &&
          (onOpenPane && paneId ? (
            <button
              type="button"
              onClick={() => onOpenPane(paneId)}
              aria-label={t('jobs.card.openPane', { ref: visibleUnsafe(ref) })}
              className={`rounded-control text-left font-term text-accent hover:underline ${FOCUS_RING}`}
            >
              {t('jobs.asks.from', { ref: visibleUnsafe(ref) })}
            </button>
          ) : (
            <span className="font-term">
              {t('jobs.asks.from', { ref: visibleUnsafe(ref) })}
            </span>
          ))}
        {age && <span>{age}</span>}
        {jobId && ask.machine && (
          <button
            type="button"
            onClick={() => openLink(OVERVIEW_PLAN_HASH, ask.machine)}
            className={`min-w-0 break-words rounded-control text-left text-accent hover:underline ${FOCUS_RING}`}
          >
            {t('jobs.asks.aboutMachine', {
              job: visibleUnsafe(jobId),
              machine: visibleUnsafe(ask.machineLabel || ask.machine),
            })}
          </button>
        )}
        {jobId && !ask.machine && jobTitle && (
          <span className="min-w-0 break-words">
            {t('jobs.asks.about')}{' '}
            {onOpenJob ? (
              <button
                type="button"
                onClick={() => onOpenJob(jobId)}
                className={`rounded-control text-left text-accent hover:underline ${FOCUS_RING}`}
              >
                {jobTitle}
              </button>
            ) : (
              <span className="text-fg">{jobTitle}</span>
            )}
          </span>
        )}
        {/* Only the user's browser settles a review, a dismissal too */}
        {!confirming && (!review || canReview) && (
          <Button
            ref={dismissRef}
            size="sm"
            variant="onSurface"
            className="ml-auto"
            disabled={sending}
            aria-label={t('jobs.asks.dismissFor', { id })}
            onClick={() => {
              setProblem(null)
              setConfirming(true)
            }}
          >
            {t('jobs.asks.dismiss')}
          </Button>
        )}
      </div>
      <p className="m-0 whitespace-pre-wrap break-words text-fg">
        {visibleUnsafe(ask.text ?? '', true)}
      </p>
      {review && <ReviewAskFiles ask={ask} reload={reload} />}
      {confirming && (
        // Escape anywhere in it cancels
        <fieldset
          aria-label={t('jobs.asks.dismissFor', { id })}
          onKeyDown={confirmKey}
          className="m-0 flex min-w-0 flex-wrap items-center gap-2 rounded-control border border-danger/40 p-2"
        >
          <p className="m-0 min-w-0 flex-1 basis-48 text-[12px] text-fg">
            {gone
              ? t('jobs.asks.dismissConfirmGone', { id })
              : t('jobs.asks.dismissConfirm', { id })}
          </p>
          <Button
            size="sm"
            variant="danger"
            disabled={sending}
            onClick={() => void dismiss()}
          >
            {t('jobs.asks.dismiss')}
          </Button>
          <Button
            ref={cancelRef}
            size="sm"
            disabled={sending}
            onClick={() => setConfirming(false)}
          >
            {t('jobs.asks.dismissCancel')}
          </Button>
        </fieldset>
      )}
      {gone && (
        <p className="m-0 text-[12px] text-fg-muted">{t('jobs.asks.gone')}</p>
      )}
      {review && !canReview ? (
        <p className="m-0 text-[12px] text-fg-muted">
          {t('jobs.asks.review.signIn')}
        </p>
      ) : review ? (
        <fieldset
          aria-label={t('jobs.asks.choices', { id })}
          className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0"
        >
          <label htmlFor={`${ids}-note`} className="sr-only">
            {t('jobs.asks.review.noteLabel', { id })}
          </label>
          <textarea
            id={`${ids}-note`}
            value={note}
            rows={2}
            placeholder={t('jobs.asks.review.note')}
            disabled={sending || confirming}
            onChange={(e) => setNote(e.target.value)}
            className={`${FIELD} min-h-9 resize-y pointer-coarse:min-h-touch`}
          />
          <div className="flex flex-wrap gap-1.5">
            <Button
              variant="primary"
              disabled={sending || confirming}
              onClick={() => void send({ choice: 1, text: note })}
            >
              {t('jobs.asks.review.approve')}
            </Button>
            <Button
              disabled={sending || confirming || !note.trim()}
              onClick={() => void send({ choice: 2, text: note })}
            >
              {t('jobs.asks.review.changes')}
            </Button>
          </div>
        </fieldset>
      ) : (
        <>
          {choices.length > 0 && (
            <fieldset
              aria-label={t('jobs.asks.choices', { id })}
              className="m-0 flex min-w-0 flex-wrap gap-1.5 border-0 p-0"
            >
              {choices.map((label, i) => (
                <Button
                  // biome-ignore lint/suspicious/noArrayIndexKey: choices are fixed once asked, and may repeat
                  key={i}
                  size="grow"
                  className="max-w-full whitespace-pre-wrap break-words text-left"
                  disabled={sending || confirming}
                  onClick={() => void send({ choice: i + 1 })}
                >
                  {visibleUnsafe(label)}
                </Button>
              ))}
            </fieldset>
          )}
          <form onSubmit={submit} className="flex items-end gap-2">
            <label htmlFor={`${ids}-text`} className="sr-only">
              {t('jobs.asks.answerLabel', { id })}
            </label>
            <textarea
              id={`${ids}-text`}
              value={text}
              rows={1}
              disabled={sending || confirming}
              onChange={(e) => setText(e.target.value)}
              className={`${FIELD} min-h-9 flex-1 resize-y pointer-coarse:min-h-touch`}
            />
            <Button
              type="submit"
              variant="primary"
              disabled={sending || confirming || !text.trim()}
              aria-label={t('jobs.asks.sendFor', { id })}
            >
              {t('jobs.asks.send')}
            </Button>
          </form>
        </>
      )}
      {problem && (
        <p role="alert" className="m-0 text-[12px] text-danger">
          {problem}
        </p>
      )}
    </article>
  )
}
