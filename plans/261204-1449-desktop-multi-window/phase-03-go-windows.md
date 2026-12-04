---
title: "Phase 3: Go quản lý nhiều cửa sổ"
status: todo
priority: P1
effort: "1d"
dependencies: [1, 2]
---

# Phase 3: Go quản lý nhiều cửa sổ

## Overview

`desktop/main.go` hiện giữ một `d.win` và dùng nó ở mọi nơi. Phase này thêm tập cửa sổ phụ do Go tạo, một hàm
dựng `WebviewWindowOptions` chung cho mọi cửa sổ, cấp token cho từng cửa sổ như cửa sổ chính, và quyết định cửa sổ
nào chịu tác động ở mỗi chỗ đang dùng `d.win`.

## Files

- Modify: `desktop/main.go`
- Create: `desktop/windows.go` (tập cửa sổ phụ, `openWindow`, `openInMain`, đóng hàng loạt), tách khỏi `main.go`
  vì `main.go` đã hơn 700 dòng
- Modify: `desktop/main_test.go` (hoặc tạo `desktop/windows_test.go`)

## Requirements

- [ ] **Một hàm dựng tùy chọn**: `windowOptions(url string, popup bool) application.WebviewWindowOptions` trả
      `Permissions: windowPermissions()`, `MinWidth/MinHeight` như cũ, `KeyBindings` Reload/Quit khi dùng tray,
      `UseApplicationMenu` khi dùng menu bar. Cửa sổ chính và cửa sổ phụ đều qua hàm này, để không cửa sổ nào
      thiếu quyền (Wails cấp mọi quyền mặc định trên Windows).
- [ ] **Cấp token**: tách đoạn `WindowRuntimeReady` hiện tại (`desktop/main.go:166-169`) thành
      `d.giveToken(w *application.WebviewWindow)` và gọi cho mọi cửa sổ; giữ nguyên kiểm tra
      `location.protocol+'//'+location.host === AppOrigin()` trước khi đặt token. Một token cho cả lần chạy (proxy
      chỉ có một token; mọi cửa sổ là cùng trang của app, cùng mức tin cậy). Lý do không làm token riêng từng cửa
      sổ: proxy sẽ phải biết token nào thuộc cửa sổ nào mà không tăng an toàn, vì script nào trong main frame của một
      cửa sổ cũng đã dùng được proxy.
- [ ] **Mở cửa sổ phụ** (`d.openWindow(link, popup)`, gắn vào `proxy.OpenWindow`):
      - tối đa `maxWindows = 8` cửa sổ phụ và một lần tạo mỗi 250 ms, quá thì `core.ErrTooManyWindows`;
      - URL = `core.AppOrigin()` + link (link đã qua `ValidWindowLink` ở proxy; kiểm tra lại ở đây để hàm an toàn
        khi gọi trực tiếp);
      - kích thước 1100×800 khi `popup`, còn lại bằng cửa sổ chính (1280×820);
      - `Name` = `"win-<n>"`, tiêu đề ban đầu là tiêu đề dự phòng cho tới khi trang báo `document.title` (mục Tiêu đề);
      - tạo trên main thread nếu Phase 1 cho thấy cần (`application.InvokeSync`);
      - `RegisterHook(events.Common.WindowClosing)` xóa cửa sổ khỏi tập; `OnWindowEvent` Focus/LostFocus cập nhật
        trạng thái focus.
- [ ] **Về cửa sổ chính** (`d.openInMain(sender, link)`, gắn vào `proxy.OpenInMain`): `sender` phải là ID một cửa sổ
      trong tập phụ, khác thì `core.ErrNotAWindow`. Trên main thread: `d.win.SetURL(AppOrigin()+link)` (hoặc `/` khi
      link rỗng), `UnMinimise`, `Show`, `Focus`, rồi `Close` cửa sổ gửi.
- [ ] **Focus**: thay `focused atomic.Bool` bằng tập ID cửa sổ đang focus (hoặc bộ đếm có khóa); `quiet()` đúng khi
      có ít nhất một cửa sổ đang focus, hiện và không thu nhỏ.
- [ ] **Từng chỗ đang dùng `d.win`**:
      | Chỗ | Hành vi |
      |---|---|
      | `setTarget(…, reload=true)` → `SetURL("/")` | cửa sổ chính như cũ; đóng mọi cửa sổ phụ (quyết định số 2) |
      | `refresh()` → `SetURL("/desktop/offline")` | cửa sổ chính như cũ; đóng mọi cửa sổ phụ |
      | `refresh()` → `SetTitle` | bỏ: tiêu đề do trang báo (mục Tiêu đề); `refresh()` chỉ đặt tiêu đề dự phòng khi trang chưa báo, và khi chuyển sang trang offline; phiên bản server chỉ còn ở mục menu "Server version …" |
      | `reload()` (menu, phím tắt) | phím tắt trong cửa sổ phụ: `ExecJS("location.reload()")` cho chính cửa sổ đó (quyết định số 6); menu và phím tắt ở cửa sổ chính: như cũ |
      | `updateDone` → `SetURL("/")` | cửa sổ chính như cũ; đóng mọi cửa sổ phụ |
      | `showWindow` (click tray) | cửa sổ chính như cũ |
      | `open(link)` (click thông báo) | cửa sổ chính như cũ (quyết định số 5) |
      | `pickTarget(first)` → `d.win.Show()` | như cũ; lúc này chưa có cửa sổ phụ |
      | `askSavePath` → `AttachToWindow(d.win)` | gắn vào cửa sổ đã gửi `/desktop/save` (ID từ `x-wails-window-id`, truyền qua `Proxy.Save`), cửa sổ chính khi không tìm thấy |
      | `quiet()` | xem mục Focus |
