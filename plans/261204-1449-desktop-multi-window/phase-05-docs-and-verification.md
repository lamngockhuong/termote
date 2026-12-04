---
title: "Phase 5: Invariant, tài liệu và kiểm tra trên ba OS"
status: in-progress
priority: P1
effort: "6h"
dependencies: [3, 4]
---

# Phase 5: Invariant, tài liệu và kiểm tra trên ba OS

## Overview

Cập nhật invariant bảo mật và tài liệu trong cùng thay đổi với code (quy tắc trong `CLAUDE.md`), rồi chạy app thật
trên từng OS theo một checklist.

## Files

- Modify: `docs/security-invariants/desktop.md`
- Modify: `docs/security-invariants/README.md` (thêm "Desktop window titles" vào danh sách của mục desktop)
- Modify: `desktop/README.md` (bảng file: `windows.go`)
- Modify: `docs/key-files.md` (`desktop/windows.go`, `pwa/src/utils/desktop-windows.ts`)
- Modify: `docs/system-architecture.md` (nếu đoạn về app desktop nói "một cửa sổ")
- Modify: `website/src/content/docs/installation/desktop.mdx` và bản `vi/` (một câu: app mở được cửa sổ riêng như
  trên trình duyệt), rồi `make llms` và commit `llms-full.txt`/`llms-small.txt`
- Modify: `docs/self-test-checklist.md` (mục mới cho app desktop nhiều cửa sổ)

## Requirements

- [ ] `desktop.md`, mục **Desktop windows and device permissions** viết lại:
      - webview vẫn không tự mở cửa sổ: `window.open` trả `null`, click link có `target` mở cửa sổ mới vẫn bị chặn ở
        capture phase, lý do WebView2 giữ nguyên;
      - chỉ Go mở cửa sổ, qua `POST /desktop/window` (token, Origin, `Sec-Fetch-Site`, JSON, 4 KB), chỉ trên link
        khớp ngữ pháp (`/`, tùy chọn `?machine=` 16 hex, fragment rỗng hoặc `#/s/`/`#/overview` với tập ký tự đã
        nêu, cả link tối đa 3584 byte), URL ghép từ origin của app, tối đa 8 cửa sổ phụ (chỗ giữ trước khi tạo, dưới
        khóa), một cửa sổ mỗi 250 ms;
      - hook token và hook đóng của mọi cửa sổ gắn trong `Window.OnCreate`, trước khi webview nạp trang;
      - mọi cửa sổ dựng bằng cùng tùy chọn: cùng `windowPermissions()` (camera, micro, vị trí bị từ chối trên mọi
        OS), cùng phím tắt;
      - mọi cửa sổ nhận token theo cùng điều kiện (main frame, scheme và host của app);
      - `POST /desktop/window/main` chỉ đóng chính cửa sổ gửi, xác định bằng `x-wails-window-id` mà Wails ghi đè
        (trang không đặt được), và chỉ khi đó là cửa sổ phụ Go đã tạo;
      - đổi đích (cửa sổ phụ đóng **trước** khi proxy chuyển sang đích mới), trang offline, cập nhật app đóng cửa sổ
        phụ; đóng cửa sổ chính đóng tất cả, và một cửa sổ đang tạo dở khi đó tự đóng (bộ đếm `epoch`);
      - cửa sổ phụ dùng chung token và quyền với cửa sổ chính; trang không đổi tiêu đề, đóng hay ẩn cửa sổ qua runtime
        Wails, vì proxy chặn object `Window` ở `/wails/runtime` (mục Desktop proxy).
