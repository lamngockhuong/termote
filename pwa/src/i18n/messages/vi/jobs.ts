import type en from '../en/jobs'
import type { Translation } from '../types'

export default {
  'jobs.title': 'Kế hoạch',
  'jobs.new': 'Thêm việc',
  'jobs.readFailed': 'Không đọc được kế hoạch. Đang hiện bản đọc gần nhất',
  'jobs.none': 'Chưa có việc nào',
  'jobs.noneHint':
    'Hãy thêm một việc, hoặc để một <link>agent orchestrator</link> lên kế hoạch',
  'jobs.noneOpen': 'Mọi việc đều đã kết thúc',
  'jobs.outdated.title': 'Termote trên máy này quá cũ để hiện kế hoạch',
  'jobs.outdated.hint':
    'Chạy termote update trên máy đó, hoặc brew upgrade termote && termote restart nếu máy cài bằng Homebrew',
  'jobs.noneOpenHint': 'Các việc đã kết thúc nằm ở danh sách bên dưới',
  'jobs.group.waiting': 'Đang chờ bạn · {count}',
  'jobs.group.unread': 'Xong, chưa đọc · {count}',
  'jobs.group.running': 'Đang chạy · {count}',
  'jobs.group.review': 'Cần xem lại · {count}',
  'jobs.group.todo': 'Chưa làm · {count}',
  'jobs.group.finished': 'Đã kết thúc · {count}',
  'jobs.group.finishedExpiring_other':
    'Đã kết thúc · {total} · {count} sắp bị xóa',
  'jobs.waitingNone': 'Không có việc nào chờ bạn',
  'jobs.openCount_other': '{count} việc đang mở',
  'jobs.groupEmpty': '{name} 0',
  'jobs.groupName.waiting': 'Đang chờ bạn',
  'jobs.groupName.unread': 'Xong, chưa đọc',
  'jobs.groupName.running': 'Đang chạy',
  'jobs.groupName.review': 'Cần xem lại',
  'jobs.groupName.todo': 'Chưa làm',
  'jobs.groupName.finished': 'Đã kết thúc',
  'jobs.table.label': 'Các việc đã kết thúc',
  'jobs.table.job': 'Việc',
  'jobs.table.state': 'Trạng thái',
  'jobs.table.worktree': 'Worktree',
  'jobs.table.changes': 'Thay đổi',
  'jobs.table.updated': 'Cập nhật',
  'jobs.filter.label': 'Workspace đang xem',
  'jobs.filter.all': 'Mọi workspace',
  'jobs.filter.none': 'Không thuộc workspace nào',
  'jobs.filter.group': 'Nhóm theo workspace',
  'jobs.search.label': 'Tìm việc',
  'jobs.search.placeholder': 'Tìm theo tiêu đề, prompt, nhánh…',
  'jobs.search.none': 'Không có việc đang mở nào khớp với “{query}”',
  'jobs.search.noneHint':
    'Chỉ tìm trong tiêu đề, id, prompt, ghi chú, workspace, nhánh, pane, agent, issue và pull request của các việc đang hiện',
  'jobs.search.noneHintBrief':
    'Chỉ tìm trong tiêu đề, id, workspace, nhánh, pane và pull request của các việc đang hiện',
  'jobs.search.finishedHint_other':
    '{count} việc đã kết thúc cũng khớp, xem ở danh sách bên dưới',
  'jobs.layout.label': 'Cách xem Kế hoạch',
  'jobs.layout.columns': 'Cột',
  'jobs.layout.graph': 'Đồ thị',
  'jobs.graph.label': 'Các việc đang chờ việc khác',
  'jobs.graph.empty': 'Chưa có việc nào chờ việc khác',
  'jobs.graph.seeAbove': '→ {title}, xem ở trên',
  'jobs.graph.outside': 'Nằm ngoài các việc đang hiện',
  'jobs.graph.ready': 'Có thể bắt đầu',
  'jobs.graph.isolated_other':
    'Còn {count} việc không phụ thuộc việc nào, xem ở <link>Cột</link>',
  'jobs.graph.dialogWaiting_other': 'trong đó {count} việc đang chờ bạn',
  'jobs.priority.high': 'Ưu tiên cao',
  'jobs.priority.normal': 'Ưu tiên bình thường',
  'jobs.priority.low': 'Ưu tiên thấp',
  'jobs.finishedKeep_other':
    'Việc đã kết thúc mà {count} ngày không thay đổi sẽ bị xóa khi kế hoạch thay đổi lần tới; sửa một việc sẽ giữ nó lại.',
  'jobs.finishedCap':
    'Khi kế hoạch đủ {max} việc, việc đã kết thúc cũ nhất sẽ bị xóa trước để lấy chỗ.',
  'jobs.expiry.soon_other': 'có thể bị xóa sau {count} ngày',
  'jobs.expiry.due': 'chờ xóa',
  'jobs.expiry.soonLong_other':
    'Việc này có thể bị xóa sau {count} ngày nếu không thay đổi',
  'jobs.expiry.dueLong':
    'Đã quá thời hạn giữ: việc này sẽ bị xóa khi kế hoạch thay đổi lần tới, trừ khi bạn sửa nó',
  'jobs.expiry.dueLongNoEdit':
    'Đã quá thời hạn giữ: việc này sẽ bị xóa khi kế hoạch thay đổi lần tới',
  'jobs.state.todo': 'Chưa làm',
  'jobs.state.active': 'Đang làm',
  'jobs.state.review': 'Cần xem lại',
  'jobs.state.done': 'Đã xong',
  'jobs.state.failed': 'Thất bại',
  'jobs.state.abandoned': 'Đã bỏ',
  'jobs.live.working': 'Đang làm việc',
  'jobs.live.blocked': 'Đang chờ câu trả lời',
  'jobs.live.background': 'Đang chờ việc chạy nền',
  'jobs.live.idle': 'Đang rảnh',
  'jobs.live.unread': 'Đã xong lượt, chưa đọc',
  'jobs.live.gone': 'Agent không còn chạy',
  'jobs.live.unknown': 'Không đọc được',
  'jobs.card.openPane': 'Mở pane {ref}',
  'jobs.card.commits_other': '{count} commit',
  'jobs.card.files_other': '{count} file đã đổi',
  'jobs.card.filesShort_other': '{count} file',
  'jobs.card.grants': 'Ủy quyền còn hiệu lực',
  'jobs.card.grantCount_other': '{count} ủy quyền',
  'jobs.card.grantsButton': 'Ủy quyền',
  'jobs.card.grantsFor': 'Ủy quyền của {title}',
  'jobs.card.edit': 'Sửa',
  'jobs.card.editFor': 'Sửa {title}',
  'jobs.card.prompt': 'Prompt',
  'jobs.card.note': 'Ghi chú',
  'jobs.card.dir': 'Thư mục worktree',
  'jobs.card.delegated': 'Đã trả lời theo ủy quyền',
  'jobs.card.history': 'Lịch sử',
  'jobs.card.waitsOn_other': 'Chờ {count} việc',
  'jobs.card.waitsOnFailed_other': '{count} việc thất bại hoặc đã bỏ',
  'jobs.card.waitsOnNames': 'Đang chờ: {names}',
  'jobs.card.waitsOnYou': 'Chờ bạn',
  'jobs.card.waitsOnYouIds': 'Chờ bạn trả lời {ids}',
  'jobs.card.unlocks_other': '{count} việc đang chờ việc này',
  'jobs.card.unlocksNames': 'Xong việc này thì chạy được: {names}',
  'jobs.card.workspace': 'Thuộc workspace {name}',
  'jobs.card.assignedBy': 'Do {ref} giao',
  'jobs.owner.chip': 'Orchestrator: {ref}',
  'jobs.owner.clear': 'Bỏ lọc, xem việc của mọi orchestrator',
  'jobs.detail.close': 'Đóng chi tiết',
  'jobs.detail.previous': 'Việc trước trong cột',
  'jobs.detail.next': 'Việc kế tiếp trong cột',
  // Where the job is in its column: "To do · 2 of 8"
  'jobs.detail.place': '{group} · {n}/{total}',
  'jobs.detail.state': 'Trạng thái',
  'jobs.detail.agent': 'Agent',
  'jobs.detail.branch': 'Nhánh',
  'jobs.detail.changes': 'Thay đổi',
  'jobs.detail.folder': 'Thư mục',
  'jobs.detail.id': 'Mã',
  'jobs.detail.copyId': 'Sao chép mã',
  'jobs.detail.copyIdFor': 'Sao chép mã của {title}',
  'jobs.detail.idLine':
    'Việc {id} của Termote ("{title}"); xem: termote agents job show {id}',
  'jobs.detail.idCopied': 'Đã sao chép',
  'jobs.detail.idCopyFailed': 'Không sao chép được',
  'jobs.detail.grantsCount': 'Ủy quyền · {count}',
  'jobs.detail.priority': 'Mức ưu tiên',
  'jobs.detail.workspace': 'Workspace',
  'jobs.detail.assignedBy': 'Bên giao',
  'jobs.detail.assignedByRunning': 'Một orchestrator đang chạy',
  'jobs.detail.assignedByGone': 'Một orchestrator đã dừng',
  'jobs.detail.assignedFromOther': 'Orchestrator của một Termote khác',
  'jobs.detail.issue': 'Issue',
  'jobs.detail.waitsOn': 'Chờ',
  'jobs.detail.neededBy': 'Các việc chờ việc này',
  'jobs.detail.jobGone': 'Một việc không còn trong kế hoạch',
  'jobs.event.created': 'Đã thêm',
  'jobs.event.started': 'Đã bắt đầu',
  'jobs.event.continued': 'Đã tiếp tục',
  'jobs.event.sent': 'Đã gửi tin nhắn',
  'jobs.event.read': 'Đã đọc lượt',
  'jobs.event.answered': 'Đã trả lời hộp thoại',
  'jobs.event.delegated': 'Đã trả lời hộp thoại theo ủy quyền',
  'jobs.event.reported': 'Đã báo hộp thoại',
  'jobs.event.stopped': 'Đã dừng lượt',
  'jobs.event.diff': 'Đã đếm thay đổi',
  'jobs.event.state': 'Đã đổi trạng thái',
  'jobs.event.agent': 'Đã giao cho một agent',
  'jobs.event.note': 'Đã sửa ghi chú',
  'jobs.event.grant': 'Đã cấp ủy quyền',
  'jobs.event.revoked': 'Đã thu hồi ủy quyền',
  'jobs.event.pr': 'Đã gắn hoặc gỡ pull request',
  'jobs.event.ci': 'Check',
  'jobs.event.ci_sent': 'Đã gửi check không đạt cho agent',
  'jobs.event.ci_failed_send': 'Chưa gửi được check không đạt',
  'jobs.event.review': 'Có review mới',
  'jobs.event.review_sent': 'Đã gửi review cho agent',
  'jobs.event.review_failed_send': 'Chưa gửi được review',
  'jobs.event.priority': 'Đã đổi mức ưu tiên',
  'jobs.event.after': 'Đã đổi các việc cần chờ',
  'jobs.event.workspace': 'Đã đổi workspace',
  'jobs.event.issue': 'Đã đổi issue',
  'jobs.event.deps': 'Một việc mà việc này chờ đã bị xóa khỏi kế hoạch',
  'jobs.edit.title': 'Sửa {title}',
  'jobs.edit.titleLabel': 'Tiêu đề',
  'jobs.edit.promptLabel': 'Prompt',
  'jobs.edit.promptHint':
    'Việc agent được nhờ làm. Orchestrator gửi nội dung này khi bắt đầu việc',
  'jobs.edit.noteLabel': 'Ghi chú',
  'jobs.edit.stateLabel': 'Trạng thái',
  'jobs.edit.paneLabel': 'Agent',
  'jobs.edit.paneKeep': 'Giữ agent hiện tại',
  'jobs.edit.paneNone': 'Chưa có agent',
  'jobs.edit.paneEndsGrants':
    'Giao việc cho agent khác sẽ chấm dứt mọi ủy quyền của việc này',
  'jobs.edit.priorityLabel': 'Mức ưu tiên',
  'jobs.edit.priority.high': 'Cao',
  'jobs.edit.priority.normal': 'Bình thường',
  'jobs.edit.priority.low': 'Thấp',
  'jobs.edit.afterLabel': 'Chờ các việc',
  'jobs.edit.afterHint':
    'Việc này sẵn sàng bắt đầu khi mọi việc bên dưới đã xong',
  'jobs.edit.afterSearch': 'Tìm việc theo tiêu đề',
  'jobs.edit.afterNone': 'Không còn việc nào khác chưa kết thúc',
  'jobs.edit.afterNoMatch': 'Không có việc nào khớp',
  'jobs.edit.afterMax': 'Một việc chỉ chờ được tối đa {max} việc',
  'jobs.edit.afterDependent': 'Đang chờ việc này',
  'jobs.edit.workspaceLabel': 'Workspace',
  'jobs.edit.workspaceNone': 'Không thuộc workspace nào',
  'jobs.edit.workspaceBound': 'Được đặt khi việc bắt đầu',
  'jobs.edit.issueLabel': 'Issue',
  'jobs.edit.issueFrom': 'Từ issue',
  'jobs.edit.issueChange': 'Chọn issue khác',
  'jobs.edit.issueRemove': 'Bỏ issue {issue}',
  'jobs.edit.issueHint': 'Agent của việc sẽ được dặn đọc issue này trước tiên',
  'jobs.edit.issueBound': 'Không đổi được khi việc đã bắt đầu',
  'jobs.issue.search': 'Tìm issue đang mở',
  'jobs.issue.loading': 'Đang đọc danh sách issue…',
  'jobs.issue.none': 'Không có issue nào đang mở',
  'jobs.issue.noMatch': 'Không có issue nào khớp',
  'jobs.issue.failed': 'Không đọc được danh sách issue',
  'jobs.issue.close': 'Đóng danh sách',
  'jobs.issue.stranger': 'không thuộc repo',
  'jobs.issue.linked': 'Gắn với việc {title}',
  'jobs.issue.closed': 'đã đóng',
  'jobs.issue.closes': 'Sẽ đóng khi merge {prs}',
  'jobs.issue.missing':
    'Chưa có PR nào sẽ đóng issue #{number}: hãy nhắc agent ghi "Closes {issue}" vào phần mô tả PR',
  'jobs.edit.titleEmpty': 'Hãy đặt tiêu đề cho việc',
  'jobs.edit.titleLong': 'Tiêu đề không được dài quá {max} ký tự',
  'jobs.edit.conflict':
    'Việc này vừa được thay đổi ở nơi khác. Đây là nội dung hiện tại, hãy sửa lại lần nữa',
  'jobs.edit.failed': 'Không lưu được việc',
  'jobs.edit.save': 'Lưu',
  'jobs.edit.add': 'Thêm',
  'jobs.edit.delete': 'Xóa',
  'jobs.edit.deleteTitle': 'Xóa {title}?',
  'jobs.edit.deleteBody':
    'Việc và lịch sử của nó sẽ bị xóa khỏi kế hoạch. Agent và worktree của nó vẫn giữ nguyên',
  'jobs.grant.title': 'Ủy quyền của {title}',
  'jobs.grant.intro':
    'Ủy quyền cho phép orchestrator thay bạn trả lời một loại hộp thoại xin quyền của agent làm việc này, cho tới khi hết hạn',
  'jobs.grant.cannot':
    'Chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị ghép cặp toàn quyền mới cấp hay thu hồi được ủy quyền. Trình duyệt này không thuộc hai loại đó (server không yêu cầu đăng nhập, hoặc dùng Basic auth)',
  'jobs.grant.active': 'Còn hiệu lực',
  'jobs.grant.none': 'Không có ủy quyền nào còn hiệu lực',
  'jobs.grant.runLabel': 'Chạy: {prefix}',
  'jobs.grant.editLabel': 'Sửa file trong worktree',
  'jobs.grant.pinnedPane': 'Gắn với agent trong pane {ref}',
  'jobs.grant.pinnedDir': 'Thư mục: {dir}',
  'jobs.grant.pinnedBoth': 'Gắn với agent trong pane {ref}, thư mục {dir}',
  'jobs.grant.leftMinutes': 'Còn {n} phút',
  'jobs.grant.leftHours': 'Còn {n} giờ',
  'jobs.grant.uses_other': 'đã dùng {count} lần',
  'jobs.grant.revoke': 'Thu hồi',
  'jobs.grant.revokeName': 'Thu hồi ủy quyền {label}',
  'jobs.grant.revokeTitle': 'Thu hồi ủy quyền này?',
  'jobs.envConfirm.note_other':
    'Lượt dọn dẹp do orchestrator yêu cầu đang chờ bạn: xóa worktree sẽ xóa {count} file .env bị git bỏ qua và khác với bản ở checkout chính',
  'jobs.envConfirm.myNote_other':
    'Lượt dọn dẹp của bạn cần xác nhận thêm: xóa worktree sẽ xóa {count} file .env bị git bỏ qua và khác với bản ở checkout chính',
  'jobs.envConfirm.myTabsNote_one':
    'Lượt dọn dẹp của bạn cần xác nhận thêm: xóa worktree sẽ đóng {count} tab khác trong workspace của nó (một shell đang chờ ở dấu nhắc)',
  'jobs.envConfirm.myTabsNote_other':
    'Lượt dọn dẹp của bạn cần xác nhận thêm: xóa worktree sẽ đóng {count} tab khác trong workspace của nó (đều là shell đang chờ ở dấu nhắc)',
  'jobs.envConfirm.myBody':
    'Những mục này sẽ bị xóa hẳn cùng worktree. Mục nào còn cần, hãy lưu lại trước.',
  'jobs.cleanup.button': 'Kết thúc và dọn',
  'jobs.cleanup.running': 'Đang dọn…',
  'jobs.cleanup.title': 'Kết thúc và dọn việc này?',
  'jobs.cleanup.tab': 'Đóng tab {tab} trong {workspace}',
  'jobs.cleanup.worktree':
    'Xóa hẳn worktree {dir}, kể cả mọi file trong đó mà git bỏ qua (kết quả build, gói đã cài, cấu hình cục bộ)',
  'jobs.cleanup.branch':
    'Xóa nhánh {branch} nếu pull request của nó đã merge, nếu chưa thì giữ lại',
  'jobs.cleanup.worktreeLeft':
    'Giữ nguyên worktree {dir} (nhánh {branch}) cùng mọi file trong đó, vì worktree không do việc này tạo',
  'jobs.cleanup.review': 'Đánh dấu việc này là đã xong',
  'jobs.cleanup.unread':
    'Orchestrator chưa đọc câu trả lời cuối của agent ({ago}). Nếu bạn cũng chưa đọc, hãy đọc trước.',
  'jobs.cleanup.unreadNoTime':
    'Orchestrator chưa đọc câu trả lời cuối của agent. Nếu bạn cũng chưa đọc, hãy đọc trước.',
  'jobs.cleanup.done': 'Đã dọn dẹp xong việc này',
  'jobs.cleanup.unanswered':
    'Không nhận được trả lời, có thể việc này vẫn đang được dọn. Lát nữa hãy xem lại',
  'jobs.cleanup.unsaved':
    'Đã dọn xong nhưng không lưu được trạng thái. Hãy tự đánh dấu việc này là đã xong',
  'jobs.cleanup.unsavedFinished':
    'Đã dọn xong nhưng không cập nhật được thông tin của việc này. Nếu sau này có worktree mới ở cùng thư mục, worktree đó vẫn có thể bị tính là của việc này',
  'jobs.envConfirm.review': 'Xem các file',
  'jobs.envConfirm.dismiss': 'Bỏ qua',
  'jobs.envConfirm.title': 'Xóa các file này cùng worktree?',
  'jobs.envConfirm.body':
    'Những mục này sẽ bị xóa hẳn cùng worktree, và việc sẽ được dọn dẹp theo yêu cầu của orchestrator. Mục nào còn cần, hãy lưu lại trước.',
  'jobs.envConfirm.confirm': 'Xóa và dọn',
  'jobs.envConfirm.done': 'Đã dọn dẹp xong việc này',
  'jobs.envConfirm.failed': 'Không kết nối được server',
  'jobs.envConfirm.noGrant':
    'Hãy xác nhận trong ứng dụng đã đăng nhập bằng mật khẩu hoặc thiết bị đã ghép',
  'jobs.envConfirm.tabsNote_one':
    'Lượt dọn dẹp do orchestrator yêu cầu đang chờ bạn: xóa worktree sẽ đóng {count} tab khác trong workspace của nó (một shell đang chờ ở dấu nhắc)',
  'jobs.envConfirm.tabsNote_other':
    'Lượt dọn dẹp do orchestrator yêu cầu đang chờ bạn: xóa worktree sẽ đóng {count} tab khác trong workspace của nó (đều là shell đang chờ ở dấu nhắc)',
  'jobs.envConfirm.alsoFiles_one':
    'Lượt dọn dẹp này cũng xóa {count} file .env bị git bỏ qua và khác với bản ở checkout chính',
  'jobs.envConfirm.alsoFiles_other':
    'Lượt dọn dẹp này cũng xóa {count} file .env bị git bỏ qua và khác với bản ở checkout chính',
  'jobs.envConfirm.reposNote_other':
    'Lượt dọn dẹp do orchestrator yêu cầu đang chờ bạn: xóa worktree sẽ xóa {count} repo git riêng nằm trong thư mục bị git bỏ qua',
  'jobs.envConfirm.myReposNote_other':
    'Lượt dọn dẹp của bạn cần xác nhận thêm: xóa worktree sẽ xóa {count} repo git riêng nằm trong thư mục bị git bỏ qua',
  'jobs.envConfirm.alsoRepos_other':
    'Lượt dọn dẹp này cũng xóa {count} repo git riêng nằm trong thư mục bị git bỏ qua',
  'jobs.envConfirm.reposBody':
    'Đây là các repo git hoặc linked worktree. Nếu xóa, bạn sẽ mất các file và toàn bộ lịch sử git lưu trong thư mục bị xóa, kể cả commit chưa push. Termote không xem bên trong, nên có thể trong đó còn cả file .env.',
  'jobs.envConfirm.reviewRepos': 'Xem chi tiết',
  'jobs.envConfirm.reposTitle': 'Xóa các mục này cùng worktree?',
  'jobs.envConfirm.tabsReposTitle':
    'Đóng các tab này và xóa các mục còn lại cùng worktree?',
  'jobs.envConfirm.reviewTabs': 'Xem các tab',
  'jobs.envConfirm.reviewBoth': 'Xem các tab và file',
  'jobs.envConfirm.tabsTitle': 'Đóng các tab này cùng worktree?',
  'jobs.envConfirm.bothTitle':
    'Đóng các tab này và xóa các file này cùng worktree?',
  'jobs.envConfirm.tabsBody':
    'Mỗi tab chỉ là một shell đang chờ ở dấu nhắc: đóng nó chỉ mất những gì nó đã in ra. Từng tab được kiểm tra lại ngay trước khi đóng; nếu lúc đó tab nào đang chạy chương trình thì việc dọn dẹp dừng lại.',
  'jobs.envConfirm.closeConfirm': 'Đóng và dọn',
  'jobs.grant.revoked': 'Đã thu hồi ủy quyền',
  'jobs.grant.new': 'Ủy quyền mới',
  'jobs.grant.kind': 'Orchestrator được trả lời loại hộp thoại nào',
  'jobs.grant.kindBash': 'Chạy lệnh',
  'jobs.grant.kindEdit': 'Sửa file',
  'jobs.grant.prefix': 'Tiền tố lệnh',
  'jobs.grant.prefixHint':
    'Tiền tố gồm tên chương trình và lệnh bạn cho phép, gõ như khi tự chạy: npm test, pnpm run lint, cargo build, go test -run, rg -n. Termote tự đồng ý khi lệnh agent xin chạy trùng với tiền tố này, hoặc là tiền tố này cộng thêm những từ không phải tùy chọn (không từ nào bắt đầu bằng -, @, + hay /tên:). Tùy chọn nào cần dùng thì gõ luôn vào tiền tố. rg, cat, grep và các công cụ đọc file khác chỉ đọc trong worktree của việc, hoặc trong thư mục agent đang làm việc lúc bạn cấp ủy quyền',
  'jobs.grant.runsCode':
    'Lệnh test, build hay script chạy mã mà agent sửa được: pnpm test chạy các file test và mọi thứ package.json khai báo cho test, go test chạy test của package. Chỉ ủy quyền khi bạn chấp nhận để agent chạy mã đó',
  'jobs.grant.problem.empty': 'Hãy gõ tiền tố lệnh',
  'jobs.grant.problem.length': 'Tiền tố dài hơn 200 ký tự',
  'jobs.grant.problem.chars':
    'Chỉ dùng các từ thường, cách nhau đúng một dấu cách: không có dấu nháy, không có ; & | $ ( ) { } * ? [ ] ~ \\ ` > < ! # và không có tab',
  'jobs.grant.problem.program':
    'Không thể ủy quyền cho chương trình này. Chỉ cấp được cho npm, pnpm, yarn, cargo, go, dotnet, pip, vitest, biome và ruff (kèm một lệnh của chúng) và cho rg, grep, ls, cat, head, tail, wc, diff, eslint, jest và pytest. Chỉ gõ tên chương trình, không kèm đường dẫn hay đuôi .exe',
  'jobs.grant.problem.command':
    'Gõ đầy đủ lệnh bạn cho phép ngay sau tên chương trình: npm test, cargo build, pip show. Sau run cần thêm tên script (pnpm run lint, không phải pnpm lint). install và ci không được kèm tên gói, npm audit không được kèm fix. Tùy chọn đứng trước lệnh thì viết dạng --x=y',
  'jobs.grant.problem.path':
    'rg, cat, grep và các công cụ khác chỉ đọc trong thư mục gắn với ủy quyền (worktree, hoặc thư mục agent đang làm việc): đường dẫn không được bắt đầu bằng / hay ổ đĩa như C:, và không được chứa ..',
  'jobs.grant.editHint':
    'Mọi yêu cầu sửa file trong worktree của việc này sẽ được trả lời, trừ những file không ủy quyền nào áp dụng được',
  'jobs.grant.editOutsideWorktree':
    'Agent của việc này hiện làm ở ngoài worktree của việc, mà ủy quyền sửa file chỉ áp dụng trong worktree',
  'jobs.grant.editNeedsWorktree':
    'Việc này không có worktree, mà ủy quyền sửa file thì cần có',
  'jobs.grant.editDenied':
    'Không bao giờ áp dụng cho: cấu hình của agent (.claude/, .codex/, .opencode/, .agents/, .mcp.json, opencode.json, CLAUDE.md, AGENTS.md), .git, .cargo/, package.json, các lockfile, Makefile, justfile, pipeline CI, các file .env, git hook (.lefthook/, lefthook.yml, lefthook-local.yml, .husky/, .githooks/, thư mục core.hooksPath trỏ tới), cấu hình trình soạn thảo (.vscode/, .idea/), .github/workflows/, .github/actions/ và node_modules/',
  'jobs.grant.duration': 'Thời hạn',
  'jobs.grant.untilDone': 'Tới khi việc kết thúc (tối đa 24 giờ)',
  'jobs.grant.forMinutes': '{n} phút',
  'jobs.grant.forHours_other': '{count} giờ',
  'jobs.grant.give': 'Cấp ủy quyền',
  'jobs.grant.given': 'Ủy quyền đã có hiệu lực',
  'jobs.grant.noAgent':
    'Muốn cấp ủy quyền mới, việc phải chưa kết thúc và đã giao cho một agent đang chạy',
  'jobs.grant.failed': 'Không thay đổi được ủy quyền',
  'jobs.grant.kindCI': 'Gửi check không đạt',
  'jobs.grant.ciLabel': 'Gửi check không đạt cho agent',
  'jobs.grant.ciHint':
    'Khi pull request của việc có check không đạt trên một commit mới, server báo cho agent số pull request và cách đọc các check không đạt khi agent đang rảnh, tối đa {count} lần. Server không bao giờ gửi tên check, vì tên đó có thể do người khác đặt, và cũng không gửi pull request từ repo khác.',
  'jobs.grant.rounds': 'đã gửi {used}/{most} lần',
  'jobs.grant.kindReview': 'Gửi review',
  'jobs.grant.reviewLabel': 'Gửi review mới cho agent',
  'jobs.grant.reviewHint':
    'Khi pull request của việc có review mới (yêu cầu sửa hoặc có góp ý) trên commit mới nhất, server sẽ báo cho agent lúc nó rảnh: số pull request, số review và cách đọc chúng, tối đa {count} lần. Chỉ tính review của người có quyền với repo và của các bot chọn ở đây. Server không bao giờ gửi nội dung review hay tên người review, nhưng sau đó agent sẽ đọc mọi bình luận trên pull request, bất kể ai viết. Tác giả pull request trả lời trong một luồng thảo luận thì không tính là review mới.',
  'jobs.grant.bots': 'Bot review được tính',
  'jobs.grant.botsNone':
    'Chưa thấy bot review nào trên pull request của việc: nhập tên đăng nhập GitHub của bot để thêm',
  'jobs.grant.botAdd': 'Tên đăng nhập GitHub của bot review',
  'jobs.grant.botAddButton': 'Thêm',
  'jobs.grant.botInvalid': 'Đây không phải tên đăng nhập GitHub hợp lệ',
  'jobs.grant.botTooMany': 'Tối đa {count} bot',
  'jobs.grant.botsOf': 'Bot: {bots}',
  'jobs.review.count_other': '{count} review',
  'jobs.review.notCounted_other': '{count} chưa được tính',
  'jobs.review.send': 'Gửi review mới cho agent',
  'jobs.review.autoSent': 'Review đã tự gửi: {prs}',
  'jobs.ci.title': 'Pull request',
  'jobs.ci.none': 'Nhánh của việc chưa có pull request nào',
  'jobs.ci.checked': 'Đã kiểm tra {ago}',
  'jobs.ci.refresh': 'Kiểm tra lại',
  'jobs.ci.refreshing': 'Đang kiểm tra…',
  'jobs.ci.send': 'Gửi check không đạt cho agent',
  'jobs.ci.sendAgain': 'Đã gửi · gửi lại',
  'jobs.ci.sending': 'Đang gửi…',
  'jobs.ci.sent': 'Đã gửi cho agent',
  'jobs.ci.queued': 'Agent đang làm; nó sẽ đọc khi xong lượt này',
  'jobs.ci.failed': 'Không thực hiện được thao tác này',
  'jobs.ci.autoSent': 'Tự gửi: {prs}',
  'jobs.ci.count_other': '{count} PR',
  'jobs.ci.chipLabel': 'Pull request {numbers}: {state}',
  'jobs.ci.worst.fail': 'check không đạt',
  'jobs.ci.worst.pending': 'check đang chạy',
  'jobs.ci.worst.open': 'đang mở',
  'jobs.ci.worst.draft': 'bản nháp',
  'jobs.ci.worst.merged': 'đã merge hết',
  'jobs.ci.state.open': 'Đang mở',
  'jobs.ci.state.merged': 'Đã merge',
  'jobs.ci.state.closed': 'Đã đóng',
  'jobs.ci.state.draft': 'Bản nháp',
  'jobs.ci.checks.pending': 'check đang chạy',
  'jobs.ci.checks.pass': 'check đạt',
  'jobs.ci.checks.fail': 'check không đạt',
  'jobs.ci.checks.none': 'không có check',
  'jobs.ci.attached': 'gắn thủ công',
  'jobs.ci.notFound': 'đã gắn, nhưng không tìm thấy pull request mang số này',
  'jobs.ci.foreign': 'từ repo khác: không bao giờ tự gửi',
  'jobs.ci.open': 'Mở pull request {pr}',
  'jobs.ci.detach': 'Gỡ',
  'jobs.ci.detachName': 'Gỡ pull request #{n}',
  'jobs.ci.attach': 'Gắn',
  'jobs.ci.attachLabel': 'Gắn pull request theo số',
  'jobs.ci.attachInvalid': 'Số pull request phải là số nguyên từ 1 trở lên',
  'jobs.ci.allMerged':
    'Mọi pull request đã được merge hoặc đóng. Khi thấy ổn, hãy đánh dấu việc là xong, rồi xóa worktree của nó trong danh sách worktree của workspace.',
  'jobs.ci.setDone': 'Đánh dấu là xong',
  'jobs.asks.title': 'Chờ bạn',
  'jobs.asks.from': 'Câu hỏi từ {ref}',
  'jobs.asks.outdated':
    'Termote trên máy này quá cũ nên chưa lưu được câu hỏi của orchestrator. Hãy cập nhật để trả lời ở đây',
  'jobs.asks.about': 'Về việc',
  'jobs.asks.aboutMachine': 'Về việc {job} trên {machine}',
  'jobs.asks.choices': 'Các lựa chọn cho {id}',
  'jobs.asks.answerLabel': 'Câu trả lời của bạn cho {id}',
  'jobs.asks.send': 'Gửi',
  'jobs.asks.sendFor': 'Gửi câu trả lời cho {id}',
  'jobs.asks.sent': 'Đã gửi',
  'jobs.asks.queued': 'Đã gửi; agent sẽ đọc khi rảnh',
  'jobs.asks.recorded':
    'Đã lưu câu trả lời; Termote sẽ gõ vào cho agent khi agent rảnh',
  'jobs.asks.failed': 'Không gửi được câu trả lời',
  'jobs.asks.dismiss': 'Bỏ qua',
  'jobs.asks.dismissFor': 'Bỏ qua {id}',
  'jobs.asks.dismissConfirm':
    'Bỏ qua {id}? Agent đặt câu hỏi sẽ được báo là bạn không trả lời câu này.',
  'jobs.asks.dismissConfirmGone':
    'Bỏ qua {id}? Agent đặt câu hỏi đã thoát; nó sẽ được báo nếu cuộc trò chuyện của nó quay lại.',
  'jobs.asks.dismissCancel': 'Hủy',
  'jobs.asks.dismissed': 'Đã bỏ qua {id}',
  'jobs.asks.dismissFailed': 'Không bỏ qua được câu hỏi',
  'jobs.asks.gone':
    'Agent đặt câu hỏi này không còn chạy; câu trả lời được giữ lại cho nó nếu cuộc trò chuyện của nó quay lại pane đó',
  'jobs.asks.review.files': 'Các file cần duyệt cho {id}',
  'jobs.asks.review.viewer': '{path}, chỉ đọc',
  'jobs.asks.review.unpreviewable': 'Không hiển thị được file này ở đây',
  'jobs.asks.review.readFailed': 'Không đọc được file',
  'jobs.asks.review.note': 'Ghi chú cho agent (cần có khi yêu cầu sửa)',
  'jobs.asks.review.noteLabel': 'Ghi chú của bạn cho {id}',
  'jobs.asks.review.changed':
    'Các file này đã đổi từ khi agent hỏi: {files}. Hãy đọc lại; agent sẽ hỏi lại về bản mới',
  'jobs.asks.review.approve': 'Duyệt',
  'jobs.asks.review.changes': 'Yêu cầu sửa',
  'jobs.asks.review.signIn':
    'Chỉ trình duyệt đã đăng nhập Termote mới trả lời được yêu cầu duyệt; hãy đăng nhập để duyệt hoặc yêu cầu sửa',
  'jobs.asks.delivery.title': 'Đang chờ gõ vào cho agent',
  'jobs.asks.delivery.pending': 'đã trả lời; Termote sẽ gõ vào khi agent rảnh',
  'jobs.asks.delivery.dismissedPending':
    'đã bỏ qua; Termote sẽ báo agent khi agent rảnh',
  'jobs.asks.delivery.failed':
    'đã trả lời nhưng Termote không gõ vào được cho agent; hãy tự báo trong terminal của agent',
  'jobs.asks.viewOnly_other':
    '{count} câu hỏi đang chờ trên một thiết bị có toàn quyền',
  'jobs.asks.more_other': 'Xem thêm {count} câu khác',
  'jobs.asks.less': 'Chỉ hiện câu đầu',
  'jobs.asks.scrollMore': 'Cuộn xuống các câu bên dưới',
  'jobs.asks.hide': 'Ẩn tạm',
  'jobs.asks.show_other': 'Hiện {count} câu hỏi',
  'jobs.setup.open': 'Kế hoạch được lập thế nào',
  'jobs.setup.title': 'Để agent lập kế hoạch',
  'jobs.setup.intro':
    'Nút Thêm việc tạo một việc ngay. Khi đã cài skill orchestrator, một agent Claude Code hoặc Codex sẽ lên kế hoạch và giao việc cho các pane của bạn.',
  'jobs.setup.fromTermote': 'Từ Termote',
  'jobs.setup.asPlugin': 'Dạng plugin',
  'jobs.setup.claude': 'Claude Code',
  'jobs.setup.codex': 'Codex',
  'jobs.setup.oneWay':
    'Chỉ chọn một cách, đừng dùng cả hai: nếu dùng cả hai, agent sẽ thấy skill hai lần.',
  'jobs.setup.where': 'Chạy các lệnh trên máy đang chạy Termote.',
  'jobs.setup.native':
    'Orchestrator cần Termote chạy native (termote start). Trong container, termote agents sẽ báo là không được hỗ trợ.',
  'jobs.setup.docs': 'Hướng dẫn orchestrator',
  'jobs.setup.copy': 'Sao chép {command}',
  'jobs.check.title': 'Kiểm tra',
  'jobs.check.running': 'Termote đang kiểm tra kết quả',
  'jobs.check.slot': 'Lượt kiểm tra đang chờ suất trống',
  'jobs.check.slotSince':
    'Đang chờ suất trống (bắt đầu chờ {ago}) vì các lệnh nặng khác đang chạy',
  'jobs.check.pending': 'Agent đã xong lượt, Termote sắp kiểm tra',
  'jobs.check.waiting': 'Sẽ chạy khi agent báo đã làm xong',
  'jobs.check.held': 'Đang chờ: Tự động đang tắt hoặc còn câu hỏi chưa trả lời',
  'jobs.check.none': 'Chưa chạy',
  'jobs.check.passed': 'Đạt',
  'jobs.check.failed': 'Chưa đạt',
  'jobs.check.stopped': 'Đã dừng, cần bạn xem',
  'jobs.check.rounds': 'Đã nhắc agent {count}/{most} lần',
  'jobs.check.error.check_failed': 'Lệnh kiểm tra báo lỗi',
  'jobs.check.error.check_timed_out':
    'Lệnh kiểm tra chạy quá thời gian cho phép',
  'jobs.check.error.not_committed':
    'Agent còn thay đổi chưa commit hoặc chưa tạo commit nào',
  'jobs.check.error.no_mark': 'Agent dừng mà không báo đã làm xong',
  'jobs.check.error.agent_stopped': 'Agent báo không làm tiếp được',
  'jobs.check.error.agent_gone': 'Agent không còn chạy',
  'jobs.check.error.agent_interrupted': 'Lượt của agent đã bị dừng',
  'jobs.check.error.session_live':
    'Agent đã được mở lại bằng tay nên Termote để bạn tiếp tục',
  'jobs.check.error.prompt_not_sent': 'Chưa gửi được prompt',
  'jobs.check.error.nudge_failed': 'Termote không gõ được vào pane của agent',
  'jobs.check.error.check_interrupted': 'Lượt kiểm tra bị ngắt quá nhiều lần',
  'jobs.check.error.branch_changed':
    'Worktree không còn ở đúng nhánh hoặc lịch sử commit như lúc việc bắt đầu',
  'jobs.check.error.worktree_gone': 'Worktree không còn',
  'jobs.check.error.check_submodules':
    'Termote không kiểm tra repository có submodule, hoặc có quá nhiều file nên không dò hết được submodule',
  'jobs.check.error.unapproved':
    'Lần duyệt hết hiệu lực trong lúc agent đang làm',
  'jobs.check.error.check_no_room':
    'Chờ một giờ vẫn không có suất trống nên chưa kiểm tra',
  'jobs.check.error.other': 'Lý do: {code}',
  'jobs.run.title': 'Tự chạy',
  'jobs.run.summary': '{kind}, chế độ {mode}',
  'jobs.run.from': 'từ {base}',
  'jobs.run.noSetup': 'không chạy thiết lập worktree',
  'jobs.run.starting': 'Termote đang khởi động agent của việc này',
  'jobs.run.dialogClosed':
    'Termote đã dừng vì hộp thoại tin cậy của agent bị đóng. Bấm Thử lại để khởi động lại',
  'jobs.run.tabLeft':
    'Termote đã dừng: tab mở cho lần khởi động thất bại có thể vẫn còn, và Termote không phân biệt được tab đó với tab khác. Xem lại các tab rồi bấm Thử lại',
  'jobs.run.worktreeLeft':
    'Termote đã dừng: sau lần khởi động thất bại, Termote không xóa được worktree đã tạo nên để lại cho bạn. Xem qua worktree rồi bấm Thử lại',
  'jobs.run.gaveUp_other':
    'Termote đã dừng sau {count} lần khởi động thất bại. Sửa nguyên nhân rồi thử lại',
  'jobs.run.promptPending':
    'Agent đã khởi động; Termote sẽ gửi prompt khi agent rảnh',
  'jobs.run.started': 'Việc này đã có agent',
  'jobs.run.unsupported':
    'Server này không tự khởi động được agent này (do backend terminal hoặc hệ điều hành)',
  'jobs.run.approved':
    'Đã duyệt. Termote sẽ khởi động việc này khi Tự động đang bật và máy chưa quá tải',
  'jobs.run.used':
    'Lần duyệt trước chỉ dùng cho một lần khởi động và đã dùng rồi. Hãy duyệt lại để khởi động thêm một lần',
  'jobs.run.leftTab':
    'Tab mở cho lần đó có thể vẫn còn, và Termote không phân biệt được với tab khác: hãy xem lại các tab trước',
  'jobs.run.leftWorktree':
    'Termote không xóa được worktree đã tạo nên vẫn để lại đó: hãy xem worktree này trước',
  'jobs.run.cliStart':
    'Sau khi bạn duyệt, orchestrator cũng khởi động được việc này bằng {command}, đúng như nội dung ở trên, kể cả lúc Tự động đang tắt.',
  'jobs.run.cliStartAfter':
    'Việc này chỉ khởi động khi không còn phải chờ các việc trước, và làm tiếp từ kết quả của chúng.',
  'jobs.run.once':
    'Vì chế độ này nới quyền, mỗi lần duyệt chỉ dùng cho một lần khởi động, do Tự động hoặc orchestrator thực hiện.',
  'jobs.run.changed': 'Đã thay đổi sau khi bạn duyệt. Hãy duyệt lại',
  'jobs.run.folder': 'Chạy trong {path}',
  'jobs.run.folderApproved':
    'Bạn đã duyệt để chạy trong {path}. Muốn chạy ở thư mục khác, bạn cần duyệt lại',
  'jobs.run.waiting': 'Đang chờ bạn duyệt',
  'jobs.run.approvedWaits': 'Đã duyệt nhưng chưa khởi động được: {reason}',
  'jobs.run.cannotYet': 'Chưa khởi động được: {reason}',
  'jobs.run.waits.run_no_workspace':
    'Không có workspace nào của repository này đang mở. Hãy mở repository trong một workspace',
  'jobs.run.waits.run_no_folder':
    'Các pane của workspace đang ở nhiều thư mục khác nhau. Hãy đưa mọi pane về thư mục cần chạy việc này',
  'jobs.run.waits.workspace_elsewhere':
    'Workspace của việc không còn ở trong repository. Hãy đưa pane đầu tiên về đó, hoặc chuyển việc sang một workspace của repository',
  'jobs.run.waits.checkout_closed':
    'Việc này chạy ở checkout chính của repository, nhưng chưa có workspace nào mở ở đó. Hãy mở checkout chính trong một workspace',
  'jobs.run.waits.folder_moved':
    'Workspace không còn ở thư mục bạn đã duyệt. Hãy đưa workspace về thư mục đó, hoặc duyệt lại',
  'jobs.run.lastError': 'Lỗi gần nhất: {reason}',
  'jobs.card.startFailed': 'Khởi động thất bại: {reason}',
  'jobs.run.error.run_no_folder':
    'Các pane của workspace đang ở nhiều thư mục khác nhau nên Termote không biết phải chạy ở đâu. Hãy đưa mọi pane về thư mục bạn đã duyệt, hoặc cho việc này chạy trong worktree',
  'jobs.run.error.tab_open_failed':
    'Backend terminal không mở được tab. Hãy kiểm tra xem backend có đang chạy và workspace có còn mở không',
  'jobs.run.error.pane_other_folder':
    'Terminal mới không mở đúng thư mục của việc. Hãy kiểm tra xem thư mục đó còn không và các file khởi động của shell có tự chuyển thư mục không',
  'jobs.run.error.pane_not_shown':
    'Hết thời gian chờ mà chưa thấy terminal mới. Có thể máy đang bận: hãy thử lại khi máy rảnh hơn',
  'jobs.run.error.tab':
    'Termote không mở được tab ở thư mục của workspace. Hãy kiểm tra xem workspace có đang mở và các pane có ở thư mục của repository không',
  'jobs.run.error.snapshot':
    'Termote không đọc được danh sách pane. Hãy kiểm tra xem backend terminal có đang chạy không',
  'jobs.run.error.no_workspace':
    'Không có workspace nào đang mở để chạy việc này. Hãy mở repository của việc trong một workspace; riêng việc do lịch hoặc trigger tạo ra mà không đặt nhánh thì phải mở checkout chính',
  'jobs.run.error.run_mismatch':
    'Việc đã chuyển khỏi workspace được chọn lúc khởi động. Hãy khởi động lại ở workspace hiện tại của việc',
  'jobs.run.error.worktree':
    'Termote không tạo hoặc không mở được worktree. Hãy kiểm tra xem tên nhánh có bị trùng không, nhánh gốc có tồn tại không và backend có tạo được worktree không',
  'jobs.run.error.worktree_left':
    'Sau lần khởi động thất bại, Termote không xóa được worktree đã tạo. Hãy xem lại worktree đó rồi thử lại',
  'jobs.run.error.tab_left':
    'Tab mà Termote đã mở có thể vẫn còn, nhưng Termote không phân biệt được nó với các tab khác. Hãy xem lại các tab rồi thử lại',
  'jobs.run.error.mode':
    'Server này không khởi động được agent ở chế độ đã chọn. Hãy chọn chế độ khác cho việc',
  'jobs.run.error.start':
    'Termote không gõ được lệnh khởi động agent vào terminal mới. Hãy kiểm tra xem shell ở đó đã sẵn sàng chưa rồi thử lại',
  'jobs.run.error.start_exited':
    'Agent thoát ngay sau khi khởi động. Hãy tự chạy agent một lần trong terminal ở đó để xem lý do: có thể agent chưa được cài hoặc chưa đăng nhập',
  'jobs.run.error.start_timeout':
    'Hết thời gian chờ mà chưa thấy agent hiện ra. Hãy tự chạy agent một lần trong terminal ở đó để xem nó đang chờ gì',
  'jobs.run.error.ended':
    'Việc đã được kết thúc trong lúc agent đang khởi động. Muốn chạy lại, hãy chuyển việc về Chưa làm',
  'jobs.run.error.unapproved':
    'Trong lúc khởi động, việc không còn được duyệt nữa, hoặc workspace đã rời khỏi thư mục bạn duyệt. Hãy đưa workspace về thư mục đó, hoặc duyệt lại (nếu việc do lịch hay trigger tạo ra thì lưu lại lịch hay trigger đó)',
  'jobs.run.error.abandoned':
    'Lần khởi động bị ngắt giữa chừng, chẳng hạn vì Termote khởi động lại. Hãy thử lại',
  'jobs.run.error.dialog_closed':
    'Hộp thoại agent hỏi có tin cậy hay dùng thư mục này không đã bị đóng. Hãy thử lại khi bạn trả lời được hộp thoại đó',
  'jobs.run.error.chain_base_missing':
    'Commit mà việc này cần làm tiếp không còn trong repository. Hãy khôi phục commit đó, hoặc đổi các việc mà việc này phải chờ',
  'jobs.run.error.chain_branch_exists':
    'Đã có nhánh trùng tên. Hãy xóa hoặc đổi tên nhánh đó, hoặc đặt tên nhánh khác cho việc này',
  'jobs.run.error.chain_base_other':
    'Worktree không bắt đầu từ commit của việc trước. Hãy xem lại nhánh vừa tạo rồi thử lại',
  'jobs.run.error.base_fetch_failed':
    'Không tải được nhánh gốc từ GitHub. Hãy kiểm tra kết nối mạng, gh trên server đã đăng nhập chưa và nhánh có tồn tại trên GitHub không',
  'jobs.run.error.base_fetch_config':
    'Termote không tải gì từ repository này: cấu hình git riêng của nó đặt tùy chọn http hoặc đổi URL, hoặc có quá nhiều mục http và remote (tính cả cấu hình git của bạn) nên không kiểm tra hết được. Hãy bỏ các cấu hình đó',
  'jobs.run.error.ci_gh_missing':
    'Server chưa cài gh (GitHub CLI). Hãy cài gh trên server',
  'jobs.run.error.ci_gh_auth':
    'gh trên server chưa đăng nhập. Hãy chạy gh auth login ở đó',
  'jobs.run.error.ci_no_repo':
    'Thư mục của việc không thuộc repository GitHub nào mà gh đã đăng nhập. Hãy kiểm tra remote và chạy gh auth status trên server',
  'jobs.run.error.session_not_found':
    'Phiên của agent không còn trong thư mục của nó nên không tiếp tục được. Hãy tạo việc mới để làm lại',
  'jobs.run.error.dir':
    'Thư mục nơi agent làm việc không còn, hoặc không được phép dùng, nên không tiếp tục được. Hãy khôi phục thư mục đó',
  'jobs.run.error.resume':
    'Termote không mở lại được phiên của agent. Bạn hãy tự mở lại từ lịch sử phiên',
  'jobs.run.error.bind':
    'Agent đã khởi động nhưng Termote không tìm thấy phiên của nó. Hãy xem tab của agent trước khi thử lại',
  'jobs.run.error.resume_unsupported':
    'Agent không còn chạy và server này không tiếp tục phiên đó được. Hãy khởi động lại việc',
  'jobs.run.error.agent_gone':
    'Agent đã thoát trước khi Termote gửi prompt. Hãy khởi động lại việc',
  'jobs.run.error.prompt_not_approved':
    'Cấu hình chạy đã thay đổi sau khi duyệt nên Termote không gửi prompt. Hãy xem lại việc rồi duyệt lại',
  'jobs.run.error.run_prompt_hidden':
    'Prompt có ký tự vô hình. Hãy xóa các ký tự đó rồi duyệt lại việc',
  'jobs.run.error.prompt_too_long':
    'Tính cả ghi chú Termote thêm ở đầu thì prompt quá dài. Hãy rút ngắn prompt',
  'jobs.run.error.delivered_not_submitted':
    'Prompt đã nằm trong ô nhập của agent nhưng chưa được gửi. Hãy gửi trong terminal',
  'jobs.run.error.input_has_draft':
    'Ô nhập của agent đang có nội dung khác nên Termote không gửi prompt. Hãy gửi hoặc xóa nội dung đó trong terminal',
  'jobs.run.error.input_not_ready':
    'Agent chưa nhận được prompt. Hãy xem terminal của agent đang hiện gì',
  'jobs.run.error.input_busy':
    'Một tin nhắn khác tới agent vẫn đang được gửi. Hãy tự gửi prompt trong terminal',
  'jobs.run.error.partial_paste':
    'Chỉ một phần prompt vào được ô nhập của agent. Hãy xóa phần đó trong terminal',
  'jobs.run.error.paste_not_confirmed':
    'Prompt không hiện trong ô nhập của agent. Hãy xem terminal của agent đang hiện gì',
  'jobs.run.error.agent_blocked':
    'Agent đang chờ trả lời một hộp thoại. Hãy trả lời trong terminal',
  'jobs.run.error.agent_unavailable':
    'Agent không phản hồi khi Termote gửi prompt. Hãy xem terminal của agent đang hiện gì',
  'jobs.run.error.other': 'mã {code}',
  'jobs.run.loosens':
    'Chế độ này nới quyền của agent. Worktree không phải ranh giới: agent vẫn ghi được ra ngoài worktree, đọc được ~/.ssh, sửa được danh sách việc của Termote hay gõ vào pane khác.',
  'jobs.run.noResume':
    'Nếu agent thoát khi còn câu trả lời chờ giao, việc sẽ trở về Chưa làm vì server này không tiếp tục phiên đó được',
  'jobs.run.promptStart': 'Prompt Termote gửi bắt đầu bằng:',
  'jobs.run.hiddenChars_other':
    'Prompt có {count} ký tự vô hình. Ở đây, mỗi ký tự như vậy được đánh dấu bằng mã của nó',
  'jobs.run.bangLines_other':
    'Có {count} dòng bắt đầu bằng "!": agent có thể chạy những dòng này như lệnh shell',
  'jobs.run.onMachine': 'Agent của việc này sẽ chạy trên {machine}',
  'jobs.run.signIn':
    'Muốn duyệt việc trên {machine}, hãy đăng nhập vào Termote đã mở trang này',
  'jobs.run.checkSwitch':
    'Chạy lệnh kiểm tra của repository khi agent làm xong',
  'jobs.run.checkCommands':
    'Khi agent đã commit xong, Termote chạy các lệnh này trong worktree của việc, tối đa {minutes} phút:',
  'jobs.run.checkWarning':
    'Các lệnh chạy với quyền của tài khoản bạn, trên mã do agent viết, không có ai theo dõi, và nằm ngoài sandbox cùng chế độ quyền của agent',
  'jobs.run.approve': 'Duyệt',
  'jobs.run.retry': 'Thử lại',
  'jobs.run.failed': 'Không kết nối được server',
  'jobs.preamble.title': 'Ghi chú của Termote cho agent (phiên bản {v})',
  'jobs.preamble.why':
    'Termote thêm ghi chú này vào mọi việc tự khởi động: vì không có ai trước màn hình, agent phải hỏi bằng termote agents ask add. Ghi chú này không nằm trong phần bạn duyệt.',
  'jobs.preamble.system':
    'Agent nhận ghi chú dưới dạng chỉ dẫn riêng, đi kèm prompt',
  'jobs.preamble.prefix': 'Ghi chú đứng trước prompt',
  'jobs.preamble.skippedSlash':
    'Không gửi: prompt bắt đầu bằng lệnh "/", lệnh đó phải đứng đầu',
  'jobs.event.run': 'Tự chạy',
  'jobs.event.check': 'Kiểm tra',
  'jobs.save.missing':
    'Không có phản hồi và thay đổi chưa được lưu. Bạn cứ thử lại, sẽ không bị lưu hai lần',
  'jobs.save.unknown':
    'Không có phản hồi: chưa rõ đã lưu hay chưa. Bạn cứ thử lại, sẽ không bị lưu hai lần',
  'jobs.save.savedBefore':
    'Lần lưu trước đã thành công. Lưu lần này sẽ thay bản đó bằng nội dung ở đây',
  'jobs.schedules.title': 'Lịch',
  'jobs.schedules.withTriggers': 'Lịch và trigger pull request',
  'jobs.schedules.new': 'Lịch mới',
  'jobs.schedules.none':
    'Chưa có lịch nào. Lịch thêm một việc vào những giờ bạn đặt, và Termote khởi động agent của việc đó khi Tự động đang bật.',
  'jobs.schedules.readFailed': 'Không đọc lại được các lịch',
  'jobs.schedules.readOnly':
    'Một bản Termote mới hơn đã lưu các lịch này: hãy cập nhật Termote để sửa',
  'jobs.schedules.userOnly':
    'Chỉ trình duyệt đang đăng nhập vào Termote đã mở trang này mới lưu được lịch hay chạy bù lượt bị lỡ',
  'jobs.schedules.when': '{repo} · {cron} · {timezone}',
  'jobs.schedules.next': 'Lượt kế tiếp: {time}',
  'jobs.schedules.off': 'Đang tắt: không thêm lượt nào',
  'jobs.schedules.last': 'Lượt gần nhất: {time}',
  'jobs.schedules.latest': 'Việc gần nhất:',
  'jobs.schedules.switch': 'Chạy {title} theo lịch',
  'jobs.schedules.editLabel': 'Sửa {title}',
  'jobs.schedules.deleteLabel': 'Xóa {title}',
  'jobs.schedules.busy':
    'Một lượt vẫn đang chờ hoặc đang chạy: lượt kế tiếp sẽ bị bỏ',
  'jobs.schedules.unapproved':
    'Nội dung hiện tại chưa được duyệt: hãy mở lịch và lưu lại để duyệt',
  'jobs.schedules.unsupported': 'Server này không tự khởi động được agent này',
  'jobs.schedules.repoClosed':
    'Chưa mở workspace nào của {repo}: các lượt sẽ bị lỡ cho tới khi mở một workspace',
  'jobs.schedules.checkoutClosed':
    'Lịch này chạy trong {path}, nhưng chưa có workspace nào mở ở đó: các lượt sẽ bị lỡ cho tới khi bạn mở một workspace',
  'jobs.schedules.loosens': 'Lịch chạy agent ở chế độ nới quyền',
  'jobs.schedules.stale_other':
    'Có {count} việc đã kết thúc của lịch này, vượt quá {keep} việc được giữ lại. Mở từng việc để xóa:',
  'jobs.schedules.missed.late_other':
    'Có {count} lượt chưa chạy, lượt cuối lúc {time}: máy đã ngủ hoặc Termote đang tắt',
  'jobs.schedules.missed.repoClosed_other':
    'Có {count} lượt chưa chạy, lượt cuối lúc {time}: không có workspace phù hợp nào đang mở',
  'jobs.schedules.missed.failed_other':
    'Có {count} lượt chưa chạy, lượt cuối lúc {time}: không tạo được việc',
  'jobs.schedules.missed.title_other': '{count} lịch có lượt bị lỡ',
  'jobs.schedules.missed.run': 'Chạy bù',
  'jobs.schedules.missed.skip': 'Bỏ qua',
  'jobs.schedules.deleteTitle': 'Xóa lịch {title}?',
  'jobs.schedules.deleteBody':
    'Sẽ không thêm lượt nào nữa. Các việc lịch đã tạo vẫn nằm trong kế hoạch.',
  'jobs.schedules.delete': 'Xóa',
  'jobs.schedules.failed': 'Không kết nối được server',
  'jobs.schedules.proposals': 'Agent đề xuất',
  'jobs.schedules.proposal.expires': 'Hết hạn lúc {time}',
  'jobs.schedules.proposal.from': 'Đề xuất từ một Termote khác',
  'jobs.schedules.proposal.open': 'Xem',
  'jobs.schedules.proposal.dismiss': 'Bỏ qua',
  'jobs.schedules.proposal.openLabel': 'Xem lịch được đề xuất {title}',
  'jobs.schedules.proposal.dismissLabel': 'Bỏ qua lịch được đề xuất {title}',
  'jobs.schedules.form.newTitle': 'Lịch mới',
  'jobs.schedules.form.editTitle': 'Sửa {title}',
  'jobs.schedules.form.proposalTitle': 'Lịch được đề xuất',
  'jobs.schedules.form.turnOn':
    'Nội dung hiện tại của lịch này chưa được duyệt. Hãy kiểm tra lại: khi bạn lưu, lịch được duyệt và bật luôn. Trước khi lưu thì chưa có gì thay đổi.',
  'jobs.schedules.form.turnOff':
    'Nội dung hiện tại của lịch này chưa được duyệt. Hãy kiểm tra lại: khi bạn lưu, lịch được duyệt và tắt luôn. Trước khi lưu thì chưa có gì thay đổi.',
  'jobs.schedules.form.proposalHint':
    'Một agent đề xuất lịch này. Không có gì chạy cho tới khi bạn lưu.',
  'jobs.schedules.form.onMachine':
    'Lịch này được lưu trên {machine}, và agent của lịch cũng chạy ở đó',
  'jobs.schedules.form.titleLabel': 'Tiêu đề',
  'jobs.schedules.form.workspaceLabel': 'Workspace',
  'jobs.schedules.form.workspacePick': 'Chọn một workspace đang mở',
  'jobs.schedules.form.workspaceKeep': 'Giữ {repo} (hiện chưa mở)',
  'jobs.schedules.form.workspaceHint':
    'Một repository git. Lịch ghi nhớ repository, và mỗi lượt chạy trong một workspace của repository đang mở lúc đó. Lịch không đặt nhánh cần workspace mở ở checkout chính.',
  'jobs.schedules.form.cronLabel': 'Thời điểm (cron)',
  'jobs.schedules.form.cronHint':
    'Năm trường: phút, giờ, ngày trong tháng, tháng, thứ trong tuần. 0 9 * * 1-5 là 9:00 các ngày thường.',
  'jobs.schedules.form.timezoneLabel': 'Múi giờ',
  'jobs.schedules.form.timezoneDevice': 'Thiết bị này',
  'jobs.schedules.form.preview': 'Các lượt kế tiếp',
  'jobs.schedules.form.previewLoading': 'Đang tính các lượt kế tiếp…',
  'jobs.schedules.form.invalid': 'Không hợp lệ: {reason}',
  'jobs.schedules.form.promptLabel': 'Prompt',
  'jobs.schedules.form.kindLabel': 'Agent',
  'jobs.schedules.form.modeLabel': 'Chế độ quyền',
  'jobs.schedules.form.branchLabel': 'Nhánh worktree (không bắt buộc)',
  'jobs.schedules.form.hiddenChars_other':
    'Prompt có {count} ký tự không hiện ra trong ô nhập nhưng vẫn được gửi cho agent. Các ký tự đó được đánh dấu ở đây:',
  'jobs.schedules.form.branchHint':
    'Mỗi lượt tạo một worktree mang tên này kèm thời điểm của lượt. Để trống: chạy trong checkout chính của repository, không chạy trong worktree nào khác.',
  'jobs.schedules.form.baseLabel': 'Từ (không bắt buộc)',
  'jobs.schedules.form.setupLabel': 'Chạy thiết lập worktree',
  'jobs.schedules.form.keepLabel': 'Số việc giữ lại',
  'jobs.schedules.form.keepHint':
    'Các việc đã kết thúc vượt quá số này sẽ được gợi ý dọn (từ 1 đến 50)',
  'jobs.schedules.form.keepInvalid': 'Số việc giữ lại là số nguyên từ 1 đến 50',
  'jobs.schedules.form.approves':
    'Lưu là duyệt: tới mỗi thời điểm, Termote thêm một việc và khởi động agent với prompt và chế độ này, khi Tự động đang bật.',
  'jobs.schedules.form.save': 'Lưu và duyệt',
  'jobs.schedules.form.changed':
    'Lịch này đã đổi trong lúc bạn sửa. Phần bạn sửa vẫn còn; lịch hiện giờ như sau:',
  'jobs.schedules.form.changedOn': 'đang bật',
  'jobs.schedules.form.changedOff': 'đang tắt',
  'jobs.schedules.form.changedReplace': 'Giữ bản của tôi để lưu đè',
  'jobs.prTriggers.title': 'Trigger pull request',
  'jobs.prTriggers.new': 'Thêm trigger',
  'jobs.prTriggers.none':
    'Chưa có trigger nào. Mỗi trigger thêm một việc cho từng pull request mới của các tác giả bạn chọn, vào nhánh bạn chọn',
  'jobs.prTriggers.readFailed': 'Không đọc lại được các trigger',
  'jobs.prTriggers.readOnly':
    'Một bản Termote mới hơn đã lưu các trigger: ở đây chỉ đọc được, không sửa được',
  'jobs.prTriggers.userOnly':
    'Chỉ trình duyệt đang đăng nhập vào Termote đã mở trang này mới lưu hoặc bật được trigger',
  'jobs.prTriggers.failed': 'Không kết nối được server',
  'jobs.prTriggers.authors': 'Tác giả: {logins}',
  'jobs.prTriggers.reviewers': 'Người review: {logins}',
  'jobs.prTriggers.base': 'Vào {base}',
  'jobs.prTriggers.switch': 'Thêm việc cho các pull request của {title}',
  'jobs.prTriggers.editLabel': 'Sửa {title}',
  'jobs.prTriggers.deleteLabel': 'Xóa {title}',
  'jobs.prTriggers.off': 'Đang tắt: không thêm việc nào',
  'jobs.prTriggers.lastPoll': 'Đã đọc pull request lúc {time}',
  'jobs.prTriggers.notPolled': 'Chưa đọc pull request nào',
  'jobs.prTriggers.error': 'Lần đọc gần nhất bị lỗi: {reason}',
  'jobs.prTriggers.prs': 'Các pull request đã có việc từ {title}',
  'jobs.prTriggers.pr': '#{number}',
  'jobs.prTriggers.prRound': '#{number}, lượt {round}',
  'jobs.prTriggers.waiting': 'việc đang chờ một workspace của repository',
  'jobs.prTriggers.jobGone': 'việc đã bị xóa',
  'jobs.prTriggers.repoClosed':
    'Chưa mở workspace nào của {repo}: các việc sẽ chờ tới khi bạn mở một workspace',
  'jobs.prTriggers.checkoutClosed':
    'Các việc chạy trong {path}, nhưng chưa có workspace nào mở ở đó: chúng sẽ chờ tới khi bạn mở một workspace',
  'jobs.prTriggers.unapproved':
    'Bản hiện tại chưa được duyệt: hãy lưu lại để duyệt',
  'jobs.prTriggers.unsupported':
    'Server này không tự khởi động được agent của trigger',
  'jobs.prTriggers.loosens': 'Trigger chạy agent ở chế độ nới quyền',
  'jobs.prTriggers.deleteTitle': 'Xóa trigger {title}?',
  'jobs.prTriggers.deleteBody':
    'Sẽ không thêm việc mới nào. Các việc trigger đã thêm vẫn còn trong Kế hoạch.',
  'jobs.prTriggers.delete': 'Xóa',
  'jobs.prTriggers.legacyDropped':
    'Bản Termote này đã bỏ các trigger kiểu review cũ: hãy tạo lại ở đây, với prompt của riêng bạn',
  'jobs.prTriggers.legacyDismiss': 'Đóng',
  'jobs.prTriggers.proposals': 'Trigger nháp',
  'jobs.prTriggers.proposalsOn': 'Trigger nháp trên {machine}',
  'jobs.prTriggers.proposal.from': 'Đề xuất từ một Termote khác',
  'jobs.prTriggers.proposal.pane': 'Đề xuất từ pane {pane}',
  'jobs.prTriggers.proposal.cli': 'Đề xuất bằng lệnh termote',
  'jobs.prTriggers.proposal.expires': 'hết hạn lúc {time}',
  'jobs.prTriggers.proposal.open': 'Xem',
  'jobs.prTriggers.proposal.openLabel': 'Xem trigger nháp {title}',
  'jobs.prTriggers.proposal.dismiss': 'Bỏ qua',
  'jobs.prTriggers.proposal.dismissLabel': 'Bỏ qua trigger nháp {title}',
  'jobs.prTriggers.matches.show': 'Xem pull request khớp',
  'jobs.prTriggers.matches.showLabel': 'Xem các pull request khớp với {title}',
  'jobs.prTriggers.matches.reading': 'Đang đọc GitHub…',
  'jobs.prTriggers.matches.title': 'Pull request khớp',
  'jobs.prTriggers.matches.none': 'Không có pull request nào đang mở khớp',
  'jobs.prTriggers.matches.opened': 'mở lúc {time}',
  'jobs.prTriggers.matches.draft': 'nháp',
  'jobs.prTriggers.matches.more': 'Chỉ đọc 100 pull request đang mở mới nhất',
  'jobs.prTriggers.matches.note':
    'Danh sách này để bạn kiểm tra điều kiện: trigger chỉ nhận pull request mở sau khi bạn lưu, và chưa có việc nào được thêm.',
  'jobs.prTriggers.matches.noteSaved':
    'Danh sách này để bạn kiểm tra điều kiện, và chưa có việc nào được thêm. Khi bạn lưu, Termote có thể thêm việc ngay cho một số pull request ở đây: trigger đã lưu nhận cả những pull request mở từ lúc nó được tạo, được bật lại, hay đổi nhánh gốc hoặc repository.',
  'jobs.prTriggers.form.proposalGone':
    'Trigger nháp này đã bị bỏ qua hoặc hết hạn. Bấm lưu lần nữa để tạo trigger từ nội dung đang có ở đây.',
  'jobs.prTriggers.form.tooOld':
    'Bản Termote này cũ nên không kiểm tra được các tài khoản đã hiện. Hãy cập nhật Termote rồi tải lại trang.',
  'jobs.prTriggers.form.reviewersTooOld':
    'Bản Termote này cũ nên chưa biết điều kiện người review: nó sẽ thêm việc cho cả những pull request không nhờ ai trong danh sách của bạn review. Chưa có gì được lưu. Hãy cập nhật Termote rồi tải lại trang.',
  'jobs.prTriggers.form.proposalTitle': 'Trigger nháp',
  'jobs.prTriggers.form.turnOn':
    'Nội dung hiện tại của trigger này chưa được duyệt. Hãy kiểm tra lại: khi bạn lưu, trigger được duyệt và bật luôn. Trước khi lưu thì chưa có gì thay đổi.',
  'jobs.prTriggers.form.turnOff':
    'Nội dung hiện tại của trigger này chưa được duyệt. Hãy kiểm tra lại: khi bạn lưu, trigger được duyệt và tắt luôn. Trước khi lưu thì chưa có gì thay đổi.',
  'jobs.prTriggers.form.proposalHint':
    'Một agent đề xuất trigger này cho {repo}. Không có gì chạy cho tới khi bạn lưu.',
  'jobs.prTriggers.form.accounts': 'Tài khoản trên GitHub',
  'jobs.prTriggers.form.account': '@{login} là tài khoản {id}',
  'jobs.prTriggers.form.accountNone': '@{login}: không có tài khoản GitHub này',
  'jobs.prTriggers.form.accountBot': 'bot',
  'jobs.prTriggers.form.reviewerAccounts': 'Người review trên GitHub',
  'jobs.prTriggers.form.reviewersFirst':
    'Trigger có người review thì cần xem mỗi login là tài khoản nào trước khi lưu',
  'jobs.prTriggers.form.accountsReading': 'Đang đọc các tài khoản từ GitHub…',
  'jobs.prTriggers.form.accountsCheck': 'Kiểm tra tài khoản',
  'jobs.prTriggers.form.accountsFirst':
    'Các login này do agent viết: hãy xem mỗi login là tài khoản nào trước khi lưu',
  'jobs.prTriggers.form.newTitle': 'Trigger pull request mới',
  'jobs.prTriggers.form.editTitle': 'Sửa {title}',
  'jobs.prTriggers.form.onMachine':
    'Trigger này được lưu trên {machine}: máy đó đọc GitHub bằng gh của mình và chạy agent',
  'jobs.prTriggers.form.titleLabel': 'Tiêu đề',
  'jobs.prTriggers.form.workspaceLabel': 'Workspace',
  'jobs.prTriggers.form.workspacePick': 'Chọn một workspace đang mở',
  'jobs.prTriggers.form.workspaceKeep': 'Giữ {repo} (hiện chưa mở)',
  'jobs.prTriggers.form.workspaceHint':
    'Một repository git trên GitHub. Termote đọc các pull request mới của nó bằng gh.',
  'jobs.prTriggers.form.authorsLabel': 'Tác giả',
  'jobs.prTriggers.form.authorsHint':
    'Các login GitHub, cách nhau bằng dấu phẩy hoặc khoảng trắng. Termote lưu mỗi login theo id tài khoản, nên login mà người khác lấy sau này sẽ không khớp.',
  'jobs.prTriggers.form.reviewersLabel': 'Người review (không bắt buộc)',
  'jobs.prTriggers.form.reviewersHint':
    'Các login GitHub. Nếu bạn điền, một pull request chỉ được thêm việc đầu tiên khi đang nhờ ít nhất một người trong số này review. Chỉ tính người được nhờ trực tiếp, không tính team. Các lượt sau không xét lại điều kiện này, vì GitHub bỏ một người khỏi yêu cầu sau khi họ gửi review.',
  'jobs.prTriggers.form.reviewersInvalid': 'Chỉ nhập tối đa 50 người review',
  'jobs.prTriggers.form.baseLabel': 'Nhánh gốc',
  'jobs.prTriggers.form.baseHint':
    'Chỉ pull request vào nhánh này mới thêm việc. Việc có worktree sẽ tạo worktree từ nhánh này, lấy về từ GitHub.',
  'jobs.prTriggers.form.baseMissing':
    'Hãy nhập nhánh mà các pull request nhắm vào',
  'jobs.prTriggers.form.drafts': 'Nhận cả pull request nháp',
  'jobs.prTriggers.form.rereview': 'Thêm việc lần nữa khi có commit mới',
  'jobs.prTriggers.form.quietLabel': 'Số phút chờ',
  'jobs.prTriggers.form.roundsLabel': 'Số lượt tối đa',
  'jobs.prTriggers.form.roundsHint':
    'Lượt mới bắt đầu khi đã qua số phút chờ mà không có commit nào (từ 1 đến 1440) và lượt trước đã xong, tối đa số lượt này (từ 1 đến 20)',
  'jobs.prTriggers.form.promptLabel': 'Prompt',
  'jobs.prTriggers.form.promptHint':
    'Termote thay mỗi biến dưới đây bằng thông tin của pull request. Muốn viết dấu ngoặc nhọn thì gõ {{ hoặc }}.',
  'jobs.prTriggers.form.vars': 'Biến',
  'jobs.prTriggers.form.insertVar': 'Chèn {name}',
  'jobs.prTriggers.form.var.pr': 'số của pull request',
  'jobs.prTriggers.form.var.head': 'commit mới nhất (40 ký tự)',
  'jobs.prTriggers.form.var.head7': 'commit mới nhất, dạng ngắn',
  'jobs.prTriggers.form.var.repo': 'repository, dạng owner/name',
  'jobs.prTriggers.form.var.base': 'nhánh mà pull request nhắm vào',
  'jobs.prTriggers.form.var.author': 'login của tác giả',
  'jobs.prTriggers.form.var.round': 'số lượt: 1, rồi 2 sau khi có commit mới',
  'jobs.prTriggers.form.var.url': 'đường dẫn trên GitHub',
  'jobs.prTriggers.form.preview': 'Xem trước, với pull request #42',
  'jobs.prTriggers.form.branchHint':
    'Mỗi việc tạo một worktree từ {base}, đặt tên bằng tên này thêm số pull request, số lượt và mã việc: {example}',
  'jobs.prTriggers.form.branchNone':
    'Để trống: mỗi việc chạy trong checkout chính của repository, không chạy trong worktree nào khác',
  'jobs.prTriggers.form.setupRisk':
    'Thiết lập có thể chép bí mật, như file .env, vào worktree, nơi agent đọc nội dung do người khác viết',
  'jobs.prTriggers.form.riskReads':
    'Agent đọc pull request và các bình luận, những nội dung người ngoài nhóm bạn cũng viết được',
  'jobs.prTriggers.form.riskRuns':
    'Nếu agent checkout pull request, chạy test hay build của pull request, thì agent đang chạy code của tác giả',
  'jobs.prTriggers.form.riskSecrets':
    'Thiết lập worktree có thể chép bí mật, như file .env, vào nơi agent đọc những nội dung đó',
  'jobs.prTriggers.form.riskAuthors': 'Chỉ ghi tên những tác giả bạn tin',
  'jobs.prTriggers.form.approves':
    'Lưu là duyệt: với mỗi pull request mới của các tác giả này vào nhánh này, Termote thêm một việc và khởi động agent với prompt và chế độ này, khi Tự động đang bật.',
  'jobs.prTriggers.form.approvesReviewers':
    'Lưu là duyệt: với mỗi pull request mới của các tác giả này vào nhánh này mà có nhờ một trong những người này review, Termote thêm một việc và khởi động agent với prompt và chế độ này, khi Tự động đang bật.',
  'jobs.prTriggers.form.invalid': 'Không hợp lệ: {reason}',
  'jobs.prTriggers.form.noRepo':
    'Trigger đọc pull request của một repository git: hãy chọn một workspace đang mở',
  'jobs.prTriggers.form.authorsInvalid': 'Hãy nhập từ 1 đến 50 login GitHub',
  'jobs.prTriggers.form.roundsInvalid':
    'Số phút chờ là số nguyên từ 1 đến 1440, số lượt từ 1 đến 20',
  'jobs.prTriggers.form.changed':
    'Trigger này đã đổi trong lúc bạn sửa. Phần bạn sửa vẫn còn; trigger hiện giờ như sau:',
  'jobs.prTriggers.form.changedOn': 'đang bật',
  'jobs.prTriggers.form.changedOff': 'đang tắt',
  'jobs.prTriggers.form.changedReplace': 'Giữ bản của tôi để lưu đè',
  'jobs.prTriggers.form.save': 'Lưu và duyệt',
  'jobs.chain.switch': 'Chạy ngay khi việc trước qua kiểm tra',
  'jobs.chain.switchHint':
    'Việc này bắt đầu từ đúng commit đã đạt, không đợi bạn đánh dấu việc trước là xong',
  'jobs.chain.open': 'Duyệt cả chuỗi',
  'jobs.chain.openFor': 'Duyệt cả chuỗi của {title}',
  'jobs.chain.count_other': '{count} việc',
  'jobs.chain.title': 'Duyệt cả chuỗi',
  'jobs.chain.intro':
    'Các việc này chờ nhau và bắt đầu theo thứ tự dưới đây. Bạn duyệt đúng những gì mỗi việc hiện ở đây',
  'jobs.chain.repo': 'Repository: {path}',
  'jobs.chain.allSwitch': 'Chạy tiếp khi qua kiểm tra',
  'jobs.chain.allSwitchHint':
    'Mỗi việc đều được kiểm tra, việc sau bắt đầu từ commit đã đạt của việc trước. Không ai đọc kết quả ở giữa chuỗi. Khi tắt, một việc chỉ bắt đầu sau khi bạn đánh dấu các việc trước là xong',
  'jobs.chain.noCheck':
    'Repository chưa có lệnh kiểm tra nên chưa thể chạy tiếp theo kết quả kiểm tra',
  'jobs.chain.noCheckOpen': 'Thêm lệnh kiểm tra',
  'jobs.chain.noWorktree':
    'Việc này không có worktree nên không chạy tiếp theo kết quả kiểm tra được: nó chờ đến khi các việc trước xong',
  'jobs.chain.afterCheck': 'Bắt đầu khi các việc này qua kiểm tra: {names}',
  'jobs.chain.afterDone':
    'Bắt đầu khi các việc này xong: {names}. Orchestrator có thể đổi thứ tự này mà không cần hỏi lại bạn',
  'jobs.chain.checked': 'Được kiểm tra khi agent làm xong',
  'jobs.chain.approve_other': 'Duyệt {count} việc',
  'jobs.chain.risky_other': '{count} việc nới quyền hoặc có lệnh kiểm tra',
  'jobs.chain.blocked':
    'Cả chuỗi phải được duyệt cùng lúc, nhưng những việc dưới đây chưa duyệt được:',
  'jobs.chain.blockedJob': '{title}: {reason}',
  'jobs.chain.derived':
    'Việc này do một lịch hoặc trigger tạo ra nên được duyệt cùng lịch hoặc trigger đó, không duyệt ở đây',
  'jobs.chain.changed':
    'Chuỗi đã đổi trong lúc bạn đọc. Hãy đọc lại các việc ở trên rồi mới duyệt',
  'jobs.chain.changedRead': 'Tôi đã đọc lại',
  'jobs.chain.keptFrom':
    'Bắt đầu từ kết quả của cả những việc nay đã bị xóa: {shas}',
  'jobs.chain.tooMany': 'Mỗi lần duyệt được nhiều nhất {most} việc',
  'jobs.chain.allApproved': 'Mọi việc ở đây đã được duyệt hoặc đã bắt đầu',
  'jobs.chain.none': 'Chuỗi này không còn việc nào cần làm',
  'jobs.chain.onMachine': 'Agent của các việc này sẽ chạy trên {machine}',
  'jobs.chain.startedFrom': 'Bắt đầu từ {sha}, kết quả của {title}',
  'jobs.chain.let': 'Cho việc sau chạy tiếp',
  'jobs.chain.letWhy_other':
    'Có {count} việc đang đợi bạn: kết quả hiện giờ của việc này chưa đạt lần kiểm tra nào',
  'jobs.chain.letWhyUnread_other':
    'Có {count} việc đang đợi bạn: Termote không xác định được kết quả kiểm tra của việc này còn đúng không',
  'jobs.chain.letTitle': 'Cho việc sau chạy tiếp?',
  'jobs.chain.letText':
    'Việc này sẽ được đánh dấu là xong dù chưa đạt kiểm tra. Các việc dưới đây chạy tiếp từ nhánh của nó như hiện giờ. Mỗi việc bắt đầu khi đã được duyệt và không còn chờ gì khác:',
  'jobs.chain.letTextPassed':
    'Việc này sẽ được đánh dấu là xong dù lần kiểm tra đã đạt không còn đúng với kết quả hiện giờ. Các việc dưới đây chạy tiếp từ nhánh của nó như hiện giờ, hoặc từ commit đã đạt nếu worktree không còn. Mỗi việc bắt đầu khi đã được duyệt và không còn chờ gì khác:',
  'jobs.chain.letTextUnread':
    'Việc này sẽ được đánh dấu là xong dù Termote không xác định được kết quả kiểm tra còn đúng không. Các việc dưới đây chạy tiếp từ nhánh của nó như hiện giờ, hoặc từ commit đã đạt nếu worktree không còn. Mỗi việc bắt đầu khi đã được duyệt và không còn chờ gì khác:',
  'jobs.chain.letTextNoTree':
    'Việc này sẽ được đánh dấu là xong. Nó không có worktree nên Termote không biết kết quả nằm ở commit nào: mỗi việc dưới đây bắt đầu từ nhánh gốc của chính mình và có thể thiếu phần chưa merge của việc này. Mỗi việc bắt đầu khi đã được duyệt và không còn chờ gì khác:',
  'jobs.wait.done': 'Đang chờ {title} xong',
  'jobs.wait.failed':
    '{title} thất bại hoặc đã bị bỏ: bạn cần quyết định làm gì tiếp',
  'jobs.wait.check': 'Đang chờ kết quả kiểm tra của {title}',
  'jobs.wait.check_failed':
    '{title} chưa đạt kiểm tra: xem kết quả rồi cho việc sau chạy tiếp',
  'jobs.wait.user':
    '{title} chưa được kiểm tra: đang đợi bạn cho việc sau chạy tiếp',
  'jobs.wait.merge':
    'Đang đợi bạn merge {title}: chưa có commit nào chứa đủ kết quả của các việc trước. Nếu đã squash merge, hãy tắt “Chạy ngay khi việc trước qua kiểm tra”',
  'jobs.wait.changed':
    '{title} đã thay đổi sau khi đạt kiểm tra: cần kiểm tra lại, hoặc bạn cho việc sau chạy tiếp từ kết quả hiện giờ',
  'jobs.wait.unread':
    'Termote hiện không đọc được agent hoặc worktree của {title} nên không biết kết quả kiểm tra còn đúng không',
  'jobs.wait.repo':
    'Commit đã đạt của {title} không có trong repository của việc này, và Termote không lưu nó thuộc repository nào: hãy bỏ {title} khỏi danh sách việc phải chờ, hoặc tắt “Chạy ngay khi việc trước qua kiểm tra”',
  'jobs.wait.removed': 'một việc đã bị xóa',
  'jobs.card.checkPassed': 'Đã qua kiểm tra',
  'jobs.card.checkFailed': 'Chưa đạt kiểm tra',
  'jobs.card.checkStopped': 'Kiểm tra đã dừng',
  'jobs.run.baseMissing':
    'Termote đã dừng: commit mà việc này cần làm tiếp không còn trong repository',
  'jobs.run.branchExists':
    'Termote đã dừng: đã có nhánh trùng tên. Xóa hoặc đổi tên nhánh đó, hoặc đặt nhánh khác cho việc này, rồi bấm Thử lại',
  'jobs.run.baseOther':
    'Termote đã dừng: worktree không bắt đầu ở commit của việc trước. Xem lại nhánh vừa tạo rồi bấm Thử lại',
} satisfies Translation<typeof en>
