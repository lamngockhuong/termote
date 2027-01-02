import type { Messages } from '../en'
import type { PartialTranslation } from '../types'
import chat from './chat'
import common from './common'
import desktop from './desktop'
import dialogs from './dialogs'
import errors from './errors'
import help from './help'
import jobs from './jobs'
import settings from './settings'
import shell from './shell'
import tasks from './tasks'
import tour from './tour'
import welcome from './welcome'

// The Simplified Chinese messages there are so far; any other shows in English
export default {
  ...chat,
  ...common,
  ...desktop,
  ...dialogs,
  ...errors,
  ...help,
  ...jobs,
  ...settings,
  ...shell,
  ...tasks,
  ...tour,
  ...welcome,
} satisfies PartialTranslation<Messages>