- [ ] `desktop.md`, mục mới **Desktop window titles** (thêm tên vào danh sách của `README.md`): trang báo
      `document.title` qua `POST /desktop/title` (token, Origin, `Sec-Fetch-Site`, JSON, 2 KB); Go lọc chặt hơn quy tắc
      tên của thông báo (ký tự điều khiển, định dạng, vô hình, đổi chiều, bộ chọn biến thể, ký tự trống bị bỏ; mọi
      loại dấu cách thành một dấu cách), cắt 128 ký tự; Go luôn tự thêm đuôi `" — Termote"` ngoài giới hạn 80 ký tự
      của phần trang, nên văn bản do trang, pane hay Máy khác đặt không đẩy được tên app ra khỏi tiêu đề [RT-14]; chỉ đặt tiêu đề của
      cửa sổ có ID trong `x-wails-window-id` (Wails ghi đè, trang không đặt được) khi đó là cửa sổ chính hoặc cửa sổ
      phụ Go đã tạo; nhãn đích do Go nối từ danh sách đích của nó; tiêu đề chỉ đi vào API tiêu đề native, không vào
      JS hay HTML; trang offline và đổi đích đặt lại tiêu đề dự phòng; không log tiêu đề. Đây là đường **duy nhất**
      trang đổi được tiêu đề: `Window.SetTitle` của runtime Wails bị proxy từ chối (mục Desktop proxy), và kênh native
      `System.invoke` không có lệnh đổi tiêu đề.
- [ ] `desktop.md`, mục **Desktop proxy**: thêm `window`, `window/main` và `title` vào danh sách route `/desktop/*` cần
      token. Viết lại câu về `/wails/*`: ngoài `sameOrigin`, `POST /wails/runtime` chỉ đi tới Wails khi cặp (object,
      method) nằm trong danh sách cho phép (Clipboard `SetText`/`Text`, Browser `OpenURL`, cộng những gì Phase 1 chứng
      minh là cần), đọc đúng như Wails đọc: thân JSON, hoặc query khi thân rỗng, hai nguồn phải khớp; gửi chia phần
      chỉ đi tiếp khi phần 0 được cho phép và chunk-id đã được ghi nhớ (tối đa 16, 60 s); mọi thứ khác 403
      `desktop_refused`, mặc định đóng; danh sách ghim theo Wails và `@wailsio/runtime` 3.1.0 (test thất bại khi nâng
      bản). Câu "No Wails service is bound: the page reaches Go only through these routes, Streams, and the clipboard and
      browser-open calls" giữ nguyên và giờ được proxy bảo đảm thay vì chỉ dựa vào việc không bind service.
