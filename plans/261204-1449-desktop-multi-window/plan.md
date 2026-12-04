---
title: "Desktop app: Mở trong cửa sổ mới"
description: "App desktop (Wails v3) mở một Máy, một file/diff, một tab/pane hoặc overview trong cửa sổ riêng do Go tạo, như PWA trên trình duyệt."
status: in-progress
priority: P2
effort: "4.5d"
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
theo `document.title` của trang, báo cho Go qua `POST /desktop/title`. Proxy chỉ cho trang gọi những phương thức
runtime Wails mà PWA dùng (Clipboard, Browser), nên trang không tự đổi tiêu đề hay đóng cửa sổ qua runtime.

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
  window", hộp thoại lưu file gắn vào cửa sổ nào). Red team đã xác nhận điều này trong mã nguồn của cả ba OS (Phase 1, mục "Đã kiểm chứng bằng mã nguồn").
- App thoát khi cửa sổ **cuối cùng** đóng: Windows (`application_windows.go:360`, trừ khi
  `Windows.DisableQuitOnLastWindowClosed`), Linux (`application_linux_gtk4_shared.go:115`), macOS
  (`Mac.ApplicationShouldTerminateAfterLastWindowClosed: true` ở `desktop/main.go`), nên khi còn cửa sổ phụ, đóng cửa sổ chính sẽ **không** thoát app trừ khi
  Go tự đóng các cửa sổ phụ (Phase 3).

## Phases

| # | Phase | Status |
|---|-------|--------|
| 1 | [Phase 1: Spike hành vi Wails trên ba OS](./phase-01-start.md) | Done |
| 2 | [Phase 2: Route /desktop/window, /desktop/title, kiểm tra link và lọc runtime Wails](./phase-02-window-route.md) | Done |
| 3 | [Phase 3: Go quản lý nhiều cửa sổ](./phase-03-go-windows.md) | Done |
| 4 | [Phase 4: PWA bản desktop mở cửa sổ qua Go](./phase-04-pwa-desktop-windows.md) | Done |
| 5 | [Phase 5: Invariant, tài liệu và kiểm tra trên ba OS](./phase-05-docs-and-verification.md) | Đang làm (checklist thủ công trên ba OS) |

