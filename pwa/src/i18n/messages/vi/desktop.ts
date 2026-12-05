import type en from '../en/desktop'
import type { Translation } from '../types'

export default {
  'desktop.signIn.title': 'Đăng nhập ứng dụng này vào Termote',
  'desktop.signIn.codeHint':
    'Chạy lệnh này trên máy đang chạy Termote, rồi nhập mã nó in ra:',
  'desktop.signIn.code': 'Mã ghép cặp',
  'desktop.signIn.passwordHint':
    'Hoặc đăng nhập bằng mật khẩu: lệnh termote show-password trên máy đó sẽ in ra.',
  'desktop.signIn.username': 'Tên đăng nhập',
  'desktop.signIn.password': 'Mật khẩu',
  'desktop.signIn.usePassword': 'Dùng mật khẩu',
  'desktop.signIn.useCode': 'Dùng mã ghép',
  'desktop.signIn.submit': 'Đăng nhập',
  'desktop.signIn.busy': 'Đang đăng nhập…',
  'desktop.signIn.error.wrong': 'Mã hoặc mật khẩu không đúng.',
  'desktop.signIn.error.busy': 'Thử quá nhiều lần. Chờ một phút rồi thử lại.',
  'desktop.signIn.error.conflict':
    'Mã này đã được dùng. Hãy tạo mã mới rồi thử lại.',
  'desktop.signIn.error.unavailable':
    'Termote này không ghép cặp thiết bị được: hãy đăng nhập bằng mật khẩu.',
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
    'Termote trên {target} sẽ ghép cặp với container của nó, không phải server mà ứng dụng này kết nối tới. Hãy đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_wait':
    'Ứng dụng vừa thử ghép cặp. Chờ một chút rồi thử lại, hoặc đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_limit':
    'Ứng dụng đã tự ghép cặp đủ số lần cho phép đến khi khởi động lại. Hãy khởi động lại ứng dụng để thử tiếp, hoặc đăng nhập bên dưới.',
  'desktop.signIn.auto.error.auto_too_many_devices':
    'Termote trên {target} đã có quá nhiều thiết bị ghép cặp. Hãy thu hồi một thiết bị (termote devices) rồi thử lại.',
  'desktop.signIn.auto.error.auto_too_many_codes':
    'Trên {target} đang có quá nhiều mã ghép chờ dùng. Chờ 5 phút, hoặc đăng nhập bên dưới.',
} satisfies Translation<typeof en>
