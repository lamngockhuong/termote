import type en from '../en/tour'
import type { PartialTranslation } from '../types'

export default {
  'tour.step': '第 {n} 步，共 {m} 步',
  'tour.skip': '跳过导览',
  'tour.chipTitle': '会话和窗口',
  'tour.chipBody':
    '点击会话名称，可以切换会话和窗口、查看哪个智能体在等你，或新建会话。',
  'tour.viewMenuTitle': '一个窗格，五种视图',
  'tour.viewMenuBody': '用这个按钮切换当前窗格的视图。',
  'tour.viewTerminal': '窗格的实时画面',
  'tour.viewChat': '以消息形式查看智能体的对话记录，回应它的请求',
  'tour.viewFiles': '浏览和编辑窗格所在文件夹中的文件',
  'tour.viewChanges': '查看 git diff 并提交',
  'tour.viewTasks': '运行项目脚本',
  'tour.toolbarTitle': '手机键盘上没有的按键',
  'tour.toolbarBody':
    '<kbd>Esc</kbd>、<kbd>Ctrl</kbd>、方向键和 <kbd>Tab</kbd> 都在这里。点击 <kbd>⋯</kbd> 可展开更多按键：粘贴、历史记录、Home/End、PgUp/PgDn。',
  'tour.gesturesTitle': '终端手势',
  'tour.swipeLeft': '左滑',
  'tour.swipeRight': '右滑',
  'tour.drag': '上下拖动',
  'tour.scroll': '查看历史输出',
  'tour.pinch': '双指张合',
  'tour.fontSize': '调整字号',
  'tour.gesturesFoot':
    '全部手势见“使用指南”。想再看一遍导览，可以从“设置”中打开。',
  'tour.sidebarTitle': '你的会话',
  'tour.sidebarBody':
    '这台机器上的所有会话都在这里，按组排列。带标记的会话里有智能体在等你。点击 <kbd>+</kbd> 新建会话；打开智能体概览，可以同时查看所有智能体。',
  'tour.viewsTitle': '视图和右侧面板',
  'tour.viewsPanel':
    '<b>{files}</b>和<b>{changes}</b>在终端旁边打开，方便你在智能体工作时查看代码。',
  'tour.panesTitle': '窗口和窗格',
  'tour.panesBody':
    '每个标签页是当前会话的一个窗口。下方的窗格栏列出窗口中的所有窗格：点击窗格即可切换，点击 <kbd>×</kbd> 将其关闭。',
  'tour.paletteTitle': '按名称查找操作',
  'tour.paletteBody':
    '命令面板就在这个菜单里。切换会话、打开文件、运行脚本、更改设置，所有操作都能在这里完成。',
  'tour.paletteBodyRail':
    '命令面板在这一栏的底部。切换会话、打开文件、运行脚本、更改设置，所有操作都能在这里完成。',
  'tour.allCommands': '所有命令',
  'tour.goToFile': '转到文件',
  'tour.paletteFoot':
    '使用指南和快捷键列表都在“设置”中，也可以从那里重新打开导览。',
} satisfies PartialTranslation<typeof en>