- [ ] `desktop.md`, mục **Desktop notifications**: click mở ở cửa sổ chính (ghi rõ khi có nhiều cửa sổ).
- [ ] `desktop.md`, mục **Desktop save**: hộp thoại gắn vào cửa sổ gửi request.
- [ ] Checklist thủ công, chạy trên Windows, Linux (GNOME không tray và một desktop có tray) và macOS (hoặc ghi
      "chưa kiểm" kèm issue #1143):
      - [ ] Máy trong sidebar mở cửa sổ mới trên Máy đó; cửa sổ chính giữ nguyên.
      - [ ] File trong Files và diff trong Changes mở cửa sổ `solo`; "Open in main window" đưa file đó về cửa sổ
            chính và đóng cửa sổ phụ.
      - [ ] Tab/pane và overview từ header; Mod+Enter trong palette.
      - [ ] Shift+click mở cửa sổ 1100×800.
      - [ ] Mở 9 cửa sổ: lần thứ 9 hiện toast "quá nhiều cửa sổ". Nhấp đúp "Open in new window": mở đúng một cửa sổ,
            không có toast [RT-12].
      - [ ] Cửa sổ Máy cho server này và cho một Máy khác đều mở được [RT-1]; diff của một file đổi tên dưới đường dẫn
            sâu có tên tiếng Việt mở được trong cửa sổ riêng [RT-13].
      - [ ] Terminal ở cửa sổ phụ gõ và nhận được; terminal ở cửa sổ chính vẫn chạy.
      - [ ] DevTools (bản debug) trong cửa sổ phụ: `window.__termoteDesktopToken` không còn trên window sau khi trang
            nhận; `window.open('/')` trả `null`; `navigator.mediaDevices.getUserMedia({video:true})` bị từ chối.
      - [ ] Lưu file từ cửa sổ phụ: hộp thoại nằm trên cửa sổ phụ.
      - [ ] Đổi đích (Windows có WSL): cửa sổ phụ đóng trước khi cửa sổ chính nạp đích mới; terminal của cửa sổ phụ
            không kết nối lại tới đích mới [RT-11].
      - [ ] Dừng server **rồi bấm Reload ở cửa sổ chính** (app không tự chuyển sang trang offline khi server dừng;
            chỉ `refresh()` làm việc đó, `desktop/main.go:283-288`) [RT-3]: cửa sổ chính sang trang offline, cửa sổ phụ
            đóng, tiêu đề về tiêu đề dự phòng. Khởi động lại server, bấm "Try again": PWA trở lại và "Open in new
            window" mở được ngay [RT-2].
      - [ ] Đóng cửa sổ chính khi còn cửa sổ phụ: app thoát hết.
      - [ ] Thông báo khi cửa sổ phụ đang focus: không có thông báo native (trang hiện banner); click thông báo khi
            app ở nền đưa cửa sổ chính lên.
      - [ ] Reload trong cửa sổ phụ chỉ tải lại cửa sổ đó, ở cả chế độ tray (Windows, Linux có tray) và menu bar
            (macOS, GNOME không tray) [RT-6]; Reload ở cửa sổ chính đưa nó về `/` như trước.
      - [ ] "Open in main window" từ một cửa sổ phụ đang focus, rồi chuyển sang app khác: thông báo native vẫn hiện
            [RT-7].
      - [ ] Tiêu đề: đổi tab hoặc mở file trong cửa sổ chính và cửa sổ phụ, tiêu đề mỗi cửa sổ đổi theo trong khoảng
            1 giây (thanh tiêu đề, thanh tác vụ hoặc Dock); có agent chờ thì có `●`; hai đích thì có nhãn đích ở cuối.
      - [ ] Tiêu đề có ký tự lạ: trong một pane chạy `printf '\033]2;A\u202eB\a'` (tiêu đề pane có ký tự đổi chiều)
            rồi mở pane đó: tiêu đề cửa sổ không có ký tự đổi chiều.
      - [ ] Runtime Wails: trong DevTools (bản debug) của cửa sổ phụ và cửa sổ chính, gọi `Window.SetTitle('x')`,
            `Window.Close()`, `Window.Hide()` của `@wailsio/runtime`: cả ba bị từ chối, cửa sổ không đổi. Sao chép một
            đoạn lớn hơn 512 KB và dán lại: vẫn được. "Open link" ra trình duyệt hệ thống vẫn được.
      - [ ] Tiêu đề pane dài 200 ký tự toàn ký tự trống `U+2800` và chữ: tiêu đề cửa sổ vẫn kết thúc bằng
            `— Termote` [RT-14]. Phiên bản server chỉ còn ở menu.
- [ ] Bản web: E2E hiện có về "Open in new window" vẫn qua trên CI (không chạy cả bộ E2E trên máy này).

## Implementation Steps

1. Sửa `desktop.md` theo các ý trên, giữ văn phong hiện có (tiếng Anh, câu đầy đủ).
2. Sửa tài liệu còn lại; `make fmt-check`; `make llms` sau khi sửa mdx.
3. Chạy checklist trên từng OS; ghi kết quả vào mô tả PR khi triển khai (không nêu tên workspace hay dự án thật,
   ảnh chụp chỉ từ server demo).
4. Chạy `atk:security` cho thay đổi này trước khi mở PR (quy tắc của repo cho review bảo mật).

## Todo

- [ ] `desktop.md` (kể cả mục Desktop window titles) và README của invariant
- [ ] Tài liệu desktop, key-files, kiến trúc, website (EN + VI) và `make llms`
- [ ] Checklist ba OS
- [ ] Review bảo mật bằng `atk:security`

## Success Criteria

Mọi mục checklist đạt trên Windows và Linux; macOS đạt hoặc được ghi "chưa kiểm" có lý do; `desktop.md` mô tả
đúng code (người review so từng câu với `windows.go` và `proxy.go`).

## Risk

- Tài liệu lệch code khi Phase 1 đổi thiết kế (ví dụ phương án ID cửa sổ thay thế). Giảm: viết `desktop.md` sau
  khi code Phase 2–4 xong, không viết trước.
