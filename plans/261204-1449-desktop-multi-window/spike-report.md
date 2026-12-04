# Spike: nhiều cửa sổ trong app desktop (Wails v3.1.0)

Ngày: 2026-12-04. Chương trình spike độc lập (không vào repo): một app Wails v3.1.0 tối giản, cùng cách cấp token
như `desktop/main.go`, tự chạy các kiểm tra và ghi log; trang của nó nạp `@wailsio/runtime` 3.1.0 thật (bản `dist`
trong `node_modules`).

| OS | Webview | Cách chạy |
|---|---|---|
| Linux | WebKitGTK 2.52.6 (GTK 4.22.4), WSLg 1.0.73 | build tại chỗ, chạy dưới WSLg |
| Windows | WebView2 (bản cài sẵn của máy) | cross-compile `GOOS=windows`, chạy từ `%TEMP%` qua `cmd.exe` (WSL interop) |
| macOS | WKWebView | **chưa kiểm**: không có máy Mac; theo dõi ở issue #1143 |

## Kết quả

| Mục (Phase 1) | Linux | Windows | Ghi chú |
|---|---|---|---|
| Hook trong `Window.OnCreate`: cửa sổ phụ tạo sau `app.Run` nhận token ở lần nạp đầu | Đạt | Đạt | trang spike nạp từ asset nhúng, rất nhanh |
| Cửa sổ phụ nhận token lại sau `location.reload()` (`WindowRuntimeReady` mỗi lần nạp) | Đạt | Đạt | |
| Đóng cửa sổ ngay sau khi tạo: hook `WindowClosing` vẫn chạy, cửa sổ bị gỡ khỏi `GetByID` | Đạt | Đạt | |
| `x-wails-window-id` đúng ID của cửa sổ gửi (1 chính, 2 phụ) | Đạt | Đạt | |
| `SetURL` tuyệt đối `…/?machine=<16 hex>#/s/a/b/c?solo=1` giữ query và fragment | Đạt | Đạt | |
| `SetURL` chỉ khác fragment (`/` → `/#/s/x/y/z`, rồi `/#/s/…` → `/#/s/…`) | chỉ `hashchange` | chỉ `hashchange` | **không** tải lại trang; Phase 4 dựa vào xử lý `hashchange` sẵn có của PWA |
| `localStorage` dùng chung giữa các cửa sổ | Đạt | Đạt | |
| Khung sandbox (`iframe sandbox`) không có token | Đạt | Đạt | `ExecJS` chỉ chạy ở main frame |
| Đóng cửa sổ chính khi còn cửa sổ phụ, hook `WindowClosing` đóng cửa sổ phụ: app thoát | Đạt | Đạt | |
| `app.Window.Current()` sau `Focus()` cửa sổ phụ | Đạt | Đạt | Windows: `IsFocused()` của cả hai cửa sổ trả `false` khi tiến trình chạy nền (Windows không cho tiến trình nền lấy foreground), nhưng `Current()` đúng |
| `SetTitle` qua `InvokeAsync` | gọi không lỗi | gọi không lỗi | hiển thị trên thanh tác vụ/Dock cần mắt người: checklist Phase 5 |
| Phím tắt `KeyBindings` ở cửa sổ phụ | chưa kiểm | chưa kiểm | cần bàn phím thật: checklist Phase 5 |
| Wails Streams ở hai cửa sổ cùng lúc | chưa kiểm | chưa kiểm | checklist Phase 5 (terminal trong cửa sổ phụ) |

### Lời gọi `/wails/runtime` quan sát được

Trang chỉ gọi Clipboard `SetText` (object 1, method 0) và `Text` (1, 1). Mọi lời gọi gửi thân JSON, không dùng query
(kể cả WebKitGTK 2.52). Import `@wailsio/runtime` không tự gọi `/wails/runtime` (tín hiệu runtime-ready đi qua
`System.invoke` native); các đường `/wails/*` khác chỉ có `HEAD /wails/custom.js`.

| Lời gọi | Linux | Windows |
|---|---|---|
| `Clipboard.SetText("hi")` | 1 request, thân 44 byte | như Linux |
| 600 K ký tự ASCII | chia phần: phần 0 (524 288 byte, `object` và `method` đứng đầu), phần 1 (90 154 byte), tuần tự | như Linux |
| 512 000 ký tự `Ắ` (3 byte UTF-8 mỗi ký tự) | **không chia**, một thân 1 536 042 byte | như Linux |

Runtime so ngưỡng 512 K bằng `bodyStr.length` (đơn vị UTF-16), còn cắt phần theo byte UTF-8, nên một thân không chia
có thể tới khoảng 1,5 MiB.

## Giả định của plan bị bác bỏ, và cách sửa (không đổi quyết định nào)

1. **Giới hạn 1 MiB cho thân không chia** (Phase 2) làm hỏng sao chép văn bản nhiều byte lớn (bảng trên). Sửa: giới
   hạn 2 MiB.
2. **Đọc `object`/`method` ở phần 0 của gửi chia phần** không đủ an toàn: Wails ghép mọi phần rồi `json.Unmarshal`
   cả thân, và Go lấy giá trị của khóa trùng **cuối cùng**. Phần 0 nói Clipboard, phần sau thêm `,"object":6,…`
   thì Wails gọi `Window`. Sửa (vẫn là quyết định số 7, chặt hơn): proxy tự giữ các phần (tối đa 16 lần gửi cùng lúc,
   60 s, cùng giới hạn số phần và cỡ phần như Wails), ghép đủ rồi kiểm cặp (object, method) trên **cả thân** bằng đúng
   cách Wails giải mã, và chỉ chuyển cho Wails một request không chia đã ghép. Wails không bao giờ thấy một phần nào.

Hai thay đổi này nằm trong cách hiện thực Phase 2; mục tiêu, danh sách cho phép và mã lỗi giữ nguyên.

## macOS

Mọi mục trên macOS ghi "chưa kiểm" và đưa vào checklist thủ công của Phase 5; đã ghi vào issue #1143.