Spike (Phase 1) điều chỉnh hai chi tiết mà không đổi quyết định nào: thân `/wails/runtime` không chia tối đa
2 MiB thay vì 1 MiB, và proxy tự ghép các phần của một lời gọi chia phần rồi kiểm cả thân. Xem
[spike-report.md](./spike-report.md); macOS chưa kiểm (issue #1143).

Thứ tự: 1 → 2 → 3 → 4 → 5. Phase 2 và 4 chạm các file khác nhau (Go `desktop/internal/core` và `pwa/src`), có thể
làm song song sau khi Phase 2 chốt hình dạng request/response.

## Tiêu chí chấp nhận

1. Trong app desktop, bốn lối sau mở một cửa sổ Wails mới có nội dung đúng: Máy trong sidebar, file trong Files,
   diff trong Changes, tab/pane đang xem hoặc overview (nút trên header và Mod+Enter trong palette). Shift chỉ đổi
   kích thước cửa sổ (1100×800 như `POPUP_FEATURES`), không đổi nội dung. Cửa sổ Máy (link không có fragment) và
   diff của file đổi tên có đường dẫn dài cũng mở được.
2. "Open in main window" trong cửa sổ phụ đưa cửa sổ chính tới link đó (bỏ `solo`), đưa cửa sổ chính lên trước,
   rồi đóng cửa sổ phụ. Cửa sổ chính không có nút này.
3. `POST /desktop/window` từ chối (không tạo cửa sổ): thiếu token hoặc token sai (403 `desktop_refused`), Origin
   khác hoặc `Sec-Fetch-Site` khác `same-origin` (403), phương thức khác POST (405), không phải JSON hoặc thân lớn
   hơn 4 KB (415/413/400), link không khớp ngữ pháp ở Phase 2 (400 `bad_link`), vượt giới hạn số cửa sổ (429
   `too_many_windows`, kể cả khi nhiều request đến cùng lúc), mở lại trong vòng 250 ms (429 `too_fast`, trang không
   báo gì), chưa có đích, cửa sổ chính đã đóng hoặc đích đổi trong lúc tạo (409 `not_ready`). Cửa sổ chính và cửa
   sổ phụ đều gọi được route này.
4. Mỗi cửa sổ phụ nhận token chỉ khi tài liệu ở main frame có scheme và host của app (cùng đoạn kiểm tra như
   `desktop/main.go:169-172`), kể cả khi trang nạp trước khi `NewWithOptions` trả về; khung sandbox Mermaid trong cửa sổ phụ không nhận token.
5. `window.open` trong mọi cửa sổ vẫn trả `null`; click link của app có `target` mở cửa sổ mới vẫn bị chặn ở capture
   phase; link tới host khác vẫn sang trình duyệt hệ thống. Test hiện có trong `desktop-net.test.ts` vẫn qua.
6. Mỗi cửa sổ phụ có cùng `windowPermissions()` (camera, micro, vị trí bị từ chối) và cùng phím tắt Reload/Quit.
7. Đổi Termote đích (cửa sổ phụ đóng trước khi proxy chuyển đích), `refresh()` đưa cửa sổ chính sang trang offline,
   cập nhật app thành công: cửa sổ phụ đóng; cửa sổ chính xử lý như hiện nay. Đóng cửa sổ chính đóng mọi cửa sổ phụ,
   kể cả cửa sổ đang tạo dở, và app thoát như trước. Reload chỉ tải lại cửa sổ đang dùng, ở cả chế độ tray và menu
   bar.
8. Click thông báo vẫn đưa **cửa sổ chính** lên và mở link; `quiet()` coi app là đang được nhìn khi **bất kỳ** cửa
   sổ nào hiện và có focus, hỏi trạng thái thật của từng cửa sổ, nên đóng một cửa sổ đang focus không làm mất thông
   báo.
9. Tiêu đề của mỗi cửa sổ (chính và phụ) theo `document.title` của trang trong cửa sổ đó, có nhãn đích ở cuối khi
   có hơn một đích; đổi tab hoặc file thì tiêu đề đổi theo trong khoảng 1 giây. `POST /desktop/title` từ chối
   thiếu token, Origin khác, không phải JSON, thân quá 2 KB, ID cửa sổ lạ; tiêu đề có ký tự điều khiển, định dạng,
   vô hình, đổi chiều hoặc ký tự trống được lọc, dài hơn 128 ký tự bị cắt; tiêu đề hiển thị luôn kết thúc bằng
   `" — Termote"` (cộng nhãn đích khi có hơn một đích) do Go thêm, bất kể trang báo gì.
10. Hộp thoại lưu file (`/desktop/save`) gắn vào cửa sổ đã gửi request.
11. Bản web của PWA: `openInWindow`, `openMachineInWindow`, `openInMain` vẫn dùng `window.open`/`window.opener` như
    cũ (test vitest hiện có không đổi).
12. `POST /wails/runtime` chỉ tới được Wails với Clipboard `SetText`/`Text`, Browser `OpenURL` (cộng những gì Phase 1
    chứng minh là cần); `Window.SetTitle`, `Close`, `Hide` và mọi object khác nhận 403 `desktop_refused` ở mọi cửa sổ,
    kể cả khi gửi qua query hay chia phần; sao chép văn bản lớn hơn 512 KB và mở link ngoài vẫn chạy.
13. `docs/security-invariants/desktop.md` cập nhật mục "Desktop windows and device permissions" và "Desktop proxy",
    thêm mục "Desktop window titles", trong cùng thay đổi; `go test ./...` trong `desktop/`, vitest các file chạm tới, `tsc --noEmit`, `go vet` và
    biome đều qua.

## Rủi ro bảo mật (tóm tắt, chi tiết ở từng phase)

| Rủi ro | Biện pháp |
|---|---|
| Trang (hoặc script lọt vào main frame) mở cửa sổ tới trang ngoài app rồi trang đó nhận token | Go chỉ ghép URL từ `core.AppOrigin()` cộng một link tương đối khớp ngữ pháp chặt; token chỉ cấp khi tài liệu có scheme và host của app (giữ nguyên kiểm tra hiện có cho mỗi cửa sổ) |
| Chèn ký tự vào link để thoát khỏi chuỗi JS khi Go điều hướng | Điều hướng bằng `SetURL` với URL đã ghép, hoặc `ExecJS` chỉ qua `jsString`; ngữ pháp link chỉ cho ký tự an toàn trong URL |
| Script lặp mở cửa sổ làm treo máy | Giới hạn 8 cửa sổ phụ và nhịp tạo một cửa sổ mỗi 250 ms, giữ chỗ dưới khóa trước khi tạo nên request song song không vượt giới hạn |
| Cửa sổ phụ của đích cũ gửi request hoặc mở terminal tới đích mới sau khi đổi đích (gõ nhầm vào terminal khác) | Đóng cửa sổ phụ và chờ chúng đóng xong trước khi proxy chuyển backend; bộ đếm `epoch` đóng cửa sổ tạo dở |
| Cửa sổ phụ không nhận token vì trang nạp trước khi Go gắn hook | Gắn hook trong `Window.OnCreate`, chạy trước khi cửa sổ nạp trang |
| Cửa sổ phụ giả làm cửa sổ chính để đóng cửa sổ khác | Go xác định cửa sổ gửi qua `x-wails-window-id` do Wails ghi đè; route "về cửa sổ chính" chỉ đóng chính cửa sổ gửi, chỉ khi nó là cửa sổ phụ Go đã tạo |
| Cửa sổ phụ thiếu quyền hoặc phím tắt như cửa sổ chính (Wails cấp mọi quyền mặc định trên Windows) | Một hàm dựng `WebviewWindowOptions` chung cho mọi cửa sổ; test kiểm tra cửa sổ phụ có `windowPermissions()` |
| Cửa sổ WebView2 tự mở vẫn xuất hiện | Không bỏ chặn nào ở `desktop-net.ts`; `window.open` vẫn trả `null` |
| Tiêu đề chứa văn bản không tin cậy (tiêu đề pane do chương trình trong terminal hoặc agent đặt, tên file, tên tab của một Máy khác qua SSH) giả dạng giao diện hệ thống, chứa ký tự đổi chiều, hoặc dùng ký tự trống để đẩy tên app ra khỏi tiêu đề | Go lọc chặt hơn quy tắc tên của thông báo (thêm nhóm `Cf`, bộ chọn biến thể, ký tự trống, gộp dấu cách), cắt phần trang còn 80 ký tự và luôn tự thêm đuôi `" — Termote"`; tiêu đề chỉ đi vào API tiêu đề native, không vào JS hay HTML |
| Trang đổi tiêu đề, đóng hoặc ẩn chính cửa sổ của nó qua runtime Wails (`/wails/runtime`, không cần token), bỏ qua bộ lọc tiêu đề | Proxy chỉ cho `/wails/runtime` đi tiếp với cặp (object, method) trong danh sách cho phép, đọc đúng như Wails đọc (thân JSON, query khi thân rỗng, phần 0 của gửi chia phần), mặc định từ chối; danh sách ghim theo Wails 3.1.0 (quyết định số 7, Phase 2) |
| Danh sách cho phép thiếu một lời gọi runtime mà app thật sự cần, làm hỏng một tính năng desktop | Phase 1 log mọi lời gọi trong một phiên dùng đủ tính năng trên ba OS; checklist Phase 5 thử sao chép lớn hơn 512 KB và mở link ngoài |
| Một cửa sổ đổi tiêu đề của cửa sổ khác | Go chỉ đổi tiêu đề của cửa sổ có ID trong `x-wails-window-id` (Wails ghi đè, trang không đặt được), và chỉ khi đó là cửa sổ chính hoặc cửa sổ phụ Go đã tạo |
| Script có token gọi `/desktop/title` liên tục | Chấp nhận: chỉ làm đổi tiêu đề của chính cửa sổ đó; Go bỏ qua tiêu đề trùng với tiêu đề hiện tại; trang chỉ gửi khi tiêu đề đổi, sau 250 ms không đổi thêm |
| Một script ở main frame đã có token gọi route này | Chấp nhận, như các route `/desktop/*` khác: script đó đã dùng được proxy; route chỉ mở thêm trang của chính app |

## Quyết định đã chốt (2026-12-04; số 7 chốt sau red team)

| # | Câu hỏi | Quyết định |
|---|---|---|
| 1 | Đóng cửa sổ chính khi còn cửa sổ phụ | Đóng hết cửa sổ phụ và thoát app (giữ hành vi "đóng là thoát" hiện tại) |
| 2 | Đổi Termote đích, hoặc trang offline hiện | Đóng mọi cửa sổ phụ; link của chúng thuộc đích cũ |
| 3 | Giới hạn | Tối đa 8 cửa sổ phụ, tạo nhiều nhất một cửa sổ mỗi 250 ms |
| 4 | Tiêu đề cửa sổ | **Theo `document.title` của trang** (tab, file đang mở), qua route có token `POST /desktop/title`: cùng kiểm tra token, Origin, `Sec-Fetch-Site`; giới hạn độ dài; loại ký tự điều khiển, định dạng, vô hình và đổi chiều; chỉ đổi tiêu đề của chính cửa sổ gửi (`x-wails-window-id`). Cửa sổ chính dùng chung cơ chế (xem dưới) |
| 5 | Click thông báo | Luôn mở ở cửa sổ chính |
| 6 | Reload (Ctrl/Cmd+Shift+R) | Chỉ tải lại cửa sổ đang dùng; ở cửa sổ chính vẫn đưa về `/` và kiểm tra lại đích như hiện nay |
| 7 | Runtime Wails (`/wails/runtime`) | **Chặn ở proxy ngay trong plan này** (sau red team, RT-15): chỉ để lại Clipboard `SetText`/`Text`, Browser `OpenURL`, Streams và những gì runtime cần; Phase 1 liệt kê chính xác; mọi lời gọi khác, kể cả object `Window`, nhận 403 |

**Cửa sổ chính dùng chung cơ chế tiêu đề.** Hiện Go đặt tiêu đề cửa sổ chính là "Termote — <nhãn đích> (server
<phiên bản>)" (`refresh()` trong `desktop/main.go`), còn `document.title` mà PWA đã tính sẵn (`pageTitle()` trong
`pwa/src/utils/page-title.ts`: tab hoặc file đang mở, Máy, dấu ● khi có agent chờ) bị bỏ qua. Dùng một cơ chế
cho mọi cửa sổ thì không còn hai nguồn tiêu đề, và người dùng phân biệt được các cửa sổ trong thanh tác vụ.
Hệ quả, đã ghi vào Phase 3: phiên bản server không còn trong tiêu đề, chỉ còn ở mục "Server version …" của menu
(đã có sẵn); nhãn đích vẫn được Go nối vào cuối khi có hơn một đích; trang offline và lúc trang chưa báo tiêu đề
dùng tiêu đề dự phòng "Termote — <nhãn đích>" do Go đặt.

