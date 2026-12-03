import type en from '../en/desktop'
import type { Translation } from '../types'

export default {
  'desktop.signIn.title': 'Đăng nhập ứng dụng này vào termote',
  'desktop.signIn.codeHint':
    'Chạy lệnh này trên máy đang chạy termote, rồi nhập mã nó in ra:',
  'desktop.signIn.code': 'Mã ghép',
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
    'termote này không ghép cặp thiết bị được: hãy đăng nhập bằng mật khẩu.',
  'desktop.signIn.error.unreachable': 'Hiện không kết nối được tới termote.',
  'desktop.signIn.error.failed': 'Đăng nhập không thành công. Hãy thử lại.',
} satisfies Translation<typeof en>
