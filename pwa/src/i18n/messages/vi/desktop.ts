import type en from '../en/desktop'
import type { Translation } from '../types'

export default {
  'desktop.signIn.title': 'Đăng nhập Termote cho ứng dụng này',
  'desktop.signIn.codeHint':
    'Chạy lệnh này trên máy đang chạy Termote, rồi nhập mã mà lệnh in ra:',
  'desktop.signIn.code': 'Mã ghép cặp',
  'desktop.signIn.passwordHint':
    'Hoặc đăng nhập bằng mật khẩu bạn đã đặt. Termote không lưu mật khẩu nên không xem lại được; nếu quên, hãy đặt mật khẩu mới trong terminal trên máy đó bằng termote restart --password-stdin.',
  'desktop.signIn.username': 'Tên đăng nhập',
  'desktop.signIn.password': 'Mật khẩu',
  'desktop.signIn.usePassword': 'Dùng mật khẩu',
  'desktop.signIn.useCode': 'Dùng mã ghép cặp',
  'desktop.signIn.submit': 'Đăng nhập',
  'desktop.signIn.busy': 'Đang đăng nhập…',
  'desktop.signIn.error.wrong': 'Mã hoặc mật khẩu không đúng.',
  'desktop.signIn.error.busy':
    'Bạn đã thử quá nhiều lần. Hãy chờ một phút rồi thử lại.',
  'desktop.signIn.error.conflict':
    'Mã này đã được dùng. Hãy tạo mã mới rồi thử lại.',
  'desktop.signIn.error.unavailable':
    'Termote này không hỗ trợ ghép cặp thiết bị. Hãy đăng nhập bằng mật khẩu.',
  'desktop.signIn.error.unreachable': 'Hiện không kết nối được tới Termote.',
  'desktop.signIn.error.failed': 'Đăng nhập không thành công. Hãy thử lại.',
  'desktop.signIn.auto.running': 'Đang ghép cặp ứng dụng này với Termote…',
  'desktop.signIn.auto.button': 'Ghép cặp tự động',
  'desktop.signIn.auto.manual': 'Hoặc tự đăng nhập:',
  'desktop.signIn.auto.other': 'Đăng nhập cách khác',
  'desktop.signIn.auto.error.auto_signed_out':
    'Ứng dụng này đã bị đăng xuất khỏi Termote trên {target}.',
  'desktop.signIn.auto.error.auto_old':
    'Termote trên {target} quá cũ nên ứng dụng không tự ghép cặp được. Hãy cập nhật (termote update), hoặc đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_refused':
    'Termote trên {target} không tạo được mã ghép: {message}',
  'desktop.signIn.auto.error.auto_container':
    'Mã ghép do Termote trên {target} tạo sẽ dành cho container của nó, không phải server mà ứng dụng này đang kết nối. Hãy đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_wait':
    'Ứng dụng vừa thử ghép cặp. Chờ một chút rồi thử lại, hoặc đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_limit':
    'Ứng dụng đã hết lượt tự ghép cặp cho lần chạy này. Hãy khởi động lại ứng dụng để thử tiếp, hoặc đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_too_many_devices':
    'Termote trên {target} đã có quá nhiều thiết bị ghép cặp. Hãy thu hồi một thiết bị (termote devices) rồi thử lại.',
  'desktop.signIn.auto.error.auto_too_many_codes':
    'Termote trên {target} đang có quá nhiều mã ghép chưa dùng. Hãy chờ 5 phút, hoặc đăng nhập bên dưới.',
  'desktop.update.server': 'Đang cập nhật server',
  'desktop.update.app': 'Đang tải v{version}',
  'desktop.update.cancelling': 'Đang hủy…',
  'desktop.update.ready': 'Bản v{version} đã sẵn sàng',
  'desktop.update.restart': 'Khởi động lại',
  'desktop.update.onQuit': 'Hoặc bản mới sẽ được cài khi bạn thoát Termote',
  'desktop.update.restarting': 'Đang khởi động lại…',
  'desktop.update.failed': 'Cập nhật không hoàn tất',
  'desktop.update.details': 'Chi tiết',
  'desktop.update.cancel': 'Hủy tải xuống',
  'desktop.update.hide': 'Ẩn',
  'desktop.update.dismiss': 'Đóng',
  'desktop.update.progress': 'Cập nhật',
  'desktop.update.label': 'Cập nhật: {summary}',
  'desktop.nextWaiting.none': 'Không có agent nào đang chờ',
} satisfies Translation<typeof en>
