import type en from '../en/desktop'
import type { PartialTranslation } from '../types'

export default {
  'desktop.signIn.title': '在此应用中登录 Termote',
  'desktop.signIn.codeHint':
    '在运行 Termote 的电脑上执行此命令，然后输入显示的配对码：',
  'desktop.signIn.code': '配对码',
  'desktop.signIn.passwordHint':
    '也可以用你设置的密码登录。忘记密码？Termote 不会保存密码，请在那台电脑的终端中重新设置：termote restart --password-stdin。',
  'desktop.signIn.username': '用户名',
  'desktop.signIn.password': '密码',
  'desktop.signIn.usePassword': '改用密码',
  'desktop.signIn.useCode': '改用配对码',
  'desktop.signIn.submit': '登录',
  'desktop.signIn.busy': '正在登录…',
  'desktop.signIn.error.wrong': '配对码或密码不正确。',
  'desktop.signIn.error.busy': '尝试次数过多，请 1 分钟后重试。',
  'desktop.signIn.error.conflict': '此配对码已使用过，请生成新的配对码后重试。',
  'desktop.signIn.error.unavailable':
    '当前 Termote 不支持配对设备，请使用密码登录。',
  'desktop.signIn.error.unreachable': '目前无法连接 Termote。',
  'desktop.signIn.error.failed': '登录失败，请重试。',
  'desktop.signIn.auto.running': '正在将此应用与 Termote 配对…',
  'desktop.signIn.auto.button': '自动配对',
  'desktop.signIn.auto.manual': '或手动登录：',
  'desktop.signIn.auto.other': '使用其他方式登录',
  'desktop.signIn.auto.error.auto_signed_out':
    '此应用已从 {target} 上的 Termote 退出登录。',
  'desktop.signIn.auto.error.auto_old':
    '{target} 上的 Termote 版本太旧，无法自动配对。请更新它（termote update），或在下方登录。',
  'desktop.signIn.auto.error.auto_refused':
    '{target} 上的 Termote 无法生成配对码：{message}',
  'desktop.signIn.auto.error.auto_container':
    '{target} 上的 Termote 只会与它的容器配对，不会与此应用连接的服务器配对。请在下方登录。',
  'desktop.signIn.auto.error.auto_wait':
    '刚刚尝试过配对，请稍后重试，或在下方登录。',
  'desktop.signIn.auto.error.auto_limit':
    '此应用本次运行期间的自动配对次数已用完。请重新启动应用后重试，或在下方登录。',
  'desktop.signIn.auto.error.auto_too_many_devices':
    '{target} 上的 Termote 已配对的设备太多。请撤销其中一台的配对（termote devices），然后重试。',
  'desktop.signIn.auto.error.auto_too_many_codes':
    '{target} 上等待使用的配对码太多。请等待 5 分钟，或在下方登录。',
  'desktop.update.server': '正在更新服务器',
  'desktop.update.app': '正在下载 v{version}',
  'desktop.update.cancelling': '正在取消…',
  'desktop.update.ready': 'v{version} 已就绪',
  'desktop.update.restart': '重新启动',
  'desktop.update.onQuit': '或在退出 Termote 时自动安装',
  'desktop.update.restarting': '正在重新启动…',
  'desktop.update.failed': '更新未完成',
  'desktop.update.details': '详细信息',
  'desktop.update.cancel': '取消下载',
  'desktop.update.hide': '隐藏',
  'desktop.update.dismiss': '关闭',
  'desktop.update.progress': '更新',
  'desktop.update.label': '更新：{summary}',
  'desktop.nextWaiting.none': '没有智能体在等你',
} satisfies PartialTranslation<typeof en>
