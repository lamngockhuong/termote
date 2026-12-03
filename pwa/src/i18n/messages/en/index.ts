import type { BaseKey } from '../types'
import chat from './chat'
import common from './common'
import desktop from './desktop'
import dialogs from './dialogs'
import errors from './errors'
import files from './files'
import help from './help'
import jobs from './jobs'
import settings from './settings'
import shell from './shell'
import tasks from './tasks'
import tour from './tour'
import welcome from './welcome'
import worktreeSetup from './worktree-setup'

// Every English message: the source each translation is checked against
export const en = {
  ...chat,
  ...common,
  ...desktop,
  ...dialogs,
  ...errors,
  ...files,
  ...help,
  ...jobs,
  ...settings,
  ...shell,
  ...tasks,
  ...tour,
  ...welcome,
  ...worktreeSetup,
}

export type Messages = typeof en
export type MessageKey = BaseKey<keyof Messages>