## Red Team Review

### Session — 2026-12-04

**Findings:** 15 (15 accepted, 0 rejected), sau khi gộp phát hiện trùng của ba reviewer (Security Adversary,
Failure Mode Analyst, Assumption Destroyer; mức kiểm chứng Full)
**Severity breakdown:** 1 Critical, 7 High, 7 Medium

Mọi phát hiện đều có dẫn chứng `file:line`; các dẫn chứng then chốt (Finding 1, 2, 5, 8, 15) đã được kiểm lại
trong mã nguồn repo và Wails v3.1.0 trước khi áp dụng.

| # | Finding | Severity | Disposition | Applied To |
|---|---------|----------|-------------|------------|
| RT-1 | Ngữ pháp link từ chối cửa sổ Máy (link `/?machine=…` không có fragment) | Critical | Accept | Phase 2, 4, 5 |
| RT-2 | 409 `not_ready` khi "trang offline đang hiện" không có nguồn trạng thái, kẹt sau "Try again" | High | Accept: bỏ điều kiện offline khỏi `not_ready`; cờ `mainOffline` chỉ cho tiêu đề, có chỗ xóa rõ ràng | Phase 2, 3 |
| RT-3 | Dừng server không tự đưa cửa sổ chính sang trang offline; checklist kiểm một hành vi không tồn tại | Medium | Accept: checklist "dừng server rồi Reload" | Phase 5, plan.md |
| RT-4 | `closeAll` chạy đua với `openWindow` đang tạo; dùng `d.win` sau khi đã hủy; thứ tự khóa với main thread chưa định | High | Accept: giữ chỗ dưới khóa, `epoch`, `mainClosed`, quy tắc khóa | Phase 3 |
| RT-5 | Hook token và hook đóng gắn sau khi cửa sổ đã chạy; danh sách spike tốn máy cho điều mã nguồn đã trả lời | High | Accept: `Window.OnCreate`; spike đổi mục | Phase 1, 3, 5 |
| RT-6 | Reload ở chế độ menu bar (macOS, GNOME không tray) luôn tải lại cửa sổ chính | High | Accept: mục menu tra `Window.Current()` | Phase 1, 3, 5 |
| RT-7 | Theo dõi focus bằng sự kiện có thể kẹt "đang focus" và chặn mọi thông báo | High | Accept: `quiet()` hỏi trạng thái thật của từng cửa sổ | Phase 3, 5 |
| RT-8 | Tiêu chí "bản web không chứa `/desktop/window`" sẽ thất bại (bản web đã chứa `/desktop/prefs`) | Medium | Accept: thay bằng test chế độ web | Phase 4 |
| RT-9 | Test Phase 2 bắt `/desktop/window` từ chối cửa sổ chính, trái với yêu cầu | Medium | Accept: tách test theo route | Phase 2 |
| RT-10 | Tiêu đề dự phòng của `refresh()` chạy đua với tiêu đề trang; tiêu đề cửa sổ chính lẫn vào tập cửa sổ phụ | Medium | Accept: `applyTitle` duy nhất, map `pageTitles` riêng | Phase 3 |
| RT-11 | Đổi đích chuyển backend trước khi cửa sổ phụ đóng; terminal cửa sổ phụ có thể nối lại tới đích mới | High | Accept: đóng và chờ trước `SetBackend` | Phase 3, 5 |
| RT-12 | Nhịp 250 ms trả `too_many_windows`: nhấp đúp hiện toast sai | Medium | Accept: mã `too_fast`, trang im lặng | Phase 2, 3, 4, 5 |
| RT-13 | Giới hạn 2048 byte từ chối diff file đổi tên có đường dẫn dài | Medium | Accept: 3584 byte cho cả link | Phase 2, 5 |
| RT-14 | Văn bản không tin cậy chiếm trọn tiêu đề (cắt mất "Termote"); `unsafeRune` bỏ sót ký tự trống | High | Accept: đuôi do Go thêm, lọc chặt hơn | Phase 2, 3, 5 |
| RT-15 | Runtime Wails cho trang gọi `Window.SetTitle`/`Close`/`Hide` không cần token, bỏ qua bộ lọc | Medium | Accept: chặn ở proxy bằng danh sách cho phép (quyết định số 7) | Phase 1, 2, 5 |

