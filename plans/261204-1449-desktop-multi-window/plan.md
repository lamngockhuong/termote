---
title: "Desktop app: Mở trong cửa sổ mới"
description: "App desktop (Wails v3) mở một Máy, một file/diff, một tab/pane hoặc overview trong cửa sổ riêng do Go tạo, như PWA trên trình duyệt."
status: pending
priority: P2
effort: "4d"
tags: [desktop, wails, pwa, security]
created: 2026-12-04
---

# Desktop app: Mở trong cửa sổ mới

## Tổng quan

PWA trên trình duyệt có "Open in new window" cho bốn chỗ: một Máy (`sidebar-machines.tsx`, `openMachineInWindow`),
một file hoặc diff (`file-viewer.tsx`, `diff-viewer.tsx` qua `openFileWindow`), tab/pane đang xem và overview
(`openInWindow` với `solo=1`, kể cả Mod+Enter trong command palette). Bản desktop tắt hết các nút này
(`otherWindows = desktop && !isDesktop()` ở `pwa/src/App.tsx:423`), vì `window.open` trong webview trả `null`
và cửa sổ WebView2 tự mở không do Wails phục vụ (request tới `wails.localhost` rơi vào cổng 80 loopback, không
có token proxy).

Plan này cho phép app mở các cửa sổ đó, nhưng **chỉ Go tạo cửa sổ**: trang gọi `POST /desktop/window` (cần token,
Origin như các route `/desktop/*` khác), Go kiểm tra link rồi tạo `WebviewWindow` của Wails với cùng quyền thiết
bị, phím tắt và cách cấp token như cửa sổ chính. Webview vẫn không tự mở cửa sổ nào. Tiêu đề của mọi cửa sổ
theo `document.title` của trang, báo cho Go qua `POST /desktop/title`.

## Kết quả mong muốn, ràng buộc, ngoài phạm vi

- **Kết quả**: trong app desktop, bốn lối "Open in new window" hoạt động như trên trình duyệt; cửa sổ phụ có
  "Open in main window" đưa link về cửa sổ chính rồi tự đóng.
- **Ràng buộc**: giữ mọi invariant trong `docs/security-invariants/desktop.md` (token chỉ vào main frame của trang
  app, proxy kiểm tra token và Origin, `window.open` vẫn trả `null`, click link mở cửa sổ mới vẫn bị chặn ở capture
  phase). Không bind Wails service. Bản web của PWA không đổi hành vi.
