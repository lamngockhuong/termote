import type { Messages } from '../en'
import type { PartialTranslation } from '../types'
import chat from './chat'
import common from './common'
import shell from './shell'
import tour from './tour'
import welcome from './welcome'

// The Simplified Chinese messages there are so far; any other shows in English
export default {
  ...chat,
  ...common,
  ...shell,
  ...tour,
  ...welcome,
} satisfies PartialTranslation<Messages>
