import { useT } from '../i18n/i18n-context'
import { visibleUnsafe } from '../utils/unsafe-chars'
import { Banner } from './ui/banner'
import { Button } from './ui/button'

interface Props {
  repoName: string
  // The machine open in this page, whose agent proposed it
  machine?: string
  onView: () => void
  onDismiss: () => void
}

// An agent proposed a repository's worktree setup (termote worktree-setup
// propose): to review beside the setup now, or dismiss. A line under the top
// bar, never over the terminal; it names no command.
export function WorktreeSetupProposalBar({
  repoName,
  machine,
  onView,
  onDismiss,
}: Props) {
  const { t } = useT()
  return (
    <Banner
      action={
        <>
          <Button variant="ghost" size="sm" onClick={onDismiss}>
            {t('worktree.proposal.dismiss')}
          </Button>
          <Button variant="primary" size="sm" onClick={onView}>
            {t('worktree.proposal.review')}
          </Button>
        </>
      }
    >
      {machine
        ? t('worktree.proposal.barMachine', {
            repo: visibleUnsafe(repoName),
            machine: visibleUnsafe(machine),
          })
        : t('worktree.proposal.bar', { repo: visibleUnsafe(repoName) })}
    </Banner>
  )
}
