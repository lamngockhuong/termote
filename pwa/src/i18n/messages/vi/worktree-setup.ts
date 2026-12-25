import type en from '../en/worktree-setup'
import type { Translation } from '../types'

export default {
  'worktree.open': 'Thiết lập worktree',
  'worktree.sheet.title': 'Thiết lập worktree',
  'worktree.sheet.repo': 'Repo <name></name>',
  'worktree.sheet.reading': 'Đang đọc thiết lập worktree…',
  'worktree.sheet.intro':
    'Áp dụng cho mọi worktree Termote tạo trong repo này: chép và tạo symlink cho các file trước, rồi chạy các lệnh thiết lập trong worktree. Các lệnh dọn dẹp chạy trước khi Termote xóa worktree.',
  'worktree.sheet.readOnly':
    'Thiết lập này do một bản Termote mới hơn lưu. Hãy cập nhật Termote trên máy này để sửa.',
  'worktree.sheet.noGrant':
    'Chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép có toàn quyền mới sửa được thiết lập này.',
  'worktree.sheet.herdrPlugin':
    'Plugin lamngockhuong.worktree-setup đang bật trong Herdr: nó cũng chạy ở mọi worktree mới.',
  'worktree.sheet.herdrRepoConfig':
    'Repo này có file .herdr-worktree.toml, nên các lệnh có thể chạy hai lần.',
  'worktree.sheet.save': 'Lưu',
  'worktree.sheet.saved': 'Đã lưu thiết lập worktree',
  'worktree.sheet.removeSetup': 'Xóa thiết lập',
  'worktree.sheet.removeTitle': 'Xóa thiết lập worktree của {repo}?',
  'worktree.sheet.removeBody':
    'Worktree mới sẽ không được chép file, tạo liên kết hay chạy lệnh nào. Worktree đã tạo vẫn giữ nguyên những gì đang có.',
  'worktree.sheet.removed': 'Đã xóa thiết lập worktree',
  'worktree.sheet.failed': 'Không lưu được thiết lập worktree',
  'worktree.sheet.fixFirst': 'Hãy sửa các mục được đánh dấu trước',
  'worktree.sheet.problems':
    'Server từ chối vài mục, đã được đánh dấu bên dưới',
  'worktree.sheet.conflict':
    'Một thiết bị khác vừa sửa thiết lập này. Hãy so sánh rồi chọn bản muốn giữ.',
  'worktree.sheet.conflictGone':
    'Một thiết bị khác vừa xóa thiết lập này. Bạn có thể lưu lại bản của mình hoặc để nguyên như đã xóa.',
  'worktree.sheet.keepMine': 'Giữ bản của bạn',
  'worktree.sheet.useTheirs': 'Dùng bản đã lưu',
  'worktree.sheet.theirs': 'Bản đã lưu',
  'worktree.sheet.mine': 'Bản của bạn',
  'worktree.field.copy': 'File cần chép',
  'worktree.field.copyHelp':
    'Chép từ checkout chính khi worktree chưa có, ví dụ .env.local. Đường dẫn tính từ thư mục checkout.',
  'worktree.field.symlink': 'Symlink',
  'worktree.field.symlinkHelp':
    'Symlink tới file hoặc thư mục của checkout chính, ví dụ node_modules.',
  'worktree.field.symlinkWarning':
    'Qua symlink, agent làm việc trong worktree có thể sửa file của checkout chính.',
  'worktree.field.symlinkInstalled':
    'Một lệnh thiết lập cài package vào {items}: vì là symlink, lệnh này sẽ thay dependency của checkout chính bằng dependency của nhánh mới. pnpm dùng store chung nên cài riêng trong từng worktree rất nhẹ; hãy cân nhắc không symlink thư mục này.',
  'worktree.field.setup': 'Lệnh thiết lập',
  'worktree.field.setupHelp':
    'Chạy lần lượt trong worktree mới, qua shell. Các lệnh phải chạy lại được an toàn, vì nút Chạy lại thiết lập sẽ chạy chúng thêm lần nữa.',
  'worktree.field.teardown': 'Lệnh dọn dẹp',
  'worktree.field.teardownHelp':
    'Chạy trong worktree trước khi Termote xóa nó. Hãy viết lệnh sao cho chạy hai lần vẫn an toàn; lệnh dọn dẹp có lỗi cũng không chặn việc xóa worktree.',
  'worktree.field.commandsWarning':
    'Lệnh chạy mã của nhánh với quyền của bạn. Với nhánh không rõ nguồn gốc, nên thêm cờ như --ignore-scripts (npm ci --ignore-scripts).',
  'worktree.field.check': 'Lệnh kiểm tra',
  'worktree.field.checkHelp':
    'Chạy lần lượt trong worktree của việc có bật kiểm tra, khi agent báo đã làm xong, ví dụ pnpm test. Mọi lệnh phải có mã thoát 0. Các worktree khác không chạy những lệnh này.',
  'worktree.field.checkWarning':
    'Các lệnh này chạy đúng những gì agent vừa viết, kể cả test và script, với quyền của bạn và không có ai theo dõi.',
  'worktree.field.setupTimeout': 'Giới hạn thời gian thiết lập (phút, 1–60)',
  'worktree.field.teardownTimeout': 'Giới hạn thời gian dọn dẹp (phút, 1–30)',
  'worktree.field.checkTimeout': 'Giới hạn thời gian kiểm tra (phút, 1–60)',
  'worktree.field.none': 'Chưa có mục nào',
  'worktree.field.addPlaceholderPath': 'Một đường dẫn, ví dụ .env.local',
  'worktree.field.addPlaceholderCommand': 'Một lệnh, ví dụ pnpm install',
  'worktree.field.addLabel': 'Thêm vào {field}',
  'worktree.field.add': 'Thêm',
  'worktree.field.remove': 'Bỏ {item}',
  'worktree.field.up': 'Đưa {item} lên trên',
  'worktree.field.down': 'Đưa {item} xuống dưới',
  'worktree.field.path': 'Các lệnh chạy với PATH này',
  'worktree.field.copyPath': 'Sao chép PATH',
  'worktree.field.pathCopied': 'Đã sao chép',
  'worktree.field.pathCopyFailed': 'Không sao chép được',
  'worktree.suggest.button': 'Gợi ý file bị git bỏ qua',
  'worktree.suggest.filter': 'Lọc file bị git bỏ qua',
  'worktree.suggest.reading': 'Đang đọc các file bị git bỏ qua…',
  'worktree.suggest.none': 'Không tìm thấy file nào bị git bỏ qua',
  'worktree.suggest.truncated':
    'Còn nhiều file hơn số đang hiện: hãy lọc để thu hẹp danh sách',
  'worktree.suggest.failed': 'Không đọc được các file bị git bỏ qua',
  'worktree.suggest.hint': 'Đánh dấu một file để chép nó vào mọi worktree mới',
  'worktree.check.empty': 'Còn trống',
  'worktree.check.tooLong': 'Quá dài',
  'worktree.check.hidden': 'Có ký tự điều khiển hoặc ký tự ẩn',
  'worktree.check.badChar': 'Có ký tự \\ hoặc :',
  'worktree.check.absolute': 'Hãy dùng đường dẫn tính từ thư mục checkout',
  'worktree.check.emptyPart': 'Có một đoạn đường dẫn trống hoặc chỉ là dấu .',
  'worktree.check.outside': 'Trỏ ra ngoài thư mục checkout (..)',
  'worktree.check.git': 'Nằm trong .git',
  'worktree.check.oneLine': 'Chỉ được viết trên một dòng',
  'worktree.check.spaces':
    'Có khoảng trắng lạ (không phải dấu cách thường) hoặc hơn 8 dấu cách liền nhau',
  'worktree.check.twice': 'Bị trùng',
  'worktree.check.tooMany': 'Quá nhiều mục',
  'worktree.check.range': 'Nằm ngoài khoảng cho phép',
  'worktree.check.overlap':
    'Nằm trong một mục chép hoặc symlink khác, hoặc chứa một mục như vậy',
  'worktree.check.server': 'Server từ chối mục này',
  'worktree.proposal.bar': 'Agent đề xuất thiết lập worktree cho {repo}',
  'worktree.proposal.barMachine':
    'Agent trên {machine} đề xuất thiết lập worktree cho {repo}',
  'worktree.proposal.onMachine':
    'Thiết lập này dành cho {machine}: các lệnh sẽ chạy trên máy đó.',
  'worktree.proposal.review': 'Xem',
  'worktree.proposal.dismiss': 'Bỏ qua',
  'worktree.proposal.title': 'Thiết lập worktree được đề xuất',
  'worktree.proposal.intro':
    'Bên cạnh thiết lập hiện tại là những gì agent đề xuất. Chưa có gì thay đổi cho tới khi bạn áp dụng. Hãy đọc kỹ từng lệnh: các lệnh sẽ chạy trong worktree của repo này với quyền của bạn.',
  'worktree.proposal.stale':
    'Thiết lập đã thay đổi sau khi agent đề xuất. Hãy nhờ agent đề xuất lại.',
  'worktree.proposal.gone': 'Đề xuất này đã bị thay thế hoặc đã hết hạn.',
  'worktree.proposal.noGrant':
    'Chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép có toàn quyền mới áp dụng được.',
  'worktree.proposal.apply': 'Áp dụng',
  'worktree.proposal.applied': 'Đã áp dụng thiết lập worktree',
  'worktree.proposal.failed': 'Không áp dụng được đề xuất',
  'worktree.proposal.dismissFailed': 'Không bỏ qua được đề xuất',
  'worktree.proposal.reading': 'Đang đọc đề xuất…',
  'worktree.diff.field': 'Mục',
  'worktree.diff.before': 'Hiện tại',
  'worktree.diff.after': 'Đề xuất',
  'worktree.diff.added': 'thêm',
  'worktree.diff.removed': 'bỏ',
  'worktree.diff.minutes': '{n} phút',
  'worktree.run.setup': 'Thiết lập',
  'worktree.run.teardown': 'Dọn dẹp',
  'worktree.run.check': 'Kiểm tra',
  'worktree.run.chip': '{kind}: {state}',
  'worktree.state.running': 'đang chạy',
  'worktree.state.ok': 'xong',
  'worktree.state.okWarnings_other':
    'xong, có cảnh báo ({count} mục bị từ chối)',
  'worktree.state.failed': 'lỗi',
  'worktree.state.failedExit': 'lỗi (mã thoát {code})',
  'worktree.state.timeout': 'hết thời gian chờ',
  'worktree.state.stopped': 'đã dừng',
  'worktree.state.interrupted': 'bị gián đoạn',
  'worktree.run.log': 'Log',
  'worktree.run.setupLogFor': 'Log thiết lập của {name}',
  'worktree.run.teardownLogFor': 'Log dọn dẹp của {name}',
  'worktree.run.rerun': 'Chạy lại thiết lập',
  'worktree.run.rerunFor': 'Chạy lại thiết lập của {name}',
  'worktree.run.rerunNote':
    'Chỉ chép những file còn thiếu; lệnh thiết lập phải chạy lại được an toàn.',
  'worktree.run.rerunStarted': 'Đã bắt đầu chạy lại thiết lập',
  'worktree.run.rerunFailed': 'Không chạy lại được thiết lập',
  'worktree.run.started': 'Đang thiết lập worktree {name}…',
  'worktree.run.ended': 'Worktree {name}: {run}',
  'worktree.remove.teardown_other':
    'Lệnh dọn dẹp sẽ chạy trước (tối đa {count} phút). Bạn có thể đóng hộp thoại này và theo dõi trong danh sách.',
  'worktree.remove.running': 'Đang chạy lệnh dọn dẹp rồi xóa {name}…',
  'worktree.remove.done': 'Đã xóa worktree {name}. {run}',
  'worktree.log.setup': 'Log thiết lập',
  'worktree.log.teardown': 'Log dọn dẹp',
  'worktree.log.check': 'Log kiểm tra',
  'worktree.log.reading': 'Đang đọc log…',
  'worktree.log.empty': 'Log đang trống',
  'worktree.log.failed': 'Không đọc được log',
  'worktree.log.reload': 'Tải lại',
} satisfies Translation<typeof en>
