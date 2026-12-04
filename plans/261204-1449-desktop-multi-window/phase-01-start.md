---
title: "Phase 1: Spike hành vi Wails trên ba OS"
status: completed
priority: P1
effort: "4h"
dependencies: []
---

# Phase 1: Spike hành vi Wails trên ba OS

## Overview

Xác nhận bằng một bản build thử (không merge) những giả định mà Phase 2–4 dựa vào, trên Windows (WebView2),
macOS (WKWebView) và Linux (WebKitGTK 6.0, GTK 4). Kết quả ghi vào
`plans/reports/261204-1449-spike-desktop-multi-window.md`; một giả định sai thì sửa phase liên quan trước khi làm
tiếp.

## Đã kiểm chứng bằng mã nguồn, không cần spike [RT-5]

Red team đã đọc mã nguồn Wails v3.1.0 và xác nhận các điểm sau trên cả ba OS; spike chỉ quan sát lại chúng khi tiện,
không tốn máy thật cho chúng:

- `x-wails-window-id` được ghi đè bằng ID của webview native (`pkg/application/application.go:391-403`); request
  Windows dựng từ cửa sổ native với bộ lọc `"*"` và `COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL`
  (`webview_window_windows.go:2541-2545`, `:2817`, gồm fetch, điều hướng và tài nguyên con); macOS
  (`application_darwin_shared.go:244-256`); Linux GTK 4 (`linux_cgo.go:1666-1680`). ID cửa sổ tăng dần, không dùng
  lại (`webview_window.go:278-283`).
- `NewWithOptions` gọi từ goroutine bất kỳ tự chuyển việc tạo sang main thread (`webview_window.go:513`).
- `SetURL` điều hướng bằng API native trên cả ba OS, không qua `ExecJS` (`linux_cgo.go:1382`,
  `webview_window_darwin.go:1437`, `webview_window_windows.go:424`).
- Callback `Window.OnCreate` chạy trong `addAndRun` trước khi cửa sổ chạy (`window_manager.go:60-71`).

## Requirements

- [ ] Thứ tự hook [RT-5]: với callback `OnCreate` (Phase 3), cửa sổ phụ tạo sau `app.Run` nhận token ở lần nạp đầu,
      kể cả khi PWA đã có trong cache và nạp rất nhanh; đóng cửa sổ ngay sau khi mở vẫn gỡ nó khỏi tập.
- [ ] `SetURL` tới một URL chỉ khác fragment (cửa sổ chính từ `/#/s/a/b` sang `/#/s/c/d` qua "Open in main window")
      nạp lại cả trang hay chỉ đổi hash; ghi lại để Phase 4 biết trang có cần tự xử lý `hashchange` không.
- [ ] Danh sách cho phép của runtime Wails (quyết định số 7, Phase 2): trong bản build thử, log mọi lời gọi
      `/wails/runtime` (object, method, có chia phần không; không log thân) trong một phiên dùng đủ tính năng trên cả
      ba OS: sao chép và dán ở terminal, chat, file, diff; mở link ngoài; terminal; thông báo; lưu file; cửa sổ phụ;
      Settings. Kết quả dự kiến chỉ gồm Clipboard `SetText`/`Text` và Browser `OpenURL`; mọi cặp khác phải được giải
      thích (ai gọi, vì sao) trước khi thêm vào danh sách. Ghi luôn các đường dẫn `/wails/*` khác xuất hiện (Streams,
      tệp runtime) để Phase 2 biết chỉ lọc đúng `/wails/runtime`.
- [ ] Chia phần: sao chép một văn bản 600 KB (vượt ngưỡng 512 KB của runtime) và xác nhận runtime gửi phần 0 trước,
      tuần tự, với `object` và `method` đứng trước `args` trong phần 0, trên cả ba OS (WebKitGTK có thể gửi thân rỗng
      và đặt tham số vào query).
- [ ] `WindowRuntimeReady` bắn cho cửa sổ phụ sau mỗi lần tải trang, và `ExecJS` vào cửa sổ đó chỉ chạy ở main
      frame của nó.
- [ ] `SetURL` với URL tuyệt đối `wails://localhost/?machine=…#/s/…` (Windows `http://wails.localhost/…`) điều hướng
      đúng, giữ fragment.
- [ ] `localStorage` và cookie của webview dùng chung giữa các cửa sổ (WebView2 cùng user data folder, WKWebView
      cùng `websiteDataStore`, WebKitGTK cùng `WebKitNetworkSession`): cài đặt PWA đổi ở cửa sổ này có ở cửa sổ kia
      sau khi tải lại.
- [ ] Wails Streams (`termote-term`) chạy được đồng thời ở hai cửa sổ: hai terminal cùng nhận dữ liệu.
- [ ] Đóng cửa sổ chính khi còn cửa sổ phụ, với hook `WindowClosing` gọi `closeAll` (Phase 3): app thoát trên cả
      ba OS (không có hook thì Windows và Linux không thoát, `application_windows.go:360`,
      `application_linux_gtk4_shared.go:115`).
- [ ] `SetTitle` gọi qua `InvokeAsync` cho từng cửa sổ đổi đúng tiêu đề của cửa sổ đó trên thanh tiêu đề, thanh tác
      vụ (Windows), Dock và menu Window (macOS), danh sách cửa sổ (Linux); tiêu đề có dấu tiếng Việt và `●` hiện
      đúng.
- [ ] Phím tắt trong `KeyBindings` của cửa sổ phụ hoạt động ở chế độ tray (Windows, Linux có tray) và chế độ menu
      bar (macOS, GNOME không tray): ở chế độ menu bar, mục Reload tra `d.app.Window.Current()` [RT-6]; xác nhận
      `Current()` trả đúng cửa sổ đang focus khi accelerator được nhấn trong cửa sổ phụ.

## Implementation Steps

1. Tạo nhánh thử từ nhánh này; trong `desktop/main.go` thêm tạm một mục menu "New window (spike)" gọi
   `NewWithOptions` với cùng `opts`, và log header `x-wails-window-id` trong `Proxy.Middleware`.
2. `make build-desktop` trên từng OS (Linux trong máy này hoặc CI; macOS và Windows trên máy thật hoặc runner CI
   `workflow_dispatch` nếu có). Không dùng `ak host gate`.
3. Chạy từng mục ở Requirements, ghi kết quả (OS, phiên bản webview, đạt/không, ghi chú) vào báo cáo.
4. Bỏ nhánh thử; chỉ giữ báo cáo.

## Todo

- [ ] Build thử trên Linux
- [ ] Build thử trên Windows
- [ ] Build thử trên macOS
- [ ] Viết báo cáo spike và sửa Phase 2–4 nếu giả định sai

## Success Criteria

Báo cáo có kết quả cho từng mục trên cả ba OS. Mục nào không đạt có phương án thay thế ghi trong phase liên quan
(ví dụ: nếu cửa sổ phụ vẫn lỡ `WindowRuntimeReady` dù đã dùng `OnCreate`, thì tạo cửa sổ với URL `about:blank`,
gắn hook, rồi `SetURL` tới link).

## Risk

- Không có máy macOS: dùng runner CI macOS chỉ build được, không chạy GUI; mục nào cần GUI trên macOS ghi
  "chưa kiểm" và đưa vào checklist thủ công ở Phase 5 (issue #1143 đang theo dõi việc chạy trên Mac thật).
