---
title: "Phase 1: Spike hành vi Wails trên ba OS"
status: todo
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

## Requirements

- [ ] `x-wails-window-id` có trong mọi request tài nguyên (`/api/*`, `/desktop/*`) của cả ba OS, và đúng ID của
      webview gửi, kể cả khi trang tự đặt header đó trong `fetch`.
- [ ] `d.app.Window.NewWithOptions` gọi từ goroutine của asset handler (không phải main thread) tạo cửa sổ an toàn
      trên GTK 4 và macOS; nếu không, phải bọc trong `application.InvokeSync`.
- [ ] `WindowRuntimeReady` bắn cho cửa sổ phụ sau mỗi lần tải trang, và `ExecJS` vào cửa sổ đó chỉ chạy ở main
      frame của nó.
- [ ] `SetURL` với URL tuyệt đối `wails://localhost/?machine=…#/s/…` (Windows `http://wails.localhost/…`) điều hướng
      đúng, giữ fragment; ghi lại SetURL dùng API điều hướng native hay `ExecJS` trên từng OS.
- [ ] `localStorage` và cookie của webview dùng chung giữa các cửa sổ (WebView2 cùng user data folder, WKWebView
      cùng `websiteDataStore`, WebKitGTK cùng `WebKitNetworkSession`): cài đặt PWA đổi ở cửa sổ này có ở cửa sổ kia
      sau khi tải lại.
- [ ] Wails Streams (`termote-term`) chạy được đồng thời ở hai cửa sổ: hai terminal cùng nhận dữ liệu.
- [ ] Đóng cửa sổ chính khi còn cửa sổ phụ: app có thoát không trên từng OS (dự kiến: không, trên Windows và
      Linux; macOS theo `ApplicationShouldTerminateAfterLastWindowClosed`).
- [ ] `SetTitle` gọi qua `InvokeAsync` cho từng cửa sổ đổi đúng tiêu đề của cửa sổ đó trên thanh tiêu đề, thanh tác
      vụ (Windows), Dock và menu Window (macOS), danh sách cửa sổ (Linux); tiêu đề có dấu tiếng Việt và `●` hiện
      đúng.
- [ ] Phím tắt trong `KeyBindings` của cửa sổ phụ hoạt động ở chế độ tray (Windows, Linux có tray) và chế độ menu
      bar (macOS, GNOME không tray): trên macOS accelerator của menu tác động lên cửa sổ đang focus hay luôn lên cửa
      sổ chính.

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
(ví dụ: nếu `x-wails-window-id` thiếu trên một OS thì mỗi cửa sổ nhận một ID ngẫu nhiên riêng cùng token, trang
gửi lại ID đó trong thân request của `/desktop/window/main`).

## Risk

- Không có máy macOS: dùng runner CI macOS chỉ build được, không chạy GUI; mục nào cần GUI trên macOS ghi
  "chưa kiểm" và đưa vào checklist thủ công ở Phase 5 (issue #1143 đang theo dõi việc chạy trên Mac thật).
