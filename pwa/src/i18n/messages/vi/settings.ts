import type en from '../en/settings'
import type { Translation } from '../types'

export default {
  'settings.language': 'Ngôn ngữ',
  'settings.languageDesc': 'Tự động theo ngôn ngữ trình duyệt',
  'settings.languageAuto': 'Tự động',
  'settings.takeTour': 'Xem hướng dẫn nhanh',
  'settings.showWelcome': 'Hiện màn hình chào',
  'settings.groups': 'Các nhóm cài đặt',
  'settings.back': 'Quay lại Cài đặt',
  'settings.search': 'Tìm cài đặt',
  'settings.searchEmpty': 'Không tìm thấy cài đặt nào',
  'settings.searchOpenGroup': 'Mở {group}',
  'settings.keywords.style': 'kiểu dáng, giao diện',
  'settings.keywords.accent': 'màu chủ đạo, màu sắc',
  'settings.keywords.markdownStyle':
    'markdown, chat, câu trả lời, tiêu đề, mã, màu sắc, editorial, tinted, colorful, plain',
  'settings.keywords.chatLayout':
    'chat, bố cục, bong bóng, thẻ, cổ điển, timeline, tin nhắn, bước, bubbles, cards, classic',
  'settings.keywords.chatWidth':
    'chat, độ rộng, cột, màn hình rộng, dòng dài, hẹp, rộng, toàn màn hình, narrow, wide, full',
  'settings.keywords.chatRunningChip':
    'chat, chạy nền, lệnh, shell, monitor, workflow, subagent, đang chạy, chip, ô soạn tin, background, run_in_background',
  'settings.keywords.theme': 'nền tối, nền sáng, ban đêm',
  'settings.keywords.colorTheme': 'bảng màu, bộ màu, phối màu',
  'settings.keywords.yourThemes':
    'theme riêng, tự tạo, nhập theme, bảng màu, phối màu, Windows Terminal, JSON',
  'settings.keywords.language': 'tiếng Việt, tiếng Anh, bản dịch',
  'settings.keywords.font': 'font chữ, kiểu chữ',
  'settings.keywords.fontSize': 'phông chữ, font chữ, kích thước chữ',
  'settings.keywords.copyOnSelect': 'clipboard, bôi đen, sao chép, chép',
  'settings.keywords.chatWritingPreview':
    'chat, đang viết, trực tiếp, xem trước, câu trả lời, streaming, preview, Claude Code',
  'settings.keywords.gpuRenderer': 'tăng tốc phần cứng, hiệu năng',
  'settings.keywords.notify': 'thông báo đẩy, cảnh báo',
  'settings.keywords.poll': 'làm mới, tần suất, đồng bộ',
  'settings.keywords.excluded': 'bỏ qua, loại trừ',
  'settings.keywords.data':
    'Xuất và nhập, xuất, nhập, sao lưu, lịch sử lệnh, xóa',
  'settings.keywords.about':
    'Dữ liệu & trợ giúp, trợ giúp, cập nhật, phiên bản, nâng cấp, bản phát hành, màn hình chào, hướng dẫn',
  'settings.keywords.layout': 'phiên, thanh bên, nhóm tab, thanh tiêu đề',
  'settings.keywords.notifications':
    'cảnh báo, huy hiệu, thông báo đẩy, bị kẹt, webhook, ntfy, slack, discord, telegram',
  'settings.keywords.usage': 'giới hạn gói, chi phí, token, ngữ cảnh',
  'settings.keywords.devices':
    'ghép, trình duyệt đã đăng nhập, đăng xuất, ghép cặp lại, người dùng khác, xóa dữ liệu thiết bị',
  'settings.keywords.server':
    'log, tùy chọn khởi động, dịch vụ, backend terminal, chuyển, quay lại, tmux, psmux, Zellij, Herdr, herdr-core, cổng, truy cập web, LAN, Tailscale, Cloudflare Tunnel, header proxy, mật khẩu',
  'settings.keywords.lan':
    'wifi, wi-fi, mạng tin cậy, chặn, thiết bị khác, mạng lạ',
  'settings.cluster.agents': 'Agent',
  'settings.cluster.connections': 'Kết nối',
  'settings.keywords.claudeQuestions':
    'hook, AskUserQuestion, settings.json, trả lời',
  'settings.keywords.automation':
    'tự động điều phối tự chạy duyệt khởi động việc hàng đợi cổng cpu ram bộ nhớ giới hạn gói automation dispatcher',
  'settings.group.appearance': 'Giao diện',
  'settings.group.keyboard': 'Bàn phím',
  'settings.group.shortcuts': 'Phím tắt',
  'settings.group.layout': 'Thanh bên & tab',
  'settings.group.chat': 'Chat',
  'settings.group.notifications': 'Thông báo',
  'settings.group.permissions': 'Quyền',
  'settings.keywords.permissions':
    'chế độ khởi động, chế độ quyền, agents start, điều phối, lập kế hoạch, tự chấp nhận sửa file, tự động, bỏ qua mọi quyền, chỉ đọc, ghi trong workspace, tự duyệt, sandbox',
  'settings.group.agentStart': 'Khởi động agent',
  'settings.keywords.agentStart':
    'tham số bổ sung, tham số khởi động, flags, model',
  'settings.group.usage': 'Mức sử dụng',
  'settings.group.devices': 'Thiết bị & đăng nhập',
  'settings.group.about': 'Giới thiệu',
  'settings.devices.title': 'Thiết bị đã ghép',
  'settings.signins.title': 'Trình duyệt đã đăng nhập',
  'settings.group.templates': 'Mẫu prompt',
  'settings.group.server': 'Termote trên máy này',
  'settings.server.intro':
    'Termote mà ứng dụng này đang kết nối. Ứng dụng sẽ hỏi trước khi Dừng hoặc Khởi động lại, vì mọi thiết bị đang kết nối sẽ mất terminal trong giây lát.',
  'settings.server.running': 'Đang chạy · v{version} · {backend}',
  'settings.server.notRunning': 'Chưa chạy',
  'settings.server.unknown':
    'Ứng dụng không đọc được trạng thái của Termote này.',
  'settings.server.webOn': 'Truy cập web đang bật, cổng {port}',
  'settings.server.webOff': 'Truy cập web đang tắt: không mở cổng TCP',
  'settings.server.start': 'Khởi động',
  'settings.server.stop': 'Dừng',
  'settings.server.restart': 'Khởi động lại',
  'settings.server.working': 'Đang thực hiện…',
  'settings.server.busy':
    'Termote này đang thực hiện một thay đổi khác. Hãy thử lại khi thay đổi đó xong.',
  'settings.server.failed': 'Không thực hiện được: {message}',
  'settings.server.failedPlain': 'Không thực hiện được.',
  'settings.server.done.start': 'Termote đã khởi động.',
  'settings.server.done.stop': 'Termote đã dừng.',
  'settings.server.done.restart': 'Termote đã khởi động lại.',
  'settings.options.intro':
    'Các tùy chọn mà Termote này đang dùng. Mọi thay đổi được áp dụng cùng lúc, chỉ cần khởi động lại một lần; nếu Termote không chạy lại được, ứng dụng sẽ khôi phục tùy chọn cũ.',
  'settings.options.access': 'Truy cập',
  'settings.options.port': 'Cổng',
  'settings.options.web': 'Truy cập web (một cổng TCP)',
  'settings.options.lan': 'Truy cập được từ mạng của bạn (LAN)',
  'settings.options.tailscale': 'Tên Tailscale',
  'settings.options.tailscaleOn': 'Mở qua Tailscale',
  'settings.options.tailscaleHint':
    'Mở qua HTTPS của Tailscale, ví dụ box.tailnet.ts.net. Khi tắt công tắc, tên vẫn được giữ ở đây.',
  'settings.options.cloudflare': 'Tên miền của Cloudflare Tunnel',
  'settings.options.cloudflareOn': 'Dùng Cloudflare Tunnel',
  'settings.options.cloudflareHint':
    'Tên công khai của tunnel bạn chạy, ví dụ term.example.com. Khi tắt công tắc, tên vẫn được giữ ở đây.',
  'settings.options.proxyHeader': 'Header chứa địa chỉ client',
  'settings.options.proxyHeaderOn': 'Đọc địa chỉ client từ header',
  'settings.options.proxyHeaderHint':
    'Chỉ dùng khi đứng sau proxy có đặt header này, ví dụ X-Forwarded-For. Khi tắt công tắc, tên vẫn được giữ ở đây.',
  'settings.options.noAuth': 'Tắt đăng nhập',
  'settings.options.noAuthWarn':
    'Ai vào được cổng này đều điều khiển terminal của bạn mà không cần mật khẩu.',
  'settings.options.backend': 'Backend',
  'settings.options.mux': 'Backend terminal',
  'settings.options.herdrNoAuth': 'Cho herdr chạy khi tắt đăng nhập',
  'settings.options.hcNoAuth': 'Cho herdr-core chạy khi tắt đăng nhập',
  'settings.options.places': 'Place',
  'settings.options.paths': 'Thư mục hiện trong Files',
  'settings.options.onePerLine': 'Mỗi dòng một mục.',
  'settings.options.hosts': 'Host được phép',
  'settings.options.hostsLabel':
    'Các tên khác mà trình duyệt dùng để mở Termote',
  'settings.options.account': 'Tài khoản',
  'settings.options.user': 'Tên đăng nhập',
  'settings.options.localUsers': 'Tài khoản khác trên máy này',
  'settings.options.localUsersHint':
    'Chương trình của các tài khoản này được phép kết nối từ máy này, ví dụ một reverse proxy. Mỗi dòng một mục.',
  'settings.options.fresh': 'Đặt mật khẩu mới',
  'settings.options.passwordMode': 'Mật khẩu mới',
  'settings.options.passwordGenerate': 'Tạo ngẫu nhiên',
  'settings.options.passwordOwn': 'Tự nhập',
  'settings.options.passwordGeneratedHint':
    'Termote tạo một mật khẩu ngẫu nhiên và không hiện lại, vì Termote không lưu mật khẩu. Muốn dùng mật khẩu để đăng nhập thì hãy chọn Tự nhập.',
  'settings.options.password': 'Mật khẩu',
  'settings.options.passwordConfirm': 'Nhập lại mật khẩu',
  'settings.options.passwordShort': 'Ít nhất {min} ký tự.',
  'settings.options.passwordMismatch': 'Hai mật khẩu không khớp.',
  'settings.options.apply': 'Áp dụng và khởi động lại',
  'settings.options.pending_one': '{count} thay đổi chưa áp dụng',
  'settings.options.pending_other': '{count} thay đổi chưa áp dụng',
  'settings.options.revert': 'Hoàn tác: {label}',
  'settings.options.webOff':
    'Đang tắt: chỉ máy tính này vào được Termote, nên không bật được LAN, Tailscale hay Cloudflare.',
  'settings.options.cloudflareHeld': 'Không dùng được khi đã tắt đăng nhập.',
  'settings.options.noAuthHeld': 'Hãy tắt Cloudflare Tunnel trước.',
  'settings.options.herdrNoAuthNeeded':
    'Bật mục này để chạy herdr khi tắt đăng nhập.',
  'settings.options.hcNoAuthNeeded':
    'Bật mục này để chạy herdr-core khi tắt đăng nhập.',
  'settings.options.reset': 'Hoàn tác',
  'settings.options.badPort': 'Cổng phải là số từ 1 đến 65535.',
  'settings.options.nameEmpty': 'Hãy nhập tên hoặc tắt công tắc.',
  'settings.options.badHost': 'Đây không phải là tên miền hợp lệ.',
  'settings.options.badHeader': 'Đây không phải là tên header hợp lệ.',
  'settings.options.applied': 'Termote đang chạy với tùy chọn mới.',
  'settings.options.appliedPaired':
    'Termote đang chạy với tùy chọn mới. Các thiết bị đã ghép phải ghép lại; ứng dụng này đã tự ghép lại.',
  'settings.options.appliedNotPaired':
    'Termote đang chạy với tùy chọn mới, nhưng ứng dụng này không tự ghép lại được ({code}): hãy ghép từ màn hình đăng nhập.',
  'settings.options.old':
    'Termote này quá cũ nên không đổi được tùy chọn từ ứng dụng. Hãy cập nhật trước.',
  'settings.options.openUpdates': 'Mở Giới thiệu',
  // Settings > Devices & sign-in > Pair a device in the desktop app
  // (components/phone-section.tsx)
  'settings.phone.intro':
    'Chọn một địa chỉ mà thiết bị kia vào được, rồi quét mã QR để ghép. Ứng dụng sẽ hỏi trước khi tạo mã.',
  'settings.phone.notRunning': 'Termote chưa chạy: hãy khởi động nó trước.',
  'settings.phone.noAddress':
    'Chưa thiết bị nào khác vào được Termote này vì nó chỉ nhận kết nối từ chính máy tính này. Hãy mở nó qua Tailscale hoặc Cloudflare Tunnel trong mục Termote trên máy này.',
  'settings.phone.openOptions': 'Mở Termote trên máy này',
  'settings.phone.wslNat':
    'Termote chạy trong WSL ở chế độ NAT, điện thoại không vào được. Hãy chuyển WSL sang chế độ mirrored (networkingMode=mirrored trong .wslconfig), khởi động lại WSL rồi quay lại đây.',
  'settings.phone.wslNatLink': 'Cách bật chế độ mirrored',
  'settings.phone.wslNatSome':
    'Đã bỏ qua các địa chỉ mạng LAN: WSL đang ở chế độ NAT, điện thoại không vào được.',
  'settings.phone.hidden_one':
    'Đã ẩn {count} địa chỉ của mạng ảo (Docker, máy ảo, VPN).',
  'settings.phone.hidden_other':
    'Đã ẩn {count} địa chỉ của mạng ảo (Docker, máy ảo, VPN).',
  'settings.phone.address': 'Địa chỉ',
  'settings.phone.firewall':
    'Điện thoại phải ở cùng mạng. Nếu điện thoại không mở được, có thể tường lửa của máy tính này đang chặn cổng.',
  'settings.phone.kind.lan': 'Mạng của bạn',
  'settings.phone.kind.lanOn': 'Mạng của bạn · {iface}',
  'settings.phone.kind.tailnet': 'Địa chỉ Tailscale',
  'settings.phone.kind.tailnetOn': 'Địa chỉ Tailscale · {iface}',
  'settings.phone.kind.tailscale': 'Tailscale',
  'settings.phone.kind.cloudflare': 'Cloudflare Tunnel',
  'settings.phone.how': 'Cách điện thoại đăng nhập',
  'settings.phone.howPair': 'Ghép thiết bị',
  'settings.phone.howPlain': 'Chỉ link',
  'settings.phone.noAuth':
    'Đăng nhập đang tắt: link mở Termote mà không cần mật khẩu.',
  'settings.phone.plainQr': 'Mã QR của địa chỉ',
  'settings.phone.plainHint':
    'Khi đó điện thoại đăng nhập bằng mật khẩu bạn đã đặt. Termote không lưu mật khẩu nên không hiện được. Ghép thiết bị an toàn hơn: có thể đăng xuất riêng từng thiết bị đã ghép.',
  'settings.phone.scan': 'Quét bằng điện thoại, hoặc mở link trên điện thoại.',
  'settings.phone.fullWarn':
    'Ai quét được mã này sẽ gõ được vào mọi terminal và sửa được file của bạn như chính bạn. Chỉ cho điện thoại của chính bạn quét.',
  'settings.phone.namePlaceholder': 'Điện thoại',
  'settings.phone.make': 'Tạo mã QR',
  'settings.phone.error.not_full':
    'Ứng dụng này đang đăng nhập dưới dạng thiết bị chỉ xem, nên không được tạo mã. Hãy ghép lại ứng dụng với toàn quyền trước.',
  'settings.phone.error.signed_out':
    'Ứng dụng này chưa đăng nhập vào Termote. Hãy đăng nhập trước.',
  'settings.phone.error.signin_off':
    'Đăng nhập đang tắt: không có mã nào để tạo.',
  'settings.phone.error.busy':
    'Ứng dụng đang chờ bạn trả lời một hộp thoại. Hãy trả lời hộp thoại đó trước.',
  'settings.phone.error.limit':
    'Vừa tạo quá nhiều mã. Đợi vài phút rồi thử lại.',
  'settings.phone.error.container':
    'Ở máy đó Termote chạy trong container: hãy tạo mã trong terminal bằng termote pair.',
  'settings.group.data': 'Dữ liệu',

  'settings.style': 'Kiểu giao diện',
  'settings.styleDesc': 'Đổi ngay khi chọn.',
  'settings.style.neutral': 'Trung tính',
  'settings.style.terminal': 'Terminal',
  'settings.style.native': 'Theo hệ thống',
  'settings.lightTheme': 'Theme sáng',
  'settings.darkTheme': 'Theme tối',
  'settings.colorTheme.auto': 'Theo kiểu giao diện',
  'settings.colorTheme.inUse': 'Đang dùng',
  'settings.colorTheme.whenLight': 'Hiện khi ứng dụng ở chế độ sáng',
  'settings.colorTheme.whenDark': 'Hiện khi ứng dụng ở chế độ tối',
  'settings.colorTheme.licenses': 'Nguồn và giấy phép',
  'settings.yourThemes': 'Theme của bạn',
  'settings.yourThemesDesc':
    'Nhập theme của Termote hoặc bảng màu Windows Terminal. Theme của bạn chỉ được lưu trong trình duyệt này.',
  'settings.themes.importFile': 'Nhập từ file…',
  'settings.themes.fileLabel': 'File theme để nhập',
  'settings.themes.paste': 'Dán JSON',
  'settings.themes.pasteLabel': 'Theme dạng JSON',
  'settings.themes.preview': 'Xem trước',
  'settings.themes.sample': 'Tải file mẫu',
  'settings.themes.more': 'Xem thêm theme',
  'settings.themes.format': 'Định dạng file',
  'settings.themes.list': 'Theme của bạn trong trình duyệt này',
  'settings.themes.export': 'Xuất {name}',
  'settings.themes.delete': 'Xóa {name}',
  'settings.themes.deleteTitle': 'Xóa {name}?',
  'settings.themes.deleteBody':
    'Xóa rồi thì không lấy lại được. Hãy xuất theme trước nếu muốn giữ một bản.',
  'settings.themes.deleteInUse':
    'Theme này đang dùng: ứng dụng sẽ trở về màu của kiểu giao diện.',
  'settings.themes.deleteConfirm': 'Xóa',
  'settings.themes.deleted': 'Đã xóa {name}',
  'settings.themes.saved': 'Đã lưu {name}',
  'settings.themes.readFailed': 'Không đọc được file',
  'settings.themes.exportFailed': 'Không lưu được file',
  'settings.themes.storageFailed':
    'Bộ nhớ của trình duyệt đã đầy hoặc bị chặn: chưa có gì thay đổi',
  'settings.themes.partial':
    'Trình duyệt chỉ lưu được một phần thay đổi. Hãy kiểm tra lại theme của bạn và theme của từng chế độ.',
  'settings.themes.full': 'Bạn đã có {max} theme. Hãy xóa bớt một theme trước.',
  'settings.themes.previewTitle': 'Xem trước theme',
  'settings.themes.previewText': 'Chữ chính',
  'settings.themes.previewMuted': 'Chữ phụ',
  'settings.themes.previewButton': 'Nút',
  'settings.themes.fitted':
    'Đã chỉnh các màu này sáng hoặc đậm hơn cho dễ đọc: {colors}',
  'settings.themes.faint': 'Khó đọc trên nền tối: {colors}',
  'settings.themes.usedDark': 'Ứng dụng sẽ dùng theme này ở chế độ tối.',
  'settings.themes.usedLight': 'Ứng dụng sẽ dùng theme này ở chế độ sáng.',
  'settings.themes.usedBoth':
    'Ứng dụng sẽ dùng theme này ở cả chế độ sáng và tối.',
  'settings.themes.replaces':
    'Bạn đã có theme tên {name}. Nếu bạn lưu, theme này sẽ thay theme đó.',
  'settings.themes.losesLight':
    'Chế độ sáng đang dùng theme đó và sẽ trở về màu của kiểu giao diện.',
  'settings.themes.losesDark':
    'Chế độ tối đang dùng theme đó và sẽ trở về màu của kiểu giao diện.',
  'settings.themes.saveUse': 'Lưu và dùng',
  'settings.themes.replaceUse': 'Thay và dùng',
  'settings.themes.error.tooLarge': 'Nội dung lớn hơn {size} KiB',
  'settings.themes.error.json': 'Đây không phải JSON',
  'settings.themes.error.format':
    'Đây không phải theme của Termote hay bảng màu Windows Terminal',
  'settings.themes.error.version':
    'Theme này là của một bản Termote mới hơn: hãy cập nhật Termote trước',
  'settings.themes.error.name':
    '"name" phải có từ 1 đến {max} ký tự và không có ký tự ẩn',
  'settings.themes.error.noSide': 'Theme cần có "dark", "light" hoặc cả hai',
  'settings.themes.error.missing': 'Thiếu "{field}"',
  'settings.themes.error.color': '"{field}" không phải mã màu như #1a2b3c',
  'settings.themes.error.unknown': 'Theme không có trường "{field}"',
  'settings.themes.error.sideDark': 'Phần "dark" phải có nền tối hơn chữ',
  'settings.themes.error.sideLight': 'Phần "light" phải có nền sáng hơn chữ',
  'settings.themes.error.text':
    'Màu chữ của phần tối quá gần với màu nền: độ tương phản {ratio}:1, cần ít nhất {min}:1',
  'settings.themes.error.ground':
    'Nền của phần sáng quá tối: chữ đen trên nền này chỉ có độ tương phản {ratio}:1, cần ít nhất {min}:1',
  'settings.accent': 'Màu nhấn',
  'settings.accentDesc':
    'Nút, liên kết, mục đang chọn và con trỏ terminal. Khi chọn Theo kiểu giao diện, mỗi kiểu giữ màu riêng của mình.',
  'settings.accentDescTheme':
    'Nút, liên kết, mục đang chọn và con trỏ terminal. Khi chọn Theo theme, màu lấy từ theme đã chọn; chế độ nào không có theme thì giữ màu của kiểu giao diện.',
  'settings.accent.auto': 'Theo kiểu giao diện',
  'settings.accent.autoTheme': 'Theo theme',
  'settings.accent.indigo': 'Chàm',
  'settings.accent.blue': 'Xanh dương',
  'settings.accent.teal': 'Xanh ngọc',
  'settings.accent.green': 'Xanh lá',
  'settings.accent.orange': 'Cam',
  'settings.accent.pink': 'Hồng',
  'settings.accent.violet': 'Tím',
  'settings.markdownStyle': 'Markdown',
  'settings.markdownStyleDesc':
    'Cách hiển thị câu trả lời của agent trong Chat và bản xem trước Markdown trong Files: tiêu đề, danh sách, trích dẫn và mã trong dòng.',
  'settings.markdownStyle.plain': 'Đơn giản',
  'settings.markdownStyle.editorial': 'Điểm nhấn',
  'settings.markdownStyle.tinted': 'Màu nhẹ',
  'settings.markdownStyle.colorful': 'Nhiều màu',
  'settings.chatWidth': 'Độ rộng chat',
  'settings.chatWidthDesc':
    'Trên màn hình rộng, cuộc trò chuyện và ô soạn tin nằm giữa, rộng tối đa theo mức đã chọn. Toàn bộ dùng hết chiều ngang.',
  'settings.chatWidth.narrow': 'Hẹp',
  'settings.chatWidth.default': 'Vừa',
  'settings.chatWidth.wide': 'Rộng',
  'settings.chatWidth.full': 'Toàn bộ',
  'settings.newTabView': 'Tab mới mở ở chế độ',
  'settings.newTabViewDesc':
    'Lần đầu một tab hiện trên thiết bị này, nó mở ở Terminal (mặc định) hoặc Chat. Trên shell trống, Chat cho bạn khởi động Claude Code, Codex hay một agent khác. Tab chưa có Chat lúc mở và pane vừa tách trong một tab vẫn mở ở Terminal. Bạn đổi chế độ xem trên thanh tiêu đề lúc nào cũng được, và tab để ở chế độ nào thì lần sau mở lại đúng chế độ đó',
  'settings.keywords.newTabView':
    'chế độ xem mặc định, chế độ chat, chế độ terminal, phiên mới, thêm tab',
  'settings.chatRunningChip': 'Những gì đang chạy, hiện ở ô soạn tin',
  'settings.chatRunningChipDesc':
    'Trong Chat, một chip cạnh các nút của ô soạn tin cho biết những gì còn đang chạy: các lệnh vẫn chạy nền sau khi lượt trả lời đã xong và các subagent đang làm việc. Chạm vào chip để mở một thẻ ghi tên từng mục và thời gian đã chạy. Khi tắt, một dòng ở cuối cuộc trò chuyện báo còn bao nhiêu lệnh chạy nền, và một dải phía trên ô soạn tin liệt kê các subagent.',
  'settings.shellChat': 'Chạy lệnh từ Chat',
  'settings.shellChatDesc':
    'Trong pane chỉ có shell, ô bắt đầu của Chat có thêm Terminal: những gì bạn gửi sẽ chạy như một lệnh trong pane đó, và Chat hiện output đọc từ màn hình của pane. Chat không gửi gì tới agent. Cần tmux, backend terminal mặc định: với backend khác, Chat không có Terminal',

  'settings.ime': 'Cách gửi chữ từ ô nhập',
  'settings.ime.sendOnly': 'Chỉ gửi chữ',
  'settings.ime.sendOnlyDesc': 'Gửi chữ vào terminal, không nhấn Enter',
  'settings.ime.sendEnter': 'Gửi + Enter',
  'settings.ime.sendEnterDesc': 'Gửi chữ rồi tự nhấn Enter',
  'settings.chatLayout': 'Bố cục Chat',
  'settings.chatLayoutDesc':
    'Cổ điển hiện mọi thứ trên một đường chấm. Thẻ đặt mỗi câu trả lời trên một thẻ. Bong bóng hiện mỗi bước của agent thành một tin nhắn riêng, tiêu đề ghi số bước và những gì agent đã làm',
  'settings.chatLayout.bubbles': 'Bong bóng',
  'settings.chatLayout.cards': 'Thẻ',
  'settings.chatLayout.classic': 'Cổ điển',
  'settings.chatSend': 'Gửi tin nhắn và bình luận bằng',
  'settings.agentModeClaude': 'Claude Code khởi động ở',
  'settings.agentModeCodex': 'Codex khởi động ở',
  'settings.agentModeOpencode': 'OpenCode khởi động ở',
  'settings.chatStarts': 'Khởi động từ Chat',
  'settings.chatStartsDesc':
    'Chỉ áp dụng trên thiết bị này. Chip trong ô soạn tin đổi chế độ cho riêng một lần khởi động.',
  'settings.cliStarts': 'Khởi động từ CLI',
  'settings.cliStartsDesc':
    'Dùng khi lệnh termote agents start không ghi chế độ. Áp dụng cho mọi thiết bị dùng server này.',
  'settings.cliStartMode': 'Claude Code khởi động từ CLI',
  'settings.cliStartModeDesc':
    'Kể cả khi một agent khởi động agent khác. Việc, lịch và trigger đã duyệt vẫn giữ chế độ bạn đã duyệt.',
  'settings.startFlags': 'Tham số bổ sung khi khởi động agent',
  'settings.startFlagsDesc':
    'Termote thêm các tham số này khi bạn khởi động hoặc tiếp tục một agent từ trình duyệt hay từ ứng dụng này trên máy này, không bao giờ khi chạy từ CLI. Các tham số cách nhau bằng dấu cách; giá trị viết liền với tham số, như --model=opus. Tham số không đổi được quyền hay sandbox (hãy dùng chế độ), và đừng đặt bí mật ở đây.',
  'settings.startFlagsSave': 'Lưu',
  'settings.startFlagsSaved': 'Đã lưu',
  'settings.startFlagsBad': 'Tham số thứ {n} không được phép: {flag}',
  'settings.startFlagsReadFailed': 'Không đọc được tham số bổ sung',
  'settings.startFlagsReload': 'Đọc lại',
  'settings.chatSend.ctrlEnter': 'Ctrl+Enter',
  'settings.chatSend.ctrlEnterDesc':
    'Enter xuống dòng; Ctrl+Enter (Cmd+Enter trên Mac) gửi',
  'settings.chatSend.enter': 'Enter',
  'settings.chatSend.enterDesc': 'Enter gửi; Shift+Enter xuống dòng',
  'settings.paste': 'Nút Dán lấy nội dung từ',
  'settings.paste.clipboard': 'Clipboard hệ thống',
  'settings.paste.clipboardDesc':
    'Dán từ clipboard của thiết bị (Ctrl+Shift+V)',
  'settings.paste.bufferDesc': 'Dán từ buffer của chế độ sao chép',
  'settings.toolbarExpanded': 'Luôn mở rộng thanh phím',
  'settings.toolbarExpandedDesc':
    'Hiện đủ các phím ngay khi thanh phím hiện ra',
  'settings.keyToolbar': 'Hiện thanh phím',
  'settings.keyToolbarDesc':
    'Các phím bên dưới terminal (trên máy tính). Khi ẩn đi, các thao tác chọn chữ, lịch sử lệnh, đính kèm ảnh, ô nhập IME và chế độ copy vẫn có trong bảng lệnh',

  'settings.font': 'Phông chữ terminal',
  'settings.fontDesc': 'Phông đã cài trên thiết bị này, ví dụ một Nerd Font',
  'settings.contextMenu': 'Tắt menu chuột phải',
  'settings.contextMenuDesc': 'Không mở menu ngữ cảnh trên vùng terminal',
  'settings.chatWritingPreview': 'Hiện câu trả lời đang viết',
  'settings.chatWritingPreviewDesc':
    'Trong Chat, hiện câu trả lời Claude Code đang viết ngay khi terminal của nó vẽ ra, trước khi cuộc trò chuyện nhận được. Chỉ đọc màn hình terminal',
  'settings.copyOnSelect': 'Bôi đen là sao chép',
  'settings.copyOnSelectDesc':
    'Bôi đen bằng chuột, nhả nút là chữ được sao chép. Nếu chương trình trong pane đang dùng chuột (vim với mouse=a, htop), giữ Shift khi kéo (Option trên macOS)',
  'settings.gpuRenderer': 'Vẽ terminal bằng GPU',
  'settings.gpuRendererDesc':
    'Nhanh hơn khi output dài. Tắt nếu chữ bị mờ, nháy hoặc sai màu trên thiết bị này',
  'settings.fitPane': 'Co giãn pane herdr theo thiết bị này',
  'settings.fitPaneDesc':
    'Khi bạn đang xem, pane trên máy tính đổi cỡ theo màn hình này',
  'settings.hcLayoutSource': 'Nguồn bố cục',
  'settings.hcLayoutSourceDesc':
    'Chọn bên giữ space, tab và pane trên máy này. Termote tự giữ bố cục của mình; nếu bạn dùng herdr-app trên máy này thì chọn herdr-app. Mọi Termote và herdr-app dùng chung herdr-core này đều theo cùng lựa chọn',
  'settings.hcLayoutSourceTermote': 'Termote',
  'settings.hcLayoutSourceHerdrApp': 'herdr-app',
  'settings.hcLayoutSourceNotChangeable':
    'Chỉ đổi được từ trình duyệt đã đăng nhập bằng mật khẩu hoặc từ thiết bị đã ghép cặp. Server chạy với --no-auth thì không đổi được',
  'settings.hcRestoreScreen': 'Khôi phục màn hình khi mất terminal',
  'settings.hcRestoreScreenDesc':
    'Khi herdr-core mở lại một terminal sau khi bị dừng, terminal hiện lại nội dung màn hình cũ phía trên shell mới. Có hiệu lực từ lần khôi phục sau. Lưu trong {path}, herdr-app và hc cũng đọc file này',
  'settings.layoutView': 'Hiện các pane herdr cạnh nhau',
  'settings.layoutViewDesc': 'Tab có 2–4 pane hiện đúng bố cục của herdr',

  'settings.sidebarLayout': 'Bố cục sidebar',
  'settings.sidebarLayoutDesc':
    'Gọn: mỗi workspace một dòng, tab nằm trên header, agent đang chạy gom ở dưới (màn hình rộng)',
  'settings.sidebarLayout.detailed': 'Chi tiết',
  'settings.sidebarLayout.compact': 'Gọn',
  'settings.tabs': 'Hiện tab phiên',
  'settings.tabsDesc': 'Thanh tab để chuyển phiên nhanh (máy tính)',
  'settings.tabsForcedByCompact':
    'Luôn hiện khi sidebar ở bố cục gọn, vì tab nằm ở đó',
  'settings.tabGroups': 'Nhóm tab',
  'settings.tabGroupsDesc':
    'Gom các tab có tên dạng review/PR 1 vào một nhóm có tên màu trên thanh tab (máy tính)',
  'settings.tabGroupsLayout': 'Bố cục nhóm tab',
  'settings.tabGroupsLayoutDesc':
    'Cùng hàng: tên nhóm nằm trước các tab của nó trên thanh tab. Hàng phía trên: các nhóm nằm ở một hàng riêng phía trên, thanh tab chỉ hiện tab của nhóm đang chọn (máy tính)',
  'settings.tabGroupsLayout.inline': 'Cùng hàng',
  'settings.tabGroupsLayout.row': 'Hàng phía trên',
  'settings.tabGroupsSort': 'Sắp xếp tab trong nhóm theo tên',
  'settings.tabGroupsSortDesc':
    'Hiện các tab của một nhóm tab theo thứ tự tên (PR 2 trước PR 10). Khi bật, không thể kéo đổi thứ tự tab trong nhóm (máy tính)',
  'settings.toolbarPosition': 'Vị trí thanh công cụ',
  'settings.toolbarPositionDesc':
    'Thanh bên phải: các nút chuyển kiểu xem, panel, pane, toàn màn hình và bảng lệnh chuyển sang một thanh dọc ở mép phải, header chỉ còn tab (máy tính)',
  'settings.toolbarPosition.header': 'Header',
  'settings.toolbarPosition.right': 'Thanh bên phải',
  'settings.blockedFirst': 'Phiên đang chờ lên đầu',
  'settings.blockedFirstDesc': 'Phiên đang chờ bạn được xếp lên đầu nhóm',
  'settings.blockedFirstOffByCompact':
    'Không áp dụng: sidebar gọn không liệt kê phiên',
  'settings.notify': 'Thông báo khi agent cần bạn',
  'settings.notify.homeScreen':
    'iPhone/iPad: chỉ hoạt động khi mở ứng dụng từ màn hình chính (iOS 16.4 trở lên)',
  'settings.notify.denied': 'Đã bị chặn trong cài đặt trình duyệt',
  'settings.notify.reload': 'Tải lại trang để bật',
  'settings.notify.desc':
    'Khi có hộp thoại đang chờ hoặc agent vừa xong một lượt. Trên điện thoại, cần cài ứng dụng trước',
  'settings.inAppAlerts': 'Thông báo trong ứng dụng',
  'settings.inAppAlerts.desc':
    'Hiện banner khi agent ở pane khác cần bạn trong lúc bạn đang dùng ứng dụng. Nếu tắt, lúc đó sẽ không có thông báo nào',
  'settings.notifyDone': 'Khi agent xong một lượt',
  'settings.notifyDone.off': 'Tắt',
  'settings.notifyDone.long': 'Chỉ lượt dài',
  'settings.notifyDone.always': 'Luôn báo',
  'settings.notifyDone.desc':
    'Chỉ lượt dài: agent làm việc từ 1 phút trở lên, không tính thời gian chờ bạn trả lời. Lượt không rõ độ dài vẫn được báo',
  'settings.appBadge': 'Số đếm trên biểu tượng ứng dụng',
  'settings.appBadgeDesc':
    'Ứng dụng đã cài hiện số agent đang chờ bạn: đang bị chặn, hoặc đã xong một lượt mà chưa ai xem',
  'settings.pageTitle': 'Tên tab trong tiêu đề trang',
  'settings.pageTitleDesc':
    'Tab trình duyệt và cửa sổ ứng dụng hiện tên tab đang mở, thêm ● ở đầu khi có agent đang chờ bạn. Nếu tắt, tên tab sẽ không lọt vào lịch sử trình duyệt',
  'settings.stuck': 'Agent bị kẹt',
  'settings.stuckDesc':
    'Trang tổng quan đánh dấu agent đang chạy mà im lặng quá {minutes} phút',
  'settings.stuckAfter': 'Coi là bị kẹt sau',
  'settings.minutes': '{n} phút',
  'settings.usage': 'Mức dùng của agent trên thanh tiêu đề',
  'settings.usageDesc':
    'Mức đầy context của agent trong pane đang mở, kèm hạn mức Codex',
  'settings.cost': 'Chi phí ước tính',
  'settings.costDesc':
    'Hiện chi phí token của agent theo giá API niêm yết cạnh số token; gói thuê bao không tính tiền theo token',
  'settings.planLimits': 'Giới hạn gói',
  'settings.planLimitsDesc':
    'Cách hiện giới hạn của gói Claude và Codex ở mọi nơi: phần đã dùng, phần còn lại, hoặc ẩn đi',
  'settings.planLimits.off': 'Tắt',
  'settings.planLimits.used': 'Đã dùng',
  'settings.planLimits.remaining': 'Còn lại',
  'settings.planLimitsWindow': 'Giới hạn ở sidebar',
  'settings.planLimitsWindowDesc':
    'Chip ở chân sidebar hiện giới hạn theo phiên hay theo tuần',
  'settings.planLimitsWindow.weekly': 'Tuần',
  'settings.planLimitsWindow.session': 'Phiên',
  'settings.planLimitsRead': 'Đọc thông tin đăng nhập để lấy giới hạn',
  'settings.planLimitsReadDesc':
    'Termote đọc token đăng nhập của Claude Code và Codex trên máy chạy server rồi gọi API usage của từng nhà cung cấp. Mặc định tắt, chỉ chạy khi bạn bật.',
  'settings.planLimitsFullOnly':
    'Chỉ thiết bị có toàn quyền mới đổi được mục này',
  'settings.planLimitsSignInOnly':
    'Chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp có toàn quyền mới bật được mục này; server này chạy không cần đăng nhập nên ở đây chỉ tắt được',
  'settings.planLimitsSignInOnlyMachine':
    'Trên máy khác, chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp có toàn quyền mới bật được mục này; ở đây chỉ tắt được',
  'settings.planLimitsFullOnlyMachine':
    'Trên máy khác, chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp có toàn quyền mới đổi được mục này',
  'settings.planLimitsMachine':
    'Giới hạn gói của {machine}, máy đang mở: thay đổi ở đây sẽ áp dụng trên máy đó',
  'settings.planLimitsStatusline': 'Đọc giới hạn của Claude từ status line',
  'settings.planLimitsStatuslineDesc':
    'Không đọc thông tin đăng nhập nào: Termote đóng vai status line của Claude Code, vẫn chạy status line của bạn như cũ và lấy giới hạn mà Claude Code truyền vào.',
  'settings.planLimitsStatusline.native_only':
    'Chỉ server chạy native mới nhận được status line, container thì không',
  'settings.planLimitsStatusline.unstable_install':
    'Chỉ khi Termote được cài bằng trình cài đặt hoặc Homebrew, hoặc chạy từ bản checkout, thì mới làm status line được',
  'settings.planLimitsStatusline.unavailable': 'Server này không hỗ trợ',
  'settings.planLimitsStatusline.changed':
    'Chưa khôi phục ở {name}: status line đã bị sửa sau khi Termote đặt',
  'settings.planLimitsStatusline.lastAt': 'Lần báo gần nhất {ago}',
  'settings.planLimitsDocs': 'Termote đọc những gì và rủi ro ra sao',
  'settings.planLimitsConsent.title':
    'Đọc thông tin đăng nhập của Claude Code và Codex?',
  'settings.planLimitsConsent.intro':
    'Termote sẽ đọc token đăng nhập trên máy chạy server ({os}), chỉ ở những nơi sau:',
  'settings.planLimitsConsent.introMachine':
    'Termote sẽ đọc token đăng nhập trên {machine} ({os}), máy đang mở, chỉ ở những nơi sau:',
  'settings.planLimitsConsent.send':
    'Token chỉ được gửi tới API usage của chính nhà cung cấp (api.anthropic.com, chatgpt.com). Termote không lưu, không ghi log, không làm mới token và không ghi file đăng nhập nào.',
  'settings.planLimitsConsent.risks': 'Rủi ro:',
  'settings.planLimitsConsent.risk.server':
    'Ai chiếm được server Termote, hoặc tài khoản đang chạy nó, cũng dùng được các token này.',
  'settings.planLimitsConsent.risk.api':
    'Các API này không công khai: chúng có thể đổi bất kỳ lúc nào, và việc dùng chúng có thể trái điều khoản của nhà cung cấp.',
  'settings.planLimitsConsent.risk.keychain':
    'Trên macOS, chọn "Always Allow" trong Keychain sẽ cho mọi chương trình của bạn đọc token mà không hỏi: hãy chọn "Allow", hoặc dùng status line.',
  'settings.planLimitsConsent.risk.panes':
    'Thư mục do agent trong pane khai báo chỉ được đọc sau khi bạn đồng ý riêng cho nó.',
  'settings.planLimitsConsent.confirm': 'Cho phép đọc',
  'settings.planLimitsStatuslineConfirm.title':
    'Đặt Termote làm status line của Claude Code?',
  'settings.planLimitsStatuslineConfirm.body':
    'Termote sẽ sửa statusLine trong settings.json của Claude Code ở {dirs}, giữ một bản sao là settings.json.termote-bak. Status line của bạn vẫn hiện như cũ. termote uninstall sẽ khôi phục lại; nếu gỡ bằng brew uninstall thì hãy tắt mục này trước.',
  'settings.planLimitsStatuslineConfirm.machine':
    'Các file này nằm trên {machine}, máy đang mở.',
  'settings.planLimitsStatuslineConfirm.confirm': 'Sửa settings.json',
  'settings.group.claudeQuestions': 'Câu hỏi của Claude Code',
  'settings.group.automation': 'Tự động',
  'settings.dispatch': 'Tự khởi động các việc đã duyệt',
  'settings.dispatchDesc':
    'Termote khởi động agent cho từng việc có cấu hình chạy bạn đã duyệt, mỗi lần một việc, khi máy chưa quá tải. Mặc định tắt.',
  'settings.dispatch.browserOnly':
    'Chỉ trình duyệt đã đăng nhập vào server này mới đổi được các mục này',
  'settings.dispatch.browserOnlyMachine':
    'Chỉ trình duyệt đang đăng nhập vào Termote đã mở trang này mới đổi được các mục này',
  'settings.dispatch.machine': 'Đây là cài đặt của {machine}, máy đang mở',
  'settings.dispatch.confirm.title': 'Bật Tự động trên {machine}?',
  'settings.dispatch.confirm.body':
    'Termote trên {machine} sẽ khởi động agent cho từng việc bạn đã duyệt ở đó, ngay trên máy đó.',
  'settings.dispatch.confirm.ok': 'Bật',
  'settings.dispatch.readFailed': 'Không đọc được cài đặt Tự động',
  'settings.dispatch.retry': 'Thử lại',
  'settings.dispatch.reread':
    'Chưa xác nhận được là đã lưu. Đây là cài đặt hiện tại',
  'settings.dispatch.unknown': 'Không có phản hồi: chưa rõ đã lưu hay chưa',
  'settings.machineTooOld':
    'Termote trên {machine} quá cũ để dùng mục này. Hãy cập nhật máy đó trước',
  'settings.machineTooOld.open': 'Mở phần cập nhật',
  'settings.dispatch.maxWorking': 'Số agent chạy việc cùng lúc',
  'settings.dispatch.cpu': 'CPU dưới %',
  'settings.dispatch.memory': 'Bộ nhớ dưới %',
  'settings.dispatch.plan': 'Giới hạn gói dưới %',
  'settings.dispatch.save': 'Lưu',
  'settings.dispatch.saved': 'Đã lưu',
  'settings.dispatch.stale':
    'Không đọc lại được: thông tin ở đây có thể đã thay đổi',
  'settings.dispatch.moved': 'Đã đổi ở nơi khác: giờ là {value}',
  'settings.dispatch.nativeOnly':
    'Chỉ server chạy native mới tự khởi động việc, server trong container thì không',
  'settings.dispatch.gate.open':
    'Máy chưa quá tải: việc đã duyệt tiếp theo có thể khởi động',
  'settings.dispatch.gate.closed': 'Lúc này không việc nào khởi động',
  'settings.dispatch.gate.off': 'Đang tắt: không việc nào tự khởi động',
  'settings.dispatch.gate.unmeasured':
    'Không đo được tải của máy: không việc nào khởi động',
  'settings.dispatch.gate.cpu': 'Đang chờ: CPU đang ở {cpu}%',
  'settings.dispatch.gate.memory': 'Đang chờ: bộ nhớ đang ở {mem}%',
  'settings.dispatch.gate.working': 'Đang chờ: {working} agent đang chạy việc',
  'settings.dispatch.gate.plan': 'Đang chờ: một giới hạn gói đang ở {plan}%',
  'settings.dispatch.planUnknown':
    'Chưa đọc được giới hạn gói: không kiểm tra trước khi khởi động',
  'settings.dispatch.planStale':
    'Số liệu giới hạn gói đã cũ; Termote sẽ đọc lại trước khi khởi động nếu được',
  'settings.claudeHook': 'Trả lời câu hỏi ngay trong Termote',
  'settings.claudeHookDesc':
    'Claude Code gửi thẳng từng câu hỏi cho Termote dưới dạng dữ liệu, nên thẻ luôn hiện đủ câu hỏi, dù terminal hiển thị thế nào. Hộp thoại xin quyền vẫn được đọc từ màn hình.',
  'settings.claudeHook.native_only':
    'Chỉ server chạy native mới nhận được câu hỏi của Claude Code',
  'settings.claudeHook.unstable_install':
    'Chỉ khi Termote được cài bằng trình cài đặt hoặc Homebrew, hoặc chạy từ bản checkout, thì mới nhận được',
  'settings.claudeHook.signInOnly':
    'Chỉ bật được từ trình duyệt đã đăng nhập; ở đây bạn chỉ tắt được.',
  'settings.claudeHook.fullOnly':
    'Chỉ thiết bị có toàn quyền mới đổi được mục này.',
  'settings.claudeHook.dirs': 'Đang bật ở {dirs}',
  'settings.claudeHook.pending': 'Claude Code trong một pane đang dùng {dir}',
  'settings.claudeHook.pendingAnon':
    'Claude Code trong một pane đang dùng một thư mục khác',
  'settings.claudeHook.confirmDir': 'Bật luôn ở đó',
  'settings.claudeHook.changed':
    'Để nguyên {name}: các mục Termote thêm vào đã bị sửa sau đó',
  'settings.claudeHookConfirm.title':
    'Cho Claude Code gửi câu hỏi tới Termote?',
  'settings.claudeHookConfirm.what':
    'Termote sẽ thêm ba mục vào phần hooks trong settings.json của Claude Code ở {dirs}: PermissionRequest và PostToolUse (chỉ cho AskUserQuestion), cùng Stop. Bản sao lưu được ghi thành settings.json.termote-bak.',
  'settings.claudeHookConfirm.runs':
    'Từ đó, mỗi lần Claude Code (chạy với các thiết lập này) đặt câu hỏi, nó sẽ gọi termote claude-hook. Ngoài pane của Termote, hoặc lúc Termote đang tắt, lệnh này thoát ngay và câu hỏi vẫn hiện trong terminal như trước.',
  'settings.claudeHookConfirm.undo':
    'Các hook của riêng bạn vẫn chạy bình thường. Tắt mục này hoặc chạy termote uninstall chỉ gỡ các mục của Termote; nếu gỡ Termote bằng brew uninstall thì hãy tắt mục này trước.',
  'settings.claudeHookConfirm.machine':
    'Các file này nằm trên {machine}, máy đang mở.',
  'settings.claudeHookConfirm.confirm': 'Sửa settings.json',
  'settings.hostChip': 'Số liệu server trên thanh tiêu đề',
  'settings.hostChipDesc': 'Hiện CPU, bộ nhớ và pin của máy đang chạy Termote',
  'settings.poll': 'Chu kỳ cập nhật danh sách phiên',
  'settings.pollDesc': 'Đồng bộ danh sách phiên mỗi {interval}',
  'settings.pollSeconds': '{n} giây',
  'settings.pollMinutes': '{n} phút',

  'settings.excluded': 'Thư mục bỏ qua',
  'settings.excludedDesc':
    'Trong các thư mục này, không tìm file bị git bỏ qua, và ở ngoài repository thì không tìm gì cả. File git đang theo dõi vẫn luôn được tìm.',
  'settings.excluded.list': 'Các thư mục không bao giờ tìm',
  'settings.excluded.remove': 'Bỏ {name}',
  'settings.excluded.placeholder': 'Tên thư mục',
  'settings.excluded.add': 'Thêm',
  'settings.excluded.reset': 'Về mặc định',
  'settings.excluded.listed': 'Đã có trong danh sách',
  'settings.excluded.max': 'Tối đa {max} thư mục',
  'settings.excluded.empty': 'Hãy nhập tên thư mục',
  'settings.excluded.notName': 'Không phải tên thư mục',
  'settings.excluded.path': 'Chỉ một tên thư mục, không phải đường dẫn',
  'settings.excluded.pattern': 'Chỉ một tên, không phải mẫu tìm kiếm',
  'settings.excluded.tooLong': 'Tên quá dài',
  'settings.wrap': 'Xuống dòng tự động',
  'settings.wrapDesc':
    'Dòng dài tự xuống dòng khi mở file, kể cả trên máy tính',
  'settings.fontSize': 'Cỡ chữ của trình soạn thảo',
  'settings.fontSizeDesc':
    'Trình soạn thảo trên máy tính (điện thoại dùng ô nhập chữ thường)',
  'settings.px': '{n} px',
  'settings.tabSize': 'Độ rộng tab',
  'settings.tabSizeDesc':
    'Trình soạn thảo trên máy tính: số cột của một tab và của một mức thụt lề',
  'settings.vim': 'Chế độ Vim',
  'settings.vimDesc': 'Trình soạn thảo trên máy tính: phím Vim; :w để lưu',

  'settings.tasksView': 'Hiện Tác vụ',
  'settings.tasksViewDesc':
    'Nút Tác vụ cạnh các view khác của pane, lệnh mở nó và dòng giới thiệu trong màn hình chào; tắt thì ẩn hết',
  'settings.taskHistory': 'Số dòng đọc lại khi gửi cho agent',
  'settings.taskHistoryDesc':
    'Số dòng cuối trong tab tác vụ dùng để tìm output của lần chạy; chỉ gửi output của chính lần chạy đó',
  'settings.taskLines': '{n} dòng',

  'settings.clearHistory': 'Xóa lịch sử lệnh ({count})',

  'settings.edit': 'Sửa',
  'settings.editName': 'Sửa {name}',
  'settings.delete': 'Xóa',
  'settings.deleteName': 'Xóa {name}',
  'settings.deleteTitle': 'Xóa {name}?',
  'settings.deleteAgain': 'Đã có thay đổi từ thiết bị khác: vẫn xóa?',
  'settings.deleted': 'Đã xóa {name}',
  'settings.deleteBody':
    '{name} sẽ biến mất trên mọi thiết bị dùng server này.',
  'settings.name': 'Tên',
  'settings.save': 'Lưu',
  'settings.changedElsewhere': 'Đã có thay đổi từ thiết bị khác',
  'settings.deletedElsewhere': 'Đã bị xóa từ thiết bị khác',
  'settings.loadTheirs': 'Dùng bản trên server',
  'settings.keepMine': 'Giữ bản của tôi',
  'settings.saveAsNew': 'Lưu thành bản mới',
  'settings.nameTooLong': 'Tên dài quá {max} ký tự',
  'settings.nameHidden': 'Tên chứa ký tự ẩn ({code})',
  'settings.notSaved': 'Chưa lưu: {message}',
  'settings.viewOnly': 'Thiết bị này chỉ được xem',
  'settings.tooLarge': 'Quá lớn, không lưu được',
  'settings.used': 'dùng lần cuối {ago}',
  'settings.paired': 'đã ghép {ago}',
  'settings.copied': 'Đã sao chép',
  'settings.securityModel': 'Mô hình bảo mật',
  'settings.newTab': '(mở trong tab mới)',

  'settings.devices.intro':
    'Thiết bị đã ghép đăng nhập mà không cần mật khẩu. Đổi mật khẩu (termote start --fresh) sẽ thu hồi tất cả.',
  'settings.devices.full': 'Toàn quyền',
  'settings.devices.viewOnly': 'Chỉ xem',
  'settings.devices.byPassword':
    'Ghép bằng mật khẩu; không bị thu hồi khi trình duyệt đăng xuất',
  'settings.devices.unknownOrigin': 'Không rõ nguồn',
  'settings.devices.fromSignin': 'Ghép từ một trình duyệt đã đăng nhập ({id})',
  'settings.devices.pairedBy': 'Do {name} ghép',
  'settings.devices.byRemoved': 'Được ghép bởi một thiết bị đã bị xóa',
  'settings.devices.expired': 'Đã hết hạn',
  'settings.devices.validUntil': 'Còn hiệu lực đến {date}',
  'settings.devices.revoked': 'Đã thu hồi {name}',
  'settings.devices.revokedAlso':
    'Đã thu hồi {name} cùng các thiết bị nó đã ghép: {names}',
  'settings.devices.revokeFailed': 'Không thu hồi được {name}. Hãy thử lại',
  'settings.devices.none': 'Chưa có thiết bị nào được ghép.',
  'settings.devices.list': 'Thiết bị đã ghép',
  'settings.devices.thisDevice': 'Thiết bị này',
  'settings.devices.revoke': 'Thu hồi',
  'settings.devices.revokeName': 'Thu hồi {name}',
  'settings.devices.pair': 'Ghép thiết bị',
  'settings.devices.confirmTitle': 'Thu hồi thiết bị này?',
  'settings.devices.confirmCurrent':
    'Đây là thiết bị bạn đang dùng, sẽ bị đăng xuất ngay.',
  'settings.devices.confirmOther':
    '{name} sẽ bị đăng xuất ở yêu cầu kế tiếp, và các terminal nó đang mở sẽ đóng.',
  'settings.devices.confirmPaired':
    'Các thiết bị nó đã ghép cũng bị thu hồi theo: {names}.',
  'settings.devices.confirmFull':
    'Thiết bị toàn quyền có thể đã mở terminal trên máy này. Hãy chạy <code>termote start --fresh</code> để đặt mật khẩu mới và đăng xuất mọi thiết bị, mọi trình duyệt. Lệnh này không hoàn tác những gì đã làm trong terminal, chẳng hạn một SSH key được thêm vào: bạn cần tự kiểm tra.',

  'settings.signins.intro':
    'Đăng xuất sẽ hủy cookie của trình duyệt đó. Nếu mật khẩu có thể đã lộ, hãy chạy <code>termote start --fresh</code>.',
  'settings.signins.viaForm': 'Trang đăng nhập',
  'settings.signins.viaBasic': 'Basic auth',
  'settings.signins.viaLink': 'Link từ CLI',
  'settings.signins.browserOn': '{browser} trên {system}',
  'settings.signins.aBrowserOn': 'Một trình duyệt trên {system}',
  'settings.signins.unknown': 'Trình duyệt không rõ',
  'settings.signins.signedOutOthers_other':
    'Đã đăng xuất {count} trình duyệt khác',
  'settings.signins.signedOut': 'Đã đăng xuất {name}',
  'settings.signins.keptOthers':
    'Đã đăng xuất các trình duyệt khác, nhưng không thu hồi được các thiết bị ghép từ chúng. Hãy thu hồi ở mục Thiết bị đã ghép',
  'settings.signins.keptOne':
    'Đã đăng xuất {name}, nhưng không thu hồi được các thiết bị ghép từ nó. Hãy thu hồi ở mục Thiết bị đã ghép',
  'settings.signins.failedOthers':
    'Không đăng xuất được các trình duyệt khác. Hãy thử lại',
  'settings.signins.failedOne': 'Không đăng xuất được {name}. Hãy thử lại',
  'settings.signins.none': 'Chưa có trình duyệt nào đăng nhập bằng mật khẩu.',
  'settings.signins.thisBrowser': 'Trình duyệt này',
  'settings.signins.signOut': 'Đăng xuất',
  'settings.signins.signOutName': 'Đăng xuất {name}',
  'settings.signins.signOutCurrent': 'Đăng xuất {name} (trình duyệt này)',
  'settings.signins.signOutOthers': 'Đăng xuất mọi trình duyệt khác',
  'settings.signins.confirmOthersTitle': 'Đăng xuất mọi trình duyệt khác?',
  'settings.signins.confirmTitle': 'Đăng xuất trình duyệt này?',
  'settings.signins.confirmOthers_other':
    '{count} trình duyệt sẽ bị đăng xuất ở yêu cầu kế tiếp, và các terminal chúng đang mở sẽ đóng. Các thiết bị ghép từ chúng cũng bị thu hồi. Trình duyệt này vẫn đăng nhập.',
  'settings.signins.confirmCurrent':
    'Đây là trình duyệt bạn đang dùng, sẽ bị đăng xuất ngay.',
  'settings.signins.confirmCurrentDevices':
    'Đây là trình duyệt bạn đang dùng, sẽ bị đăng xuất ngay. Các thiết bị ghép từ nó cũng bị thu hồi.',
  'settings.signins.confirmOther':
    '{name} sẽ bị đăng xuất ở yêu cầu kế tiếp, và các terminal nó đang mở sẽ đóng. Các thiết bị ghép từ nó cũng bị thu hồi.',

  'settings.updates.howRelease':
    'Chạy trong một terminal trên server (terminal của Termote cũng được):',
  'settings.updates.howContainer':
    'Chạy trên server, không chạy trong container này (container dựng từ một checkout thì: git pull, rồi termote container up --build):',
  'settings.updates.howCheckout':
    'Server này chạy từ một git checkout: hãy pull, build lại và khởi động lại ở đó.',
  'settings.updates.howUnknown':
    'Không xác định được bạn đã cài Termote trên server này bằng cách nào: không phải trình cài đặt, Homebrew, git checkout hay container (có thể file thực thi được chép thủ công). Hãy mở một terminal trên server, cài lại bằng trình cài đặt rồi làm theo hướng dẫn hiện ra. Từ lần sau, bạn chỉ cần chạy termote update để cập nhật.',
  'settings.updates.reinstallUnix': 'Linux, macOS:',
  'settings.updates.reinstallWindows': 'Windows (PowerShell):',
  'settings.updates.failed':
    'Không kết nối được GitHub để kiểm tra bản cập nhật.',
  'settings.updates.failedDesktop':
    'Termote không kiểm tra được bản cập nhật. Hãy thử lại sau.',
  'settings.updates.tooOld':
    'Bản Termote này quá cũ để kiểm tra cập nhật từ ứng dụng. Bạn vẫn có thể cập nhật: nếu đã là bản mới nhất, lệnh cập nhật sẽ báo.',
  'settings.updates.checkingFor': 'Đang kiểm tra bản cập nhật…',
  'settings.updates.available': 'Đã có phiên bản {version}.',
  'settings.updates.newest': 'Bạn đang dùng phiên bản mới nhất.',
  'settings.updates.running': 'Đang chạy v{version}',
  'settings.updates.checked': 'Mới nhất v{version} · kiểm tra {ago}',
  'settings.updates.notChecked': 'Chưa kiểm tra',
  'settings.updates.checking': 'Đang kiểm tra…',
  'settings.updates.check': 'Kiểm tra cập nhật',
  'settings.updates.stale': 'Trang này là v{page}; tải lại để dùng v{server}.',
  'settings.updates.reloading': 'Đang tải lại…',
  'settings.updates.reload': 'Tải lại',
  'settings.updates.copy': 'Sao chép',
  'settings.updates.commandCopied': 'Đã sao chép lệnh',
  'settings.updates.runInTab': 'Chạy trong tab mới',
  'settings.updates.startingRun': 'Đang mở tab…',
  'settings.updates.runInApp': 'Cập nhật Termote',
  'settings.updates.startingApp': 'Đang hỏi ứng dụng…',
  'settings.updates.appRefused':
    'ứng dụng desktop không khởi chạy được bản cập nhật',
  'settings.updates.versions': 'Ứng dụng v{app} · Server v{server}',
  'settings.updates.runWithApp': 'Cập nhật Termote và ứng dụng',
  'settings.updates.appOlder':
    'Ứng dụng này (v{app}) cũ hơn Termote (v{server}).',
  'settings.updates.updateApp': 'Cập nhật ứng dụng lên v{version}',
  'settings.updates.appAvailable': 'Đã có bản mới của ứng dụng: v{version}.',
  'settings.updates.appPastServer':
    'Termote vẫn ở v{server}; một vài tính năng mới có thể chỉ dùng được sau khi cập nhật Termote.',
  'settings.updates.appAhead':
    'Ứng dụng này (v{app}) mới hơn Termote (v{server}); một vài tính năng mới có thể chỉ dùng được sau khi cập nhật Termote.',
  'settings.updates.appManual': 'Tải bản mới của ứng dụng từ trang phát hành.',
  'settings.updates.appStore':
    'Ứng dụng này được cập nhật qua Microsoft Store.',
  'settings.updates.openStore': 'Cập nhật trong Microsoft Store',
  'settings.updates.runStarted':
    'Đang cập nhật trong tab {name}. Kết nối sẽ ngắt trong lúc server khởi động lại.',
  'settings.updates.runAlready': 'Đã có một lượt cập nhật đang chạy',
  'settings.updates.runFailed': 'Không bắt đầu cập nhật được: {message}',
  'settings.updates.notes': 'Ghi chú phát hành v{version}',
  // The open machine's update (components/machine-update-block.tsx)
  'settings.updates.machineTitle': 'Termote trên {label}',
  'settings.updates.machineReading': 'Đang đọc thông tin Termote trên {label}…',
  'settings.updates.machineFailed':
    'Không đọc được thông tin Termote trên {label}.',
  'settings.updates.machineVersion': '{label} đang chạy v{version}',
  'settings.updates.machineNewest': '{label} đang dùng phiên bản mới nhất.',
  'settings.updates.machinePassesHere':
    'Bản v{version} mới hơn Termote này (v{here}): hãy cập nhật cả Termote này, nếu không có thể sẽ không kết nối được tới {label} nữa.',
  'settings.updates.machineHow':
    'Chạy trong một terminal trên {label} (terminal của Termote cũng được):',
  'settings.updates.machineCheckout':
    '{label} chạy Termote từ một git checkout: hãy pull, build lại và khởi động lại ở đó.',
  'settings.updates.machineUnknown':
    'Termote trên {label} không được cài bằng trình cài đặt hay Homebrew nên không tự cập nhật được. Hãy cài lại trên máy đó bằng trình cài đặt; từ lần sau, chỉ cần chạy termote update.',
  'settings.updates.machineRun': 'Cập nhật {label} trong tab mới',
  'settings.updates.machineRunStarted':
    'Đang cập nhật {label} trong tab {name}. Kết nối tới máy đó sẽ tạm ngắt trong lúc nó khởi động lại.',
  'settings.updates.runningHere': 'Termote này đang chạy v{version}',
  // The terminal backend's update (components/mux-update-block.tsx)
  'settings.backend.title': 'Backend terminal',
  'settings.backend.version': '{name} {version}',
  'settings.backend.noVersion': '{name}, chưa rõ phiên bản',
  'settings.backend.checking': 'Đang đọc backend terminal…',
  'settings.backend.failed': 'Không đọc được backend terminal.',
  'settings.backend.newer': 'Đã có phiên bản {version}.',
  'settings.backend.current': 'Đây là phiên bản mới nhất.',
  'settings.backend.how':
    'Chạy lệnh này trong một terminal trên máy chạy server:',
  'settings.backendSwitch.title': 'Chuyển sang {name}?',
  'settings.backendSwitch.why':
    '{from} chỉ giữ cho các terminal tiếp tục chạy. {to} được thiết kế cho agent lập trình: biết agent nào đang làm việc, đang chờ hay cần đến bạn, đồng thời giữ các workspace cùng tab và pane bên trong.',
  'settings.backendSwitch.what':
    'Termote tạo lại các workspace và tab của bạn ở đó, giữ nguyên tên, thư mục và cách chia pane. Những gì đang chạy vẫn ở lại trong {from}, và bạn có thể quay lại bất cứ lúc nào.',
  'settings.backendSwitch.move': 'Chuyển sang {name}…',
  'settings.backendSwitch.back': 'Quay lại {name}…',
  'settings.backendSwitch.backHint':
    'Các workspace của bạn trong {name} vẫn còn nguyên, Termote không phải tạo lại gì.',
  'settings.backendSwitch.resume': 'Chuyển nốt sang {name}…',
  'settings.backendSwitch.resumeHint':
    'Lần chuyển trước chưa xong. Nếu chuyển tiếp, Termote chỉ tạo những phần còn thiếu.',
  'settings.backendSwitch.later': 'Để sau',
  'settings.backendSwitch.how':
    'Để chuyển, chạy lệnh này trong terminal trên máy đang chạy Termote:',
  'settings.backendSwitch.howMachine':
    'Để chuyển, chạy lệnh này trong terminal trên {label}:',
  'settings.backendSwitch.working':
    'Đang chuyển: hãy trả lời câu hỏi mà ứng dụng đưa ra. Termote sẽ khởi động lại và mọi thiết bị sẽ mất kết nối trong giây lát.',
  'settings.backendSwitch.done': 'Termote hiện dùng {name}.',
  'settings.backendSwitch.rolledBack':
    '{to} không khởi động được nên Termote đã quay về {from}.',
  'settings.backendSwitch.cause': 'Lý do: {cause}',
  'settings.backendSwitch.agents.moved':
    'Số agent đã chuyển theo: {count}. Các agent này chạy ở chế độ quyền mặc định, có thể khác với chế độ trước đó.',
  'settings.backendSwitch.agents.left': 'Các agent vẫn ở lại chỗ cũ:',
  'settings.backendSwitch.agents.failed':
    'Các agent đã tắt nhưng không chạy lại được:',
  'settings.backendSwitch.agents.byHand':
    'Để tự tiếp tục hội thoại, hãy chạy lệnh:',
  'settings.backendSwitch.agent.background': 'còn việc đang chạy nền',
  'settings.backendSwitch.agent.changed': 'đã thay đổi từ lúc được chọn',
  'settings.backendSwitch.agent.dialog': 'đang chờ trả lời',
  'settings.backendSwitch.agent.draft': 'ô nhập còn bản nháp',
  'settings.backendSwitch.agent.gone': 'đã tự thoát',
  'settings.backendSwitch.agent.job':
    'Termote đang xử lý một việc của agent này',
  'settings.backendSwitch.agent.kind':
    'Termote không tiếp tục được hội thoại của agent này',
  'settings.backendSwitch.agent.no_process':
    'không xác định chắc chắn được tiến trình',
  'settings.backendSwitch.agent.no_session': 'không xác định được hội thoại',
  'settings.backendSwitch.agent.no_shell':
    'pane mới không có shell nào nhận lệnh',
  'settings.backendSwitch.agent.no_workspace':
    'workspace của agent không còn trong {to}',
  'settings.backendSwitch.agent.not_asked':
    'lần chuyển tiếp này không đưa agent theo',
  'settings.backendSwitch.agent.not_ended':
    'đã được yêu cầu thoát nhưng vẫn chạy',
  'settings.backendSwitch.agent.not_found': 'không tìm thấy hội thoại',
  'settings.backendSwitch.agent.not_shown':
    'chưa chuyển theo được vào lúc hỏi bạn',
  'settings.backendSwitch.agent.not_started': 'không chạy lại được',
  'settings.backendSwitch.agent.self': 'đang chạy chính lệnh chuyển này',
  'settings.backendSwitch.agent.session_live':
    'hội thoại đang mở ở một tiến trình khác',
  'settings.backendSwitch.agent.session_not_found':
    'từ pane mới không tìm thấy hội thoại',
  'settings.backendSwitch.agent.shared':
    'hội thoại còn đang mở ở cả tiến trình khác',
  'settings.backendSwitch.agent.skipped': 'không có pane để chuyển tới',
  'settings.backendSwitch.agent.started_there':
    'không phải agent từ {to} chuyển sang',
  'settings.backendSwitch.agent.status': 'không rõ trạng thái',
  'settings.backendSwitch.agent.target_busy':
    'pane của agent trong {to} đang chạy chương trình khác',
  'settings.backendSwitch.agent.unreachable':
    'backend đang chạy agent này không phản hồi',
  'settings.backendSwitch.agent.unread': 'không đọc được ô nhập',
  'settings.backendSwitch.agent.windows':
    'trên Windows không có cách tắt agent an toàn',
  'settings.backendSwitch.agent.working': 'đang làm việc',
  'settings.backendSwitch.unfinished':
    'Termote hiện dùng {name}, nhưng chưa tạo lại được đầy đủ ở đó.',
  'settings.backend.release': 'Trang phát hành',
  'settings.backend.run': 'Cập nhật {name} trong tab mới',
  'settings.backend.runStarted': 'Đang cập nhật {name} trong tab {tab}.',
  'settings.backend.shellCannot':
    'Shell của tab không chạy được lệnh này: hãy chạy lệnh ở trên trong một terminal.',
  'settings.backend.machineTitle': 'Backend terminal trên {label}',
  'settings.backend.machineHow':
    'Hãy cập nhật trong một terminal trên {label}, theo đúng cách đã cài.',
  'settings.backend.machineRun': 'Cập nhật {name} trên {label} trong tab mới',
  'settings.backend.machineRunStarted':
    'Đang cập nhật {name} trên {label} trong tab {tab}.',
  'settings.backend.machineShellCannot':
    'Shell của tab không chạy được lệnh này: hãy cập nhật trong một terminal trên {label}.',
  'settings.backend.kind.homebrew': 'Cài bằng Homebrew.',
  'settings.backend.kind.herdr-installer': 'Cài bằng trình cài đặt của Herdr.',
  'settings.backend.kind.hc-installer':
    'Cài bằng trình cài đặt của herdr-core.',
  'settings.backend.kind.cargo': 'Cài bằng cargo.',
  'settings.backend.kind.winget': 'Cài bằng winget.',
  'settings.backend.kind.winget-machine': 'Cài bằng winget cho mọi người dùng.',
  'settings.backend.kind.scoop': 'Cài bằng Scoop.',
  'settings.backend.kind.scoop-global': 'Cài bằng Scoop cho mọi người dùng.',
  'settings.backend.kind.choco': 'Cài bằng Chocolatey.',
  'settings.backend.kind.psmux-setup': 'Cài bằng trình cài đặt của psmux.',
  'settings.backend.kind.nix': 'Cài bằng Nix.',
  'settings.backend.kind.mise': 'Cài bằng mise.',
  'settings.backend.kind.snap': 'Cài dạng snap.',
  'settings.backend.kind.macports': 'Cài bằng MacPorts.',
  'settings.backend.kind.apt': 'Cài bằng apt.',
  'settings.backend.kind.dnf': 'Cài bằng dnf.',
  'settings.backend.kind.zypper': 'Cài bằng zypper.',
  'settings.backend.kind.pacman': 'Cài bằng pacman.',
  'settings.backend.kind.apk': 'Cài bằng apk.',
  'settings.backend.kind.container':
    'Đi kèm image của container: cập nhật Termote rồi tạo lại container thì nó cũng được cập nhật.',
  'settings.backend.kind.manual': 'Cài thủ công.',
  'settings.backend.kind.not-found': 'Không tìm thấy trên máy này.',
  'settings.backend.warn.below_minimum':
    'Bản phát hành mới thấp hơn phiên bản tối thiểu mà Termote hỗ trợ: hãy giữ bản hiện tại.',
  'settings.backend.warn.protocol_mismatch':
    'Termote chưa tương thích với bản phát hành mới: hãy cập nhật Termote trước.',
  'settings.backend.warn.check_failed':
    'Không kiểm tra được phiên bản mới hơn.',
  'settings.backend.warn.pinned':
    'Homebrew đang ghim formula này: bỏ ghim để cập nhật.',
  'settings.backend.warn.brew_not_writable':
    'Người dùng này không có quyền sửa thư mục của Homebrew: hãy cập nhật bằng tài khoản sở hữu thư mục đó.',
  'settings.backend.warn.elevated': 'Hãy chạy trong terminal quyền quản trị.',
  'settings.backend.warn.ends_sessions':
    'Hãy dừng psmux trước. Việc này sẽ kết thúc mọi phiên, kể cả phiên của Termote.',
  'settings.backend.warn.restart_backend':
    'Server đang chạy vẫn là {version}: nó chỉ dùng phiên bản mới sau khi bạn khởi động lại, và khởi động lại sẽ kết thúc các phiên của nó. Termote không bao giờ tự khởi động lại server này.',
  'settings.star.prompt':
    'Đã cập nhật lên v{version}. Nếu Termote có ích với bạn, hãy tặng một sao trên GitHub để nhiều người biết đến hơn.',
  'settings.star.link': 'Gắn sao trên GitHub',
  'settings.star.decline': 'Không, cảm ơn',

  'settings.shortcuts.intro':
    'Lưu trên thiết bị này. Phím do trình duyệt xử lý trước (như {key}) sẽ không đến được ứng dụng.',
  'settings.shortcuts.filter': 'Lọc phím tắt',
  'settings.shortcuts.filterPlaceholder': 'Lọc theo tên hoặc phím',
  'settings.shortcuts.resetAll': 'Đặt lại mọi phím tắt',
  'settings.shortcuts.none': 'Không có phím tắt nào khớp',
  'settings.shortcuts.resetAllTitle': 'Đặt lại mọi phím tắt?',
  'settings.shortcuts.resetAllConfirm': 'Đặt lại tất cả',
  'settings.shortcuts.resetAllBody': 'Mọi lệnh trở về phím mặc định.',
  'settings.shortcuts.useMod': 'Hãy dùng {mod} kèm một phím',
  'settings.shortcuts.unusable': 'Không dùng được phím này',
  'settings.shortcuts.browserKeeps': 'Trình duyệt giữ phím này',
  'settings.shortcuts.usedByEditor': 'Trình soạn thảo đang dùng',
  'settings.shortcuts.usedByTerminal': 'Terminal đang dùng',
  'settings.shortcuts.usedForText': 'Dùng để sửa chữ',
  'settings.shortcuts.usedByApp': 'Ứng dụng desktop đang dùng phím này',
  'settings.shortcuts.alsoUsedBy': '{name} cũng dùng phím này',
  'settings.shortcuts.replacedBy': 'Đã thay bằng phím tắt bạn đặt cho {name}',
  'settings.shortcuts.noKey': 'Không có phím',
  'settings.shortcuts.change': 'Đổi',
  'settings.shortcuts.changeName': 'Đổi phím của {name}',
  'settings.shortcuts.pressKeys': 'Nhấn phím…',
  'settings.shortcuts.remove': 'Bỏ',
  'settings.shortcuts.removeName': 'Bỏ phím của {name}',
  'settings.shortcuts.reset': 'Đặt lại',
  'settings.shortcuts.resetName': 'Đặt lại phím của {name}',
  'settings.shortcuts.inTerminalName': '{name}: chạy cả trong terminal',
  'settings.shortcuts.terminalUses': 'Terminal dùng phím này',
  'settings.shortcuts.inTerminal': 'Chạy cả trong terminal',
  'settings.shortcuts.recording': 'Nhấn phím mới cho {name}, hoặc Escape',

  'settings.templates.intro':
    'Lưu trên server, dùng chung cho mọi thiết bị đăng nhập vào đây. Chèn từ Chat bằng nút Mẫu, danh sách / hoặc Bảng lệnh.',
  'settings.templates.viewOnly':
    'Thiết bị này chỉ được xem: có thể đọc và xuất các mẫu.',
  'settings.templates.newer':
    'Chúng được lưu bằng bản Termote mới hơn; hãy cập nhật để sửa mẫu.',
  'settings.templates.readFailed': 'Không đọc được các mẫu',
  'settings.templates.none': 'Chưa có mẫu nào.',
  'settings.templates.new': 'Mẫu mới',
  'settings.templates.import': 'Nhập…',
  'settings.templates.export': 'Xuất',
  'settings.templates.exportFirst':
    'Hãy xuất trước để giữ một bản: nhập rồi thì không hoàn tác được.',
  'settings.templates.file': 'File mẫu cần nhập',
  'settings.templates.deleteFailed': 'Không xóa được mẫu',
  'settings.templates.exportFailed': 'Không xuất được các mẫu',
  'settings.templates.fileTooLarge': 'File lớn hơn {size} MiB',
  'settings.templates.readFileFailed': 'Không đọc được file',
  'settings.templates.imported': 'Đã nhập: thêm {added}, thay {replaced}',
  'settings.templates.at': 'Mẫu {n}: {problem}',
  'settings.templates.importTitle': 'Nhập các mẫu?',
  'settings.templates.importConfirm': 'Nhập',
  'settings.templates.added': 'Mới',
  'settings.templates.replaced': 'Thay thế mẫu hiện có',
  'settings.templates.listCount': '{title} ({count})',
  'settings.templates.noUndo': 'Nhập rồi thì không hoàn tác được.',
  'settings.templates.newTitle': 'Mẫu prompt mới',
  'settings.templates.text': 'Nội dung',
  'settings.templates.size': '{used} KiB / {max} KiB',
  'settings.templates.insertVariable': 'Chèn biến',
  'settings.templates.insert': 'Chèn {token}: {hint}',
  'settings.templates.filledIn': 'Tự điền khi chèn mẫu vào Chat: {list}.',
  'settings.templates.varFile': 'file đang mở trong Files',
  'settings.templates.varSelection': 'đoạn chữ chọn gần nhất',
  'settings.templates.varBranch': 'nhánh git',
  'settings.templates.varInput': 'bạn gõ khi chèn',
  'settings.templates.nameIt': 'Hãy đặt tên cho mẫu',
  'settings.templates.empty': 'Mẫu đang trống',
  'settings.templates.tooLarge': 'Mẫu lớn hơn {max} KiB',
  'settings.templates.textHidden':
    'Mẫu chứa ký tự ẩn ({code} ở ký tự thứ {index})',
  'settings.templates.notJson': 'Đây không phải file JSON',
  'settings.templates.notTemplates': 'Đây không phải file mẫu',
  'settings.templates.otherVersion':
    'File này do một phiên bản Termote khác tạo',
  'settings.templates.fileEmpty': 'File không có mẫu nào',
  'settings.templates.fileTooMany': 'File có {count} mẫu: tối đa {max}',
  'settings.templates.noNameOrText': 'Mẫu {n} thiếu tên hoặc nội dung',
  'settings.templates.sameNameAt': 'Mẫu {n}: trùng tên với một mẫu khác',
  'settings.templates.nameTaken': 'Đã có mẫu mang tên này',
  'settings.templates.tooMany': 'Tối đa {max} mẫu',
  'settings.templates.duplicateName': 'Hai mẫu trong file trùng tên nhau',
  'settings.templates.newerFormat':
    'Chúng được lưu bằng bản Termote mới hơn; hãy cập nhật để sửa mẫu',
  'settings.templates.unavailable': 'Server này không có mẫu prompt',
  'settings.templates.busy': 'Mẫu đang được sửa ở nơi khác; hãy thử lại',
  'settings.templates.importChanged':
    'Các mẫu đã thay đổi từ lúc kiểm tra; hãy kiểm tra lại',
  'settings.templates.saveFailed': 'Không lưu được các mẫu',

  'settings.tasks.intro':
    'Lưu trên server này, mọi thiết bị dùng chung. Mỗi tác vụ chạy từ phần Tác vụ của một pane, trong một tab mở ở thư mục của pane đó.',
  'settings.tasks.editorIntro':
    'Dùng chung cho mọi repo trên server này, không chỉ repo hiện tại: tác vụ chạy trong một tab mở ở thư mục gốc của pane nơi bạn chạy nó.',
  'settings.tasks.newer':
    'Chúng được lưu bằng bản Termote mới hơn; hãy cập nhật để sửa tác vụ.',
  'settings.tasks.readFailed': 'Không đọc được các tác vụ',
  'settings.tasks.none': 'Chưa có tác vụ nào.',
  'settings.tasks.new': 'Tác vụ mới',
  'settings.tasks.command': 'Lệnh',
  'settings.tasks.commandHint':
    'Chạy trong shell của một tab mở ở thư mục của pane (bash, zsh, sh, fish hoặc pwsh), như thể gõ ở đó.',
  'settings.tasks.nameIt': 'Hãy đặt tên cho tác vụ',
  'settings.tasks.enterCommand': 'Hãy nhập lệnh',
  'settings.tasks.oneLine': 'Lệnh phải nằm trên một dòng',
  'settings.tasks.commandTooLarge': 'Lệnh lớn hơn {max} byte',
  'settings.tasks.commandHidden': 'Lệnh chứa ký tự ẩn ({code})',
  'settings.tasks.nameTaken': 'Đã có tác vụ mang tên này',
  'settings.tasks.tooMany': 'Tối đa {max} tác vụ',
  'settings.tasks.newerFormat':
    'Chúng được lưu bằng bản Termote mới hơn; hãy cập nhật để sửa tác vụ',
  'settings.tasks.unavailable': 'Server này không có tác vụ',
  'settings.tasks.busy': 'Tác vụ đang được sửa ở nơi khác; hãy thử lại',
  'settings.tasks.saveFailed': 'Không lưu được các tác vụ',

  'settings.pair.viewHint':
    'Xem được terminal, Chat và Files; không thay đổi được gì.',
  'settings.pair.fullHint':
    'Làm được mọi việc như thiết bị này: gõ phím, quản lý file, agent và thiết bị.',
  'settings.pair.days_other': '{count} ngày',
  'settings.pair.never': 'Không hết hạn',
  'settings.pair.noLimit': 'đăng nhập không giới hạn thời gian',
  'settings.pair.forDays_other': 'đăng nhập được {count} ngày',
  'settings.pair.forHours_other': 'đăng nhập được {count} giờ',
  'settings.pair.tooManyCodes':
    'Đang có quá nhiều mã chờ dùng. Hãy dùng một mã, hoặc đợi 5 phút',
  'settings.pair.invalidName': 'Hãy dùng tên ngắn hơn, không có ký tự đặc biệt',
  'settings.pair.viewOnly': 'Thiết bị này chỉ được xem',
  'settings.pair.fullNeedsPassword':
    'Thiết bị toàn quyền phải được ghép từ một phiên đăng nhập bằng mật khẩu hoặc từ CLI',
  'settings.pair.creatorGone': 'Thiết bị này không còn ghép được thiết bị khác',
  'settings.pair.invalidValidity':
    'Hãy chọn thời hạn đăng nhập cho thiết bị mới',
  'settings.pair.failed': 'Không tạo được mã ghép. Hãy thử lại',
  'settings.pair.nameTooLong': 'Tên tối đa {max} ký tự',
  'settings.pair.expired': 'Mã này đã hết hạn. Hãy tạo mã mới.',
  'settings.pair.howTo':
    'Trên thiết bị mới, quét mã hoặc mở link. Trong ứng dụng đã cài, dùng “Have a pairing code?” ở trang đăng nhập.',
  'settings.pair.howToDesktop':
    'Trên thiết bị mới, mở trang đăng nhập của Termote, chọn “Have a pairing code?” rồi nhập mã này.',
  'settings.pair.code': 'Mã ghép',
  'settings.pair.qr': 'Mã QR của link ghép',
  'settings.pair.expires': 'Hết hạn sau {left} · dùng một lần',
  'settings.pair.validFor': 'Thiết bị mới {note}.',
  'settings.pair.copyLink': 'Sao chép link',
  'settings.pair.newCode': 'Mã mới',
  'settings.pair.role': 'Quyền',
  'settings.pair.viewOnlyOnly':
    'Chỉ xem. {hint} Thiết bị toàn quyền được ghép từ một phiên đăng nhập bằng mật khẩu hoặc bằng <code>termote pair --role full</code>.',
  'settings.pair.trust':
    'Thiết bị toàn quyền làm được mọi thứ tài khoản người dùng của bạn làm được; thiết bị chỉ xem thấy được mọi thứ hiện trên màn hình.',
  'settings.pair.validity': 'Thời hạn đăng nhập',
  'settings.pair.outlast': 'Không thể dài hơn thời hạn của thiết bị này',
  'settings.pair.name': 'Tên (không bắt buộc; thiết bị mới tự đặt được)',
  'settings.pair.namePlaceholder': 'Điện thoại',
  'settings.pair.make': 'Tạo mã',

  'settings.about.title': 'Về {name}',
  'settings.about.description':
    'Terminal + Remote: điều khiển công cụ CLI từ bất cứ đâu',
  'settings.about.author': 'Tác giả',
  'settings.about.available': 'Đã có v{version}',
  'settings.about.docs': 'Tài liệu',
  'settings.about.changelog': 'Nhật ký thay đổi',
  'settings.about.issue': 'Báo lỗi',
  'settings.about.apps': 'Ứng dụng khác của tác giả',
  'settings.about.apps.aiTeamKit':
    'Bộ skill cho Claude Code, Cursor và Codex, hỗ trợ cả nhóm từ lúc nhận yêu cầu đến khi phát hành',
  'settings.about.apps.githubFlex':
    'Tiện ích trình duyệt giúp bạn dùng GitHub hiệu quả hơn',
  'settings.about.apps.specpin':
    'Ghim đặc tả nghiệp vụ luôn cập nhật lên từng phần tử của giao diện web',
  'settings.about.apps.tabRest':
    'Tiện ích Chrome tự tạm ngưng các tab không dùng đến để giải phóng bộ nhớ',
  'settings.about.apps.all': 'Xem tất cả dự án',
  'settings.about.support': 'Ủng hộ dự án',
  'settings.about.sponsor': 'Tài trợ',
  'settings.about.coffee': 'Cà phê',
  'settings.transfer.intro':
    'Chuyển cài đặt của trình duyệt này sang trình duyệt khác: xuất ra, rồi nhập vào bên đó. Thông báo và huy hiệu ứng dụng vẫn đặt riêng trên từng thiết bị.',
  'settings.transfer.save': 'Lưu ra file',
  'settings.transfer.copy': 'Sao chép',
  'settings.transfer.copied': 'Đã sao chép cài đặt',
  'settings.transfer.copyFailed': 'Không sao chép được cài đặt',
  'settings.transfer.saveFailed': 'Không lưu được file',
  'settings.transfer.importFile': 'Nhập từ file…',
  'settings.transfer.fileLabel': 'File cài đặt để nhập',
  'settings.transfer.paste': 'Hoặc dán cài đặt đã xuất',
  'settings.transfer.review': 'Xem trước',
  'settings.transfer.readFailed': 'Không đọc được file',
  'settings.transfer.error.json': 'Đây không phải JSON',
  'settings.transfer.error.format':
    'Đây không phải file cài đặt xuất từ Termote',
  'settings.transfer.error.version':
    'Cài đặt này đến từ bản Termote mới hơn: hãy cập nhật bản này trước',
  'settings.transfer.error.tooLarge': 'Nội dung lớn hơn {size} KiB',
  'settings.transfer.applied_other': 'Đã áp dụng {count} thay đổi',
  'settings.key.terminalFontSize': 'Cỡ chữ terminal',
  'settings.key.sidebarFilter': 'Phiên hiện trong sidebar',
  'settings.key.sidebarWidth': 'Độ rộng sidebar',
  'settings.key.sidePanelWidth': 'Độ rộng bảng Files',
  'settings.key.filesTree': 'Hiện danh sách file bên cạnh file đang mở',
  'settings.key.filesTreeWidth': 'Độ rộng danh sách file',
  'settings.key.markdownPreview': 'Hiện Markdown đã dựng',
  'settings.key.markdownOutline': 'Hiện mục lục bên cạnh Markdown',
  'settings.key.markdownEditLayout': 'Bố cục Markdown khi sửa',
  'settings.key.tablePreview': 'Hiện CSV và TSV dạng bảng',
  'settings.key.svgPreview': 'Hiện SVG dạng ảnh',
  'settings.key.drawingPreview': 'Hiện file Excalidraw dạng bản vẽ',
  'settings.key.findIncludeIgnored': 'Tìm file: gồm cả file bị bỏ qua',
  'settings.key.searchCase': 'Tìm nội dung: phân biệt hoa thường',
  'settings.key.searchWord': 'Tìm nội dung: khớp cả từ',
  'settings.key.searchRegex': 'Tìm nội dung: biểu thức chính quy',
  'settings.key.pasteBuffer': 'Bộ đệm dán',
  'settings.key.shortcut': 'Phím tắt: {command}',
  'settings.diff.titleProposal': 'Cài đặt agent đề xuất',
  'settings.diff.titleImport': 'Nhập cài đặt',
  'settings.diff.intro': 'Chỉ trình duyệt này thay đổi.',
  'settings.diff.stale':
    'Agent vừa có đề xuất mới hơn. Hãy đóng bảng này rồi xem đề xuất mới.',
  'settings.diff.gone':
    'Đề xuất này đã hết hạn hoặc không còn trên server. Hãy nhờ agent đề xuất lại.',
  'settings.diff.nothing': 'Trình duyệt này không có gì thay đổi.',
  'settings.diff.setting': 'Cài đặt',
  'settings.diff.before': 'Hiện tại',
  'settings.diff.after': 'Mới',
  'settings.diff.apply': 'Áp dụng',
  'settings.diff.default': 'mặc định',
  'settings.diff.unset': 'chưa đặt',
  'settings.diff.none': 'không có',
  'settings.diff.empty': 'trống',
  'settings.diff.on': 'bật',
  'settings.diff.off': 'tắt',
  'settings.diff.inTerminal': 'cả trong terminal',
  'settings.diff.skip.unknown': 'Bỏ qua: phiên bản này chưa có cài đặt này',
  'settings.diff.skip.invalid': 'Bỏ qua: giá trị không hợp lệ',
  'settings.diff.skip.device': 'Bỏ qua: không dùng được trên thiết bị này',
  'settings.diff.skip.deviceOnly': 'Bỏ qua: chỉ đặt trên từng thiết bị',
  'settings.diff.skip.noTheme':
    'Bỏ qua: trình duyệt này không có theme đó cho chế độ này',
  'settings.diff.skip.themesFull': 'Bỏ qua: đã có {max} theme',
  'settings.diff.colorTheme': 'Theme của bạn',
  'settings.diff.themeNew': 'chưa có',
  'settings.diff.themeInUse': 'đang dùng',
  'settings.diff.changed':
    'Theme của bạn vừa thay đổi ở tab khác nên chưa có gì được áp dụng. Hãy xem lại bảng này.',
  'settings.diff.failed':
    'Bộ nhớ của trình duyệt đã đầy hoặc bị chặn: chưa có gì được áp dụng.',
  // Cài đặt > Máy, Skill và log trong Termote trên máy này (components/machines-section.tsx,
  // logs-section.tsx, skills-section.tsx), chỉ trong app desktop
  'settings.tools.error.unreachable':
    'Ứng dụng không kết nối được tới Termote này.',
  // Cài đặt > Mạng LAN (components/lan-network-section.tsx)
  'settings.group.lan': 'Mạng LAN',
  'settings.lan.access': 'Thiết bị khác',
  'settings.lan.block': 'Chặn thiết bị khác ở mạng lạ',
  'settings.lan.blockDesc':
    'Khi bật, chỉ thiết bị cùng dải mạng với một mạng tin cậy mới vào được. Mọi thiết bị khác đều bị chặn, kể cả qua VPN hay một Wi-Fi khác. Máy này luôn vào được.',
  'settings.lan.served':
    'Hiện chỉ thiết bị trong dải mạng {subnets} vào được qua mạng LAN.',
  'settings.lan.noEffect':
    'Chưa có hiệu lực: hệ thống này không cho Termote biết máy đang ở mạng nào.',
  'settings.lan.fileUnusable':
    'Không đọc được danh sách mạng đã lưu, nên không mạng nào được tin cậy và Termote coi như đang chặn. Khi bạn tắt công tắc này, Termote tạo danh sách mới; file cũ vẫn được giữ trong cùng thư mục.',
  'settings.lan.trusted': 'Mạng tin cậy',
  'settings.lan.none': 'Chưa có mạng tin cậy nào.',
  'settings.lan.inUse': 'Đang dùng',
  'settings.lan.added': 'Thêm ngày {date}',
  'settings.lan.forget': 'Bỏ tin cậy',
  'settings.lan.forgetNamed': 'Bỏ tin cậy {subnet}',
  'settings.lan.unidentified': 'Chưa nhận ra được',
  'settings.lan.unidentifiedDesc':
    'Các card mạng đang nối vào mạng có router không trả lời, như phần lớn VPN. Không thể tin cậy những mạng này.',
  'settings.lan.cutTitle': 'Trang này có thể mất kết nối',
  'settings.lan.cutBlock': 'Chặn',
  'settings.lan.cutBlockBody':
    'Bạn đang mở trang này từ một thiết bị khác. Khi bật chặn, Termote có thể chặn luôn thiết bị này. Muốn hoàn tác, hãy mở Termote trên chính máy đang chạy Termote, hoặc chạy trên máy đó: termote network block off',
  'settings.lan.cutForgetBody':
    'Bạn đang mở trang này từ một thiết bị khác. Nếu đang bật chặn và thiết bị này ở trong mạng đó, Termote sẽ chặn thiết bị này khi mạng không còn được tin cậy. Muốn hoàn tác, hãy mở Termote trên chính máy đang chạy Termote, hoặc chạy trên máy đó: termote network trust',
  'settings.lan.lost':
    'Kết nối bị đóng trước khi Termote trả lời. Nhiều khả năng thay đổi đã được áp dụng và có thể thiết bị này đang bị chặn.',
  'settings.lan.noAnswer':
    'Termote không trả lời nên có thể chưa có gì thay đổi. Hãy kiểm tra lại khi đã kết nối.',
  'settings.lan.undone': 'Kết nối bị ngắt và chưa có gì thay đổi. Hãy thử lại.',
  'settings.group.machines': 'Máy',
  'settings.machines.intro':
    'Các máy khác mà Termote này kết nối qua SSH, hiện ở thanh bên. Thêm máy sẽ dùng chính lệnh ssh của bạn (theo ~/.ssh/config, kể cả jump host); ứng dụng hỏi trước khi kết nối, cho bạn xem host key của máy, và hỏi lại trước khi cài bất cứ thứ gì lên đó.',
  'settings.machines.viewIntro':
    'Các máy khác mà Termote này kết nối qua SSH. Mở từng máy ở thanh bên.',
  'settings.machines.viewManage':
    'Để thêm, vô hiệu hóa hoặc xóa máy, hãy vào Cài đặt > Máy của ứng dụng desktop, hoặc chạy lệnh sau trên máy đang chạy Termote:',
  'settings.machines.none': 'Chưa có máy nào.',
  'settings.machines.remove': 'Xóa',
  'settings.machines.disable': 'Vô hiệu hóa',
  'settings.machines.enable': 'Bật lại',
  'settings.machines.disableNamed': 'Vô hiệu hóa {name}',
  'settings.machines.enableNamed': 'Bật lại {name}',
  'settings.machines.disabled':
    'Đã vô hiệu hóa {name}: Termote không kết nối tới máy này nữa.',
  'settings.machines.retryOnline': '{name} đã trực tuyến trở lại.',
  'settings.machines.retryStill': 'Vẫn chưa kết nối được {name}: {status}.',
  'settings.machines.retryFailed': 'Không thử lại {name} được.',
  'settings.machines.removeNamed': 'Xóa {name}',
  'settings.machines.removed':
    'Đã xóa {name} và gỡ khóa của Termote trên máy đó.',
  'settings.machines.removedKeyKept':
    'Đã xóa {name}. Khóa của Termote vẫn nằm trên máy đó.',
  'settings.machines.add': 'Thêm máy',
  'settings.machines.alias': 'Alias SSH hoặc tên máy',
  'settings.machines.aliasPlaceholder': 'pi',
  'settings.machines.aliasHint':
    'Một Host trong ~/.ssh/config, hoặc tên máy: chữ, số, dấu chấm, gạch ngang và gạch dưới.',
  'settings.machines.sshHosts': 'Có trong ~/.ssh/config của bạn:',
  'settings.machines.connect': 'Kết nối',
  'settings.machines.pending':
    'Chưa thêm xong {alias}: tiếp tục từ bước kiểm tra, hoặc hủy.',
  'settings.machines.continue': 'Tiếp tục',
  'settings.machines.checked': 'Đã kiểm tra {alias}.',
  'settings.machines.found': 'Trên đó đang chạy Termote {version}.',
  'settings.machines.notFound': 'Máy đó chưa có Termote.',
  'settings.machines.questions':
    'Khi thêm, ứng dụng sẽ hỏi từng câu dưới đây trong hộp thoại riêng:',
  'settings.machines.label': 'Tên hiện trong thanh bên (không bắt buộc)',
  'settings.machines.addIt': 'Thêm',
  'settings.machines.added': 'Đã thêm {name}: máy hiện trong thanh bên.',
  'settings.machines.noLogin':
    'Lệnh ssh của bạn chưa đăng nhập được vào máy đó mà không cần mật khẩu. Ứng dụng không bao giờ nhập mật khẩu SSH thay bạn: hãy đặt public key của bạn lên máy đó rồi thử lại.',
  'settings.machines.showKey': 'Xem public key của tôi',
  'settings.machines.noKey':
    'Bạn chưa có khóa SSH. Ứng dụng có thể tạo một khóa (ed25519) trong ~/.ssh, sau khi hỏi bạn.',
  'settings.machines.makeKey': 'Tạo khóa',
  'settings.machines.keyCreated': 'Đã tạo khóa: {path}',
  'settings.machines.keyIs': 'Public key của bạn ({path}, {fingerprint}):',
  'settings.machines.copyKey': 'Sao chép khóa',
  'settings.machines.step.login':
    'Đăng nhập vào máy đó như mọi khi (bằng mật khẩu của nó).',
  'settings.machines.step.unix':
    'Trên Linux hoặc macOS, chạy lệnh sau trên máy đó để thêm khóa vào ~/.ssh/authorized_keys.',
  'settings.machines.step.unixByHand':
    'Trên Linux hay macOS, thêm khóa thành một dòng ở cuối ~/.ssh/authorized_keys (chmod 700 ~/.ssh, chmod 600 cho file).',
  'settings.machines.step.windows':
    'Trên Windows (OpenSSH), file tương ứng là %USERPROFILE%\\.ssh\\authorized_keys; với tài khoản quản trị thì là C:\\ProgramData\\ssh\\administrators_authorized_keys.',
  'settings.machines.step.again': 'Rồi bấm Thử lại.',
  'settings.machines.tryAgain': 'Thử lại',
  'settings.machines.error.bad_alias':
    'Alias không hợp lệ: dùng một Host trong ~/.ssh/config hoặc tên máy (chữ, số, ., _, -), tối đa 64 ký tự.',
  'settings.machines.error.bad_label':
    'Tên phải dài từ 1 đến 64 ký tự, không có khoảng trắng ở đầu hoặc cuối.',
  'settings.machines.error.no_pending':
    'Không còn máy nào đang được thêm: hãy làm lại từ đầu.',
  'settings.machines.error.no_login':
    'Lệnh ssh của bạn vẫn chưa đăng nhập được vào máy đó mà không cần mật khẩu.',
  'settings.machines.error.no_host_key': 'Máy đó không đưa ra host key nào.',
  'settings.machines.error.not_found': 'Máy đó không còn trong danh sách.',
  'settings.machines.error.old':
    'Termote này quá cũ để thêm máy từ ứng dụng. Hãy cập nhật nó trước.',
  'settings.machines.error.oldDisable':
    'Termote này quá cũ để vô hiệu hóa một máy. Hãy cập nhật nó trước.',
  'settings.logs.title': 'Log',
  'settings.logs.intro':
    'Phần cuối log của Termote này. Log chỉ hiện trong ứng dụng, trừ khi bạn lưu ra file.',
  'settings.logs.which': 'Log nào',
  'settings.logs.server': 'Server',
  'settings.logs.all': 'Tất cả',
  'settings.logs.lines': 'Số dòng',
  'settings.logs.lastLines': '{n} dòng cuối',
  'settings.logs.follow': 'Theo dõi',
  'settings.logs.text': 'Log',
  'settings.logs.empty': 'Log đang trống.',
  'settings.logs.cut': 'Chỉ hiện phần cuối.',
  'settings.logs.refresh': 'Đọc lại',
  'settings.logs.save': 'Lưu thành file',
  'settings.logs.saved': 'Đã lưu log.',
  'settings.logs.saveFailed': 'Không lưu được log.',
  'settings.logs.clean': 'Làm trống log',
  'settings.logs.cleaned': 'Đã làm trống log.',
  'settings.logs.old':
    'Termote này quá cũ để làm trống log từ ứng dụng. Hãy cập nhật nó trước.',
  'settings.signOut.title': 'Đăng xuất',
  'settings.signOut.logout': 'Đăng xuất',
  'settings.signOut.logoutDesc':
    'Đăng xuất ứng dụng này khỏi server. Sau đó trang đăng nhập có nút Ghép cặp tự động, hoặc cho đăng nhập bằng người dùng khác qua mã ghép cặp hay mật khẩu.',
  'settings.signOut.logoutClear': 'Đăng xuất và xóa dữ liệu trên thiết bị này',
  'settings.signOut.logoutClearDesc':
    'Dành cho máy dùng chung: xóa luôn các tab, bản nháp, workspace đã ẩn và lịch sử lệnh mà ứng dụng này đang lưu.',
  'settings.signOut.logoutClearButton': 'Đăng xuất và xóa',
  'settings.group.desktopApp': 'Ứng dụng desktop',
  'settings.keywords.desktopApp':
    'khay hệ thống, chạy nền, đóng cửa sổ, thoát, dock, không cho máy ngủ, ngủ, pin, phím tắt toàn cục, zoom, phóng to, thu nhỏ, cỡ giao diện, cỡ chữ, đăng nhập, khởi động, tự khởi động, login, startup, cập nhật, tự cập nhật, tải bản mới',
  'settings.desktopApp.closeToBackground': 'Vẫn chạy nền khi đóng cửa sổ',
  'settings.desktopApp.closeToBackgroundDesc.tray':
    'Bạn vẫn nhận thông báo và thấy số agent đang chờ. Muốn thoát hẳn, chọn Thoát Termote trong menu của biểu tượng ở khay hệ thống.',
  'settings.desktopApp.closeToBackgroundDesc.dock':
    'Bạn vẫn nhận thông báo và thấy số đếm trên biểu tượng Dock. Muốn thoát hẳn, bấm Cmd+Q hoặc chọn Thoát trong menu của biểu tượng Dock.',
  'settings.desktopApp.autoDownloadUpdates': 'Tự tải bản cập nhật',
  'settings.desktopApp.autoDownloadUpdatesDesc':
    'Ứng dụng tự tải và kiểm tra bản mới ở chế độ nền, rồi chờ bạn khởi động lại. Thoát ứng dụng cũng sẽ cài bản đó. Server chỉ cập nhật khi bạn đồng ý.',
  'settings.desktopApp.debug': 'Chế độ gỡ lỗi',
  'settings.desktopApp.debugDesc':
    'Ghi thêm vào log của ứng dụng các lần bấm biểu tượng khay, thời gian menu phải chờ để dựng lại, và mỗi lần một cửa sổ hiện, ẩn, được chọn, thu nhỏ hay đóng, chỉ kèm số hiệu của cửa sổ: không bao giờ ghi tiêu đề, đường link hay nội dung. Tự tắt sau 24 giờ.',
  'settings.desktopApp.debugRunEnv':
    'Lần chạy này vẫn bật vì ứng dụng được mở với TERMOTE_DESKTOP_DEBUG=1; công tắc này không tắt được.',
  'settings.desktopApp.debugRunFlag':
    'Lần chạy này vẫn bật vì ứng dụng được mở với --debug; công tắc này không tắt được.',
  'settings.desktopApp.noTray':
    'Desktop của bạn không hiện biểu tượng khay hệ thống, nên đóng cửa sổ sẽ thoát Termote.',
  'settings.desktopApp.launchAtLogin': 'Mở Termote khi đăng nhập',
  'settings.desktopApp.launchAtLoginDesc.tray':
    'Termote mở ẩn trong khay hệ thống: thông báo và số agent đang chờ hoạt động ngay.',
  'settings.desktopApp.launchAtLoginDesc.dock':
    'Termote mở ẩn trong Dock: thông báo và số đếm trên biểu tượng hoạt động ngay.',
  'settings.desktopApp.launchAtLoginDesc.minimised':
    'Termote mở thu nhỏ, vì desktop của bạn không hiện biểu tượng khay hệ thống.',
  'settings.desktopApp.launchAtLogin.disabled.windows':
    'Mục này đang tắt trong danh sách ứng dụng khởi động của Windows. Hãy bật lại ở đó.',
  'settings.desktopApp.launchAtLogin.disabled.linux':
    'Mục này đang tắt trong cài đặt tự khởi động của desktop. Hãy bật lại ở đó.',
  'settings.desktopApp.launchAtLogin.unverified':
    'macOS có thể tắt mục này trong Cài đặt hệ thống > Cài đặt chung > Mục đăng nhập.',
  'settings.desktopApp.launchAtLogin.managedByPolicy':
    'Tổ chức của bạn quản lý cài đặt này.',
  'settings.desktopApp.launchAtLogin.openSettings': 'Mở cài đặt khởi động',
  'settings.desktopApp.linkHandler': 'Link termote://',
  'settings.desktopApp.linkHandlerDesc':
    'Link termote:// mở tab hay pane tương ứng trong ứng dụng này, chỉ trên thiết bị này.',
  'settings.desktopApp.linkHandlerUse': 'Dùng bản này để mở link termote://',
  'settings.desktopApp.linkHandlerRemove': 'Thôi mở bằng bản này',
  'settings.desktopApp.linkHandlerThis': 'Bản này đang mở các link này.',
  'settings.desktopApp.linkHandlerOther':
    'Hiện có ứng dụng khác đang mở các link này.',
  'settings.desktopApp.linkHandlerInstalled': 'Do bộ cài đặt thiết lập.',
  'settings.desktopApp.launchAtLogin.reason.dev':
    'Không dùng được ở bản phát triển.',
  'settings.desktopApp.launchAtLogin.reason.dmg':
    'Hãy kéo Termote ra khỏi ảnh đĩa trước.',
  'settings.desktopApp.launchAtLogin.reason.translocated':
    'Hãy chạy Termote từ thư mục Applications trước.',
  'settings.desktopApp.launchAtLogin.reason.extracted':
    'Hãy chạy chính file AppImage, không chạy bản đã giải nén.',
  'settings.desktopApp.launchAtLogin.reason.temp':
    'Hãy chuyển Termote ra khỏi thư mục tạm trước.',
  'settings.desktopApp.launchAtLogin.reason.store':
    'Bản Microsoft Store chưa dùng được tính năng này.',
  'settings.desktopApp.error': 'Ứng dụng desktop không phản hồi. Hãy thử lại.',
  'settings.desktopApp.log.title': 'Log của ứng dụng desktop',
  'settings.desktopApp.log.intro':
    'Những gì ứng dụng desktop tự ghi lại. Log nằm trên máy này, trừ khi bạn lưu ra file; hãy xem qua trước khi đính kèm vào báo lỗi.',
  'settings.desktopApp.log.folder': 'Thư mục:',
  'settings.desktopApp.log.crash':
    'Ứng dụng đã bị sập một lần: file {file} trong thư mục log chứa những gì ứng dụng ghi lại lúc đó.',
  'settings.desktopApp.log.readFailed': 'Không đọc được log.',
  'settings.desktopApp.log.openFolder': 'Mở thư mục log',
  'settings.desktopApp.log.openFailed': 'Không mở được thư mục log.',
  'settings.desktopApp.log.openUnavailable':
    'Hệ thống này không có trình quản lý file nào để ứng dụng mở.',
  'settings.desktopApp.log.dump': 'Ghi goroutine dump',
  'settings.desktopApp.log.dumped':
    'Đã ghi {file} vào thư mục log. Khi ứng dụng bị treo, hãy đính kèm file này cùng log vào báo lỗi.',
  'settings.desktopApp.log.dumpBusy':
    'Đang ghi một bản dump. Hãy thử lại sau giây lát.',
  'settings.desktopApp.log.dumpTooFast':
    'Vừa ghi một bản dump cách đây vài giây. Hãy thử lại sau giây lát.',
  'settings.desktopApp.log.dumpFailed': 'Không ghi được bản dump.',
  'settings.desktopApp.zoom.title': 'Cỡ giao diện',
  'settings.desktopApp.zoom.desc':
    '{mod} + và {mod} − đổi cỡ ở mọi cửa sổ, {mod} 0 đưa về như cũ.',
  'settings.desktopApp.zoom.smaller': 'Thu nhỏ giao diện',
  'settings.desktopApp.zoom.larger': 'Phóng to giao diện',
  'settings.desktopApp.zoom.reset': 'Đặt lại',
  'settings.desktopApp.awake.title': 'Không cho máy ngủ',
  'settings.desktopApp.awake.whileWorking':
    'Không cho máy ngủ khi agent đang làm việc',
  'settings.desktopApp.awake.desc':
    'Máy không tự ngủ khi còn agent của Termote này đang làm việc, và thêm tối đa khoảng một giờ nếu còn việc sắp chạy tiếp (việc kế tiếp trong Kế hoạch, lượt kiểm tra, giờ agent tự hẹn, lệnh chạy nền). Màn hình vẫn tắt được, và gập laptop thì máy vẫn ngủ.',
  'settings.desktopApp.awake.onBattery': 'Cả khi dùng pin',
  'settings.desktopApp.awake.status.holding_other':
    'Đang giữ máy không ngủ: {count} agent đang làm việc',
  'settings.desktopApp.awake.status.holdingPending':
    'Đang giữ máy không ngủ: còn việc sắp chạy tiếp',
  'settings.desktopApp.awake.status.battery': 'Tạm dừng: đang dùng pin',
  'settings.desktopApp.awake.status.noAgents':
    'Hiện không có agent nào đang làm việc',
  'settings.desktopApp.awake.status.unreachable':
    'Đang chờ: chưa kết nối được server Termote',
  'settings.desktopApp.awake.status.unsupported': 'Desktop này không hỗ trợ',
  'settings.desktopApp.awake.status.failed':
    'Hệ thống từ chối; xem log của ứng dụng',
  'settings.desktopApp.shortcuts.title': 'Phím tắt toàn cục',
  'settings.desktopApp.shortcuts.desc':
    'Dùng được cả khi ứng dụng khác đang ở phía trước hoặc Termote đang ẩn. Mặc định chưa gán phím nào, bạn tự chọn.',
  'settings.desktopApp.shortcuts.toggle': 'Hiện hoặc ẩn Termote',
  'settings.desktopApp.shortcuts.nextWaiting': 'Agent đang chờ tiếp theo',
  'settings.desktopApp.shortcuts.notSet': 'Chưa đặt',
  'settings.desktopApp.shortcuts.needsModifier':
    'Hãy bấm kèm {mod} hoặc {meta}',
  'settings.desktopApp.shortcuts.portal':
    'Desktop của bạn mới quyết định tổ hợp phím được dùng: xác nhận hoặc đổi trong cài đặt bàn phím của hệ thống.',
  'settings.desktopApp.shortcuts.unsupported':
    'Desktop này không cho ứng dụng dùng phím tắt toàn cục.',
  'settings.desktopApp.shortcuts.status.taken':
    'Ứng dụng khác hoặc hệ thống đang dùng phím này. Hãy chọn phím khác.',
  'settings.desktopApp.shortcuts.status.refused':
    'Desktop của bạn không cho dùng phím tắt này.',
  'settings.desktopApp.shortcuts.error.taken':
    'Ứng dụng khác đang dùng phím này; phím cũ vẫn giữ nguyên.',
  'settings.desktopApp.shortcuts.error.bad':
    'Không dùng được phím này làm phím tắt toàn cục.',
  'settings.group.skills': 'Skill',
  'settings.skills.intro':
    'Skill điều phối đi kèm Termote giúp Claude Code và Codex theo dõi và điều khiển các agent trong những pane khác. Skill chỉ nằm trong thư mục riêng của nó; gỡ skill không xóa gì khác.',
  'settings.skills.installed': 'Đã cài · v{version}',
  'settings.skills.outdated': 'Đã cài, bản cũ hơn · v{version}',
  'settings.skills.notInstalled': 'Chưa cài',
  'settings.skills.notConfigured': 'Chưa có trên máy này: hãy cài agent trước.',
  'settings.skills.foreign':
    'Đã có một skill cùng tên không do Termote cài, nên Termote không động tới nó.',
  'settings.skills.plugin':
    'Plugin Termote (có cùng skill này) cũng đã được cài.',
  'settings.skills.install': 'Cài',
  'settings.skills.installFor': 'Cài cho {name}',
  'settings.skills.update': 'Cập nhật',
  'settings.skills.uninstall': 'Gỡ',
  'settings.skills.uninstallFor': 'Gỡ cho {name}',
  'settings.skills.old':
    'Termote này quá cũ để cài skill từ ứng dụng. Hãy cập nhật nó trước.',
  'settings.alertWebhook': 'Gửi thêm tới',
  'settings.alertWebhook.desc':
    'Server này gửi thêm cảnh báo về agent và việc tới một dịch vụ khác',
  'settings.alertWebhook.keywords':
    'webhook, ntfy, slack, discord, telegram, json, chat, điện thoại',
  'settings.alertWebhook.preset.off': 'Tắt',
  'settings.alertWebhook.preset.ntfy': 'ntfy',
  'settings.alertWebhook.preset.slack': 'Slack',
  'settings.alertWebhook.preset.discord': 'Discord',
  'settings.alertWebhook.preset.telegram': 'Telegram',
  'settings.alertWebhook.preset.json': 'JSON tới URL bất kỳ',
  'settings.alertWebhook.warning':
    'Tin nhắn mang tên máy, workspace, tab, pane và tiêu đề việc tới dịch vụ này dưới dạng văn bản thường. Chỉ nên gửi vào kênh hoặc cuộc trò chuyện riêng tư của bạn.',
  'settings.alertWebhook.url': 'URL webhook',
  'settings.alertWebhook.token': 'Bot token',
  'settings.alertWebhook.chatId': 'Chat ID',
  'settings.alertWebhook.keep': 'Để trống thì giữ giá trị đã lưu',
  'settings.alertWebhook.ntfyHint':
    'Server ntfy có mật khẩu thì thêm ?auth=… vào URL. Nên dùng https://.',
  'settings.alertWebhook.saved': 'Đã lưu: {target}',
  'settings.alertWebhook.save': 'Lưu',
  'settings.alertWebhook.test': 'Gửi thử',
  'settings.alertWebhook.sent': 'Đã gửi',
  'settings.alertWebhook.lastError': 'Lần gửi gần nhất lỗi: {error} ({ago})',
  'settings.alertWebhook.unreachable':
    'Link trong tin nhắn chỉ mở được trên máy này. Hãy mở Termote bằng địa chỉ LAN hoặc Tailscale rồi lưu lại.',
  'settings.alertWebhook.noLink':
    'Tin nhắn sẽ không có link vì Termote chưa lưu địa chỉ nào để thiết bị khác mở được. Hãy mở Termote bằng địa chỉ LAN hoặc Tailscale rồi lưu lại.',
  'settings.alertWebhook.blocked': 'Cần bạn',
  'settings.alertWebhook.done': 'Lượt đã xong',
  'settings.alertWebhook.jobReview': 'Việc chờ xem lại',
  'settings.alertWebhook.jobCiFailed': 'Check không đạt',
  'settings.alertWebhook.jobMerged': 'Đã merge pull request',
  'settings.alertWebhook.jobPrReview': 'Pull request có review mới',
  'settings.alertWebhook.jobDispatchFailed':
    'Termote không khởi động được việc',
  'settings.alertWebhook.scheduleMissed': 'Một lượt theo lịch chưa chạy',
  'settings.alertWebhook.link': 'Link tới pane',
  'settings.alertWebhook.offTitle': 'Ngừng gửi cảnh báo?',
  'settings.alertWebhook.offBody':
    'Termote sẽ xóa nơi nhận {preset} đã lưu khỏi server này.',
  'settings.alertWebhook.offConfirm': 'Ngừng gửi',
} satisfies Translation<typeof en>