- [ ] **Đóng cửa sổ chính**: `RegisterHook(WindowClosing)` trên `d.win` đóng mọi cửa sổ phụ trước (quyết định
      số 1), để app thoát như hiện nay trên Windows và Linux.
- [ ] **Tiêu đề** (quyết định số 4; dùng cho cả cửa sổ chính): `d.setTitle(sender uint, title string) error`, gắn
      vào `proxy.SetTitle`.
      - `sender` phải là ID của `d.win` hoặc của một cửa sổ trong tập phụ, khác thì `core.ErrNotAWindow`.
      - Tiêu đề hiển thị = tiêu đề trang (đã lọc ở proxy) + `" — <nhãn đích>"` khi có hơn một đích; tiêu đề trang
        rỗng thì dùng tiêu đề dự phòng `fallbackTitle()` = `"Termote"`, hoặc `"Termote — <nhãn đích>"` khi có hơn một
        đích. Nhãn đích lấy từ danh sách đích của app, không từ trang.
      - Mỗi cửa sổ nhớ tiêu đề trang gần nhất; tiêu đề trùng thì bỏ qua, không gọi API native.
      - Gọi `SetTitle` của Wails qua `application.InvokeAsync` (main thread, như `updateMenu`).
      - Khi `refresh()` đưa cửa sổ chính sang `/desktop/offline` (trang này không có token nên không báo tiêu đề), và
        khi đổi đích, Go đặt lại tiêu đề dự phòng cho cửa sổ chính và xóa tiêu đề trang đã nhớ, để tiêu đề cũ của
        đích trước không ở lại.
- [ ] Không tạo cửa sổ phụ khi chưa có đích (lúc hộp thoại chọn đích đang mở) hoặc khi trang offline đang hiện:
      `openWindow` trả lỗi, route trả 409 `not_ready`.

## Implementation Steps

1. Tách `windowOptions` và `giveToken`; cửa sổ chính chuyển sang dùng chúng; chạy app để chắc hành vi cũ không đổi.
2. Viết `windows.go`: kiểu `windowSet` (kèm tiêu đề trang đã nhớ cho từng cửa sổ, kể cả cửa sổ chính) (map ID → `*application.WebviewWindow`, mutex, thời điểm tạo gần nhất), các
   hàm `add`, `remove`, `has`, `closeAll`, `count`; logic giới hạn và nhịp tách thành hàm thuần để test.
3. Gắn `proxy.OpenWindow`, `proxy.OpenInMain`, `proxy.SetTitle`; bỏ đoạn `SetTitle` trong `refresh()` thay bằng tiêu
   đề dự phòng; đổi `Proxy.Save` sang nhận ID cửa sổ (sửa `save.go` và test của nó).
4. Sửa từng chỗ trong bảng trên.
5. Test: `windowOptions` có đủ `windowPermissions()` cho cả popup và không popup (so map); giới hạn 8 và nhịp 250 ms
   với đồng hồ giả; `openInMain` từ chối ID cửa sổ chính và ID lạ; `quiet()` với tập focus giả; mỗi lần gọi
   `giveToken` sinh JS có kiểm tra origin (so chuỗi JS như test hiện có, nếu có); ghép tiêu đề (một đích: không
   có hậu tố; hai đích: có `" — <nhãn>"`; tiêu đề rỗng: dự phòng); `setTitle` từ chối ID lạ, bỏ qua tiêu đề trùng
   (setter native giả đếm số lần gọi); đổi đích xóa tiêu đề đã nhớ. Hàm ghép tiêu đề là hàm thuần để test không
   cần Wails.

## Todo

- [ ] `windowOptions` và `giveToken` dùng chung
- [ ] `windowSet` và giới hạn
- [ ] `openWindow`, `openInMain`, đóng hàng loạt
- [ ] Focus nhiều cửa sổ, `quiet()`
- [ ] Hộp thoại lưu gắn đúng cửa sổ
- [ ] Tiêu đề theo trang cho mọi cửa sổ, tiêu đề dự phòng, bỏ phiên bản server khỏi tiêu đề
- [ ] Test và `go vet` cho linux, windows, darwin (`GOOS=… go vet ./...` trong `desktop/`)

## Success Criteria

`make test-desktop` qua trên Linux; trên app thật (Phase 5) cửa sổ phụ có terminal chạy, có token, bị từ chối
camera/micro, và mọi chỗ trong bảng làm đúng hành vi đã ghi.

## Risk

- Gọi API cửa sổ từ goroutine của HTTP handler làm GTK hỏng trạng thái (đã từng gặp với menu, xem chú thích
  `updateMenu`). Giảm: mọi thao tác cửa sổ trong `openWindow`/`openInMain`/`closeAll` chạy qua `InvokeSync`
  hoặc `InvokeAsync`.
- Cửa sổ phụ đóng trong lúc request của nó đang chờ (`/desktop/save` mở hộp thoại): `AttachToWindow` với cửa sổ đã
  hủy. Giảm: tra cửa sổ lúc mở hộp thoại, không giữ con trỏ; không thấy thì gắn vào cửa sổ chính.
- Rò bộ nhớ khi cửa sổ đóng mà không xóa khỏi tập. Giảm: xóa trong hook `WindowClosing`, test đếm.
