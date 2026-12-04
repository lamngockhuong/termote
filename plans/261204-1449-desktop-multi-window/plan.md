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
bị, phím tắt và cách cấp token như cửa sổ chính. Webview vẫn không tự mở cửa sổ nào.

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
| 2 | [Phase 2: Route /desktop/window và kiểm tra link](./phase-02-window-route.md) | Pending |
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
9. Hộp thoại lưu file (`/desktop/save`) gắn vào cửa sổ đã gửi request.
10. Bản web của PWA: `openInWindow`, `openMachineInWindow`, `openInMain` vẫn dùng `window.open`/`window.opener` như
    cũ (test vitest hiện có không đổi).
11. `docs/security-invariants/desktop.md` cập nhật mục "Desktop windows and device permissions" và "Desktop proxy"
    trong cùng thay đổi; `go test ./...` trong `desktop/`, vitest các file chạm tới, `tsc --noEmit`, `go vet` và
    biome đều qua.

## Rủi ro bảo mật (tóm tắt, chi tiết ở từng phase)

| Rủi ro | Biện pháp |
|---|---|
| Trang (hoặc script lọt vào main frame) mở cửa sổ tới trang ngoài app rồi trang đó nhận token | Go chỉ ghép URL từ `core.AppOrigin()` cộng một link tương đối khớp ngữ pháp chặt; token chỉ cấp khi tài liệu có scheme và host của app (giữ nguyên kiểm tra hiện có cho mỗi cửa sổ) |
| Chèn ký tự vào link để thoát khỏi chuỗi JS khi Go điều hướng | Điều hướng bằng `SetURL` với URL đã ghép, hoặc `ExecJS` chỉ qua `jsString`; ngữ pháp link chỉ cho ký tự an toàn trong URL |
| Script lặp mở cửa sổ làm treo máy | Giới hạn số cửa sổ phụ (đề xuất 8) và nhịp tạo (một cửa sổ mỗi 250 ms) |
| Cửa sổ phụ giả làm cửa sổ chính để đóng cửa sổ khác | Go xác định cửa sổ gửi qua `x-wails-window-id` do Wails ghi đè; route "về cửa sổ chính" chỉ đóng chính cửa sổ gửi, chỉ khi nó là cửa sổ phụ Go đã tạo |
| Cửa sổ phụ thiếu quyền hoặc phím tắt như cửa sổ chính (Wails cấp mọi quyền mặc định trên Windows) | Một hàm dựng `WebviewWindowOptions` chung cho mọi cửa sổ; test kiểm tra cửa sổ phụ có `windowPermissions()` |
| Cửa sổ WebView2 tự mở vẫn xuất hiện | Không bỏ chặn nào ở `desktop-net.ts`; `window.open` vẫn trả `null` |
| Một script ở main frame đã có token gọi route này | Chấp nhận, như các route `/desktop/*` khác: script đó đã dùng được proxy; route chỉ mở thêm trang của chính app |

## Quyết định cần người dùng chọn

Xem `## Câu hỏi còn mở` ở cuối; mỗi câu có phương án đề xuất, plan viết theo phương án đề xuất.

## Câu hỏi còn mở

1. Đóng cửa sổ chính khi còn cửa sổ phụ: đóng hết và thoát app (đề xuất, giữ hành vi "đóng là thoát" hiện tại),
   hay giữ cửa sổ phụ và chỉ thoát khi cửa sổ cuối đóng?
2. Đổi Termote đích hoặc trang offline: đóng cửa sổ phụ (đề xuất; link của chúng thuộc đích cũ), hay đưa chúng về
   `/` của đích mới?
3. Giới hạn số cửa sổ phụ: 8 (đề xuất), số khác, hay không giới hạn?
4. Tiêu đề cửa sổ phụ: cố định "Termote — <nhãn đích>" (đề xuất, không thêm route), hay theo `document.title` của
   trang (cần thêm một route có token để trang báo tiêu đề)?
5. Click thông báo khi đã có cửa sổ phụ đang mở đúng pane đó: vẫn mở ở cửa sổ chính (đề xuất, đơn giản và đoán
   trước được), hay đưa cửa sổ phụ đó lên?
6. Reload (Ctrl/Cmd+Shift+R) trong cửa sổ phụ: tải lại chính trang của cửa sổ đó (đề xuất), hay đưa cửa sổ chính về
   `/` như hiện nay?

<!-- slug: desktop-multi-window -->
