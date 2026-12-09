import type { ReactNode } from 'react'

interface Props {
  // The expanded sidebar's footer spans its width; the collapsed rail's is
  // an icon column
  rail?: boolean
  children: ReactNode
}

// The bottom of the desktop sidebar, under the list: what stays in view
// whatever the list scrolls to (the plan limits, the desktop app's update).
// Hidden while what it holds renders nothing. The rail stacks its icons.
export function SidebarFooter({ rail = false, children }: Props) {
  if (!children) return null
  return (
    <div
      data-testid="sidebar-footer"
      className={`shrink-0 border-t border-border empty:hidden ${rail ? 'flex w-full flex-col items-center gap-1 py-1.5' : 'px-2 py-1.5'}`}
    >
      {children}
    </div>
  )
}