- **Ngoài phạm vi**: nhớ vị trí và kích thước cửa sổ giữa các lần chạy; kéo tab giữa các cửa sổ; mở cửa sổ phụ
  cho một Termote đích khác (target) cùng lúc; ký code (issue #1143).

## Phương án đã so sánh

| Phương án | Cách làm | Kết luận |
|---|---|---|
| A. Route `POST /desktop/window`, Go tạo cửa sổ (đề xuất ban đầu) | Trang gửi link, Go kiểm tra và gọi `d.app.Window.NewWithOptions` | **Chọn.** Khớp với cách app đang mở mọi thứ qua route có token; một chỗ kiểm tra link; Wails phục vụ cửa sổ mới như cửa sổ chính |
| B. Bắt sự kiện mở cửa sổ của webview (`NewWindowRequested` của WebView2, `create` của WebKitGTK, `createWebViewWith…` của WKWebView) | Cho `window.open` chạy rồi Go chặn ở tầng native | Loại: Wails v3.1.0 không xử lý sự kiện nào trong ba sự kiện này (đã tìm trong `pkg/application`), phải sửa Wails trên ba OS; trang lại phải bỏ chặn `window.open`, đúng chỗ invariant đang khóa |
| C. Bind một Wails service `Windows.Open(link)` | Gọi qua runtime của Wails | Loại: invariant "No Wails service is bound" tồn tại để trang chỉ tới Go qua các route có token; service sẽ mở thêm một mặt tiếp xúc không qua proxy |

Chi tiết đã kiểm chứng trong Wails v3.1.0 (module cache):

- `WindowManager.NewWithOptions`, `GetByID`, `GetAll`, `WebviewWindow.Close`, `OnWindowEvent`,
  `RegisterHook(WindowClosing)` đều có; `WebviewWindowOptions` có `Name`, `Permissions`, `KeyBindings` theo từng
  cửa sổ.
- Mỗi request tài nguyên đi qua `webViewAssetRequest.Header()`, hàm này **ghi đè** `x-wails-window-id` (và
  `x-wails-window-name`) bằng ID của webview gửi request (`pkg/application/application.go:391-400`), nên trang không
  giả được ID cửa sổ. Go dùng header này để biết request đến từ cửa sổ nào (cửa sổ phụ nào xin "Open in main
  window", hộp thoại lưu file gắn vào cửa sổ nào). Phase 1 xác nhận điều này trên cả ba OS.
- App thoát khi cửa sổ **cuối cùng** đóng: Windows (`application_windows.go:360`, trừ khi
  `Windows.DisableQuitOnLastWindowClosed`), Linux (`application_linux_gtk4_shared.go:115`), macOS
  (`Mac.ApplicationShouldTerminateAfterLastWindowClosed: true` ở `desktop/main.go`), nên khi còn cửa sổ phụ, đóng cửa sổ chính sẽ **không** thoát app trừ khi
  Go tự đóng các cửa sổ phụ (Phase 3).

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Phase 1: Spike hành vi Wails trên ba OS](./phase-01-start.md) | Pending |
| 2 | [Phase 2: Route /desktop/window, /desktop/title và kiểm tra link](./phase-02-window-route.md) | Pending |
| 3 | [Phase 3: Go quản lý nhiều cửa sổ](./phase-03-go-windows.md) | Pending |
| 4 | [Phase 4: PWA bản desktop mở cửa sổ qua Go](./phase-04-pwa-desktop-windows.md) | Pending |
| 5 | [Phase 5: Invariant, tài liệu và kiểm tra trên ba OS](./phase-05-docs-and-verification.md) | Pending |

Thứ tự: 1 → 2 → 3 → 4 → 5. Phase 2 và 4 chạm các file khác nhau (Go `desktop/internal/core` và `pwa/src`), có thể
làm song song sau khi Phase 2 chốt hình dạng request/response.

## Tiêu chí chấp nhận

1. Trong app desktop, bốn lối sau mở một cửa sổ Wails mới có nội dung đúng: Máy trong sidebar, file trong Files,
   diff trong Changes, tab/pane đang xem hoặc overview (nút trên header và Mod+Enter trong palette). Shift chỉ đổi
   kích thước cửa sổ (1100×800 như `POPUP_FEATURES`), không đổi nội dung.
2. "Open in main window" trong cửa sổ phụ đưa cửa sổ chính tới link đó (bỏ `solo`), đưa cửa sổ chính lên trước,
   rồi đóng cửa sổ phụ. Cửa sổ chính không có nút này.
3. `POST /desktop/window` từ chối (không tạo cửa sổ): thiếu token hoặc token sai (403 `desktop_refused`), Origin
   khác hoặc `Sec-Fetch-Site` khác `same-origin` (403), phương thức khác POST (405), không phải JSON hoặc thân lớn
   hơn 4 KB (415/413/400), link không khớp ngữ pháp ở Phase 2 (400 `bad_link`), vượt giới hạn số cửa sổ (429
   `too_many_windows`), chưa có đích hoặc trang offline đang hiện (409 `not_ready`).
4. Mỗi cửa sổ phụ nhận token chỉ khi tài liệu ở main frame có scheme và host của app (cùng đoạn kiểm tra như
   `desktop/main.go:166-169`); khung sandbox Mermaid trong cửa sổ phụ không nhận token.
5. `window.open` trong mọi cửa sổ vẫn trả `null`; click link của app có `target` mở cửa sổ mới vẫn bị chặn ở capture
   phase; link tới host khác vẫn sang trình duyệt hệ thống. Test hiện có trong `desktop-net.test.ts` vẫn qua.
6. Mỗi cửa sổ phụ có cùng `windowPermissions()` (camera, micro, vị trí bị từ chối) và cùng phím tắt Reload/Quit.
7. Đổi Termote đích, trang offline, cập nhật app thành công: cửa sổ phụ đóng; cửa sổ chính xử lý như hiện nay.
   Đóng cửa sổ chính đóng mọi cửa sổ phụ và app thoát như trước.
8. Click thông báo vẫn đưa **cửa sổ chính** lên và mở link; `quiet()` coi app là đang được nhìn khi **bất kỳ** cửa
   sổ nào hiện và có focus.
9. Tiêu đề của mỗi cửa sổ (chính và phụ) theo `document.title` của trang trong cửa sổ đó, có nhãn đích ở cuối khi
   có hơn một đích; đổi tab hoặc file thì tiêu đề đổi theo trong khoảng 1 giây. `POST /desktop/title` từ chối
   thiếu token, Origin khác, không phải JSON, thân quá 2 KB, ID cửa sổ lạ; tiêu đề có ký tự điều khiển, định dạng,
   vô hình hoặc đổi chiều được lọc, dài hơn 128 ký tự bị cắt.
10. Hộp thoại lưu file (`/desktop/save`) gắn vào cửa sổ đã gửi request.
11. Bản web của PWA: `openInWindow`, `openMachineInWindow`, `openInMain` vẫn dùng `window.open`/`window.opener` như
    cũ (test vitest hiện có không đổi).
12. `docs/security-invariants/desktop.md` cập nhật mục "Desktop windows and device permissions" và "Desktop proxy",
    thêm mục "Desktop window titles"
    trong cùng thay đổi; `go test ./...` trong `desktop/`, vitest các file chạm tới, `tsc --noEmit`, `go vet` và
    biome đều qua.

## Rủi ro bảo mật (tóm tắt, chi tiết ở từng phase)

| Rủi ro | Biện pháp |
|---|---|
| Trang (hoặc script lọt vào main frame) mở cửa sổ tới trang ngoài app rồi trang đó nhận token | Go chỉ ghép URL từ `core.AppOrigin()` cộng một link tương đối khớp ngữ pháp chặt; token chỉ cấp khi tài liệu có scheme và host của app (giữ nguyên kiểm tra hiện có cho mỗi cửa sổ) |
| Chèn ký tự vào link để thoát khỏi chuỗi JS khi Go điều hướng | Điều hướng bằng `SetURL` với URL đã ghép, hoặc `ExecJS` chỉ qua `jsString`; ngữ pháp link chỉ cho ký tự an toàn trong URL |
| Script lặp mở cửa sổ làm treo máy | Giới hạn 8 cửa sổ phụ và nhịp tạo một cửa sổ mỗi 250 ms |
| Cửa sổ phụ giả làm cửa sổ chính để đóng cửa sổ khác | Go xác định cửa sổ gửi qua `x-wails-window-id` do Wails ghi đè; route "về cửa sổ chính" chỉ đóng chính cửa sổ gửi, chỉ khi nó là cửa sổ phụ Go đã tạo |
| Cửa sổ phụ thiếu quyền hoặc phím tắt như cửa sổ chính (Wails cấp mọi quyền mặc định trên Windows) | Một hàm dựng `WebviewWindowOptions` chung cho mọi cửa sổ; test kiểm tra cửa sổ phụ có `windowPermissions()` |
| Cửa sổ WebView2 tự mở vẫn xuất hiện | Không bỏ chặn nào ở `desktop-net.ts`; `window.open` vẫn trả `null` |
| Tiêu đề chứa văn bản không tin cậy (tiêu đề pane do chương trình trong terminal hoặc agent đặt, tên file) giả dạng giao diện hệ thống hoặc chứa ký tự đổi chiều | Go lọc bằng đúng quy tắc của tên trong thông báo (`unsafeRune` trong `desktop/internal/core/notify.go`), cắt còn 128 ký tự, rỗng thì dùng tiêu đề dự phòng; tiêu đề chỉ đi vào API tiêu đề native, không vào JS hay HTML |
| Một cửa sổ đổi tiêu đề của cửa sổ khác | Go chỉ đổi tiêu đề của cửa sổ có ID trong `x-wails-window-id` (Wails ghi đè, trang không đặt được), và chỉ khi đó là cửa sổ chính hoặc cửa sổ phụ Go đã tạo |
| Script có token gọi `/desktop/title` liên tục | Chấp nhận: chỉ làm đổi tiêu đề của chính cửa sổ đó; Go bỏ qua tiêu đề trùng với tiêu đề hiện tại; trang chỉ gửi khi tiêu đề đổi, sau 250 ms không đổi thêm |
| Một script ở main frame đã có token gọi route này | Chấp nhận, như các route `/desktop/*` khác: script đó đã dùng được proxy; route chỉ mở thêm trang của chính app |

## Quyết định đã chốt (2026-12-04)

| # | Câu hỏi | Quyết định |
|---|---|---|
| 1 | Đóng cửa sổ chính khi còn cửa sổ phụ | Đóng hết cửa sổ phụ và thoát app (giữ hành vi "đóng là thoát" hiện tại) |
| 2 | Đổi Termote đích, hoặc trang offline hiện | Đóng mọi cửa sổ phụ; link của chúng thuộc đích cũ |
| 3 | Giới hạn | Tối đa 8 cửa sổ phụ, tạo nhiều nhất một cửa sổ mỗi 250 ms |
| 4 | Tiêu đề cửa sổ | **Theo `document.title` của trang** (tab, file đang mở), qua route có token `POST /desktop/title`: cùng kiểm tra token, Origin, `Sec-Fetch-Site`; giới hạn độ dài; loại ký tự điều khiển, định dạng, vô hình và đổi chiều; chỉ đổi tiêu đề của chính cửa sổ gửi (`x-wails-window-id`). Cửa sổ chính dùng chung cơ chế (xem dưới) |
| 5 | Click thông báo | Luôn mở ở cửa sổ chính |
| 6 | Reload (Ctrl/Cmd+Shift+R) | Chỉ tải lại cửa sổ đang dùng; ở cửa sổ chính vẫn đưa về `/` và kiểm tra lại đích như hiện nay |

**Cửa sổ chính dùng chung cơ chế tiêu đề.** Hiện Go đặt tiêu đề cửa sổ chính là "Termote — <nhãn đích> (server
<phiên bản>)" (`refresh()` trong `desktop/main.go`), còn `document.title` mà PWA đã tính sẵn (`pageTitle()` trong
`pwa/src/utils/page-title.ts`: tab hoặc file đang mở, Máy, dấu ● khi có agent chờ) bị bỏ qua. Dùng một cơ chế
cho mọi cửa sổ thì không còn hai nguồn tiêu đề, và người dùng phân biệt được các cửa sổ trong thanh tác vụ.
Hệ quả, đã ghi vào Phase 3: phiên bản server không còn trong tiêu đề, chỉ còn ở mục "Server version …" của menu
(đã có sẵn); nhãn đích vẫn được Go nối vào cuối khi có hơn một đích; trang offline và lúc trang chưa báo tiêu đề
dùng tiêu đề dự phòng "Termote — <nhãn đích>" do Go đặt.

<!-- slug: desktop-multi-window -->
