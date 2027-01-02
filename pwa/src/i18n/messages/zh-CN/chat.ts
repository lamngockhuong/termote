import type en from '../en/chat'
import type { PartialTranslation } from '../types'

export default {
  'chat.activity.working': '{agent} 正在工作…',
  'chat.activity.thinking': '正在思考',
  'chat.view.noAgent': '此窗格中没有智能体在运行。',
  'chat.view.loading': '正在加载对话…',
  'chat.view.empty': '还没有消息。',
  'chat.start.lead': '发送第一条消息后，{agent} 就会在此窗格中启动。',
  'chat.start.placeholder': '给 {agent} 发消息',
  'chat.composer.attach': '添加图片',
  'chat.composer.templates': '模板',
  'chat.composer.messageTo': '给 {agent} 发消息',
  'chat.composer.placeholder': '输入消息',
  'chat.composer.send': '发送',
  'chat.composer.stop': '停止 {agent}',
  'chat.composer.hint': '按 Ctrl+Enter 发送',
  'chat.composer.hintEnter': '按 Enter 发送，按 Shift+Enter 换行',
} satisfies PartialTranslation<typeof en>