### Whole-Plan Consistency Sweep

- Files reread: plan.md, phase-01-start.md, phase-02-window-route.md, phase-03-go-windows.md,
  phase-04-pwa-desktop-windows.md, phase-05-docs-and-verification.md
- Decision deltas checked: 9 (fragment rỗng cho cả hai route; giới hạn link 3584 byte; mã `too_fast`; `not_ready` bỏ
  điều kiện offline; `OnCreate`; `epoch`/`mainClosed`; `quiet()` không theo sự kiện; đuôi tiêu đề do Go thêm và bộ
  lọc mới; tiêu chí bản web bằng test thay grep)
- Reconciled stale references: 2048 byte, "trang offline đang hiện" trong `not_ready`, "tập focus/bộ đếm", "dừng server"
  trong checklist, `main.go:166-169`, `windowSet` kèm tiêu đề, test 403 của `/desktop/window`, grep `pwa/dist`
- Unresolved contradictions: 0

### Cập nhật sau quyết định số 7 (2026-12-04)

- Files reread: plan.md, cả năm phase
- Decision deltas checked: 1 (chặn object không dùng của runtime Wails ở proxy, thay cho "ghi rõ giới hạn")
- Reconciled stale references: 4 (câu hỏi mở số 1 đóng; dòng rủi ro runtime; RT-15 từ "để người dùng chọn" thành
  Accept; Phase 1 bỏ mục kiểm `x-wails-window-name` trên cửa sổ đang đóng, vì object `Window` bị chặn nên mục đó
  không còn ý nghĩa, thay bằng mục liệt kê lời gọi runtime và mục chia phần; Phase 5 bỏ câu "không phải đường duy
  nhất" ở mục tiêu đề)
- Unresolved contradictions: 0

## Câu hỏi còn mở

Không còn. Câu hỏi về runtime Wails đã chốt thành quyết định số 7 (chặn ở proxy).

<!-- slug: desktop-multi-window -->
