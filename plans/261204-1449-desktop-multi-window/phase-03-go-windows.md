---
title: "Phase 3: Go quản lý nhiều cửa sổ"
status: completed
priority: P1
effort: "1.5d"
dependencies: [1, 2]
---

# Phase 3: Go quản lý nhiều cửa sổ

## Overview

`desktop/main.go` hiện giữ một `d.win` và dùng nó ở mọi nơi. Phase này thêm tập cửa sổ phụ do Go tạo, một hàm
dựng `WebviewWindowOptions` chung cho mọi cửa sổ, cấp token cho từng cửa sổ như cửa sổ chính, tiêu đề theo trang, và
quyết định cửa sổ nào chịu tác động ở mỗi chỗ đang dùng `d.win`. Ký hiệu `[RT-n]` trỏ tới phát hiện số n trong
`## Red Team Review` của `plan.md`.

## Files

- Modify: `desktop/main.go`
- Create: `desktop/windows.go` (trạng thái cửa sổ, `openWindow`, `openInMain`, `setTitle`, đóng hàng loạt), tách khỏi
  `main.go` vì `main.go` đã hơn 700 dòng
- Create: `desktop/windows_test.go`
- Modify: `desktop/internal/core/save.go` và `save_test.go` (`Proxy.Save` nhận ID cửa sổ)

## Trạng thái và vòng đời [RT-4] [RT-10]

Mọi trạng thái mới nằm trong một struct `windows` của `desktop`, một mutex duy nhất, sống suốt tiến trình:

| Trường | Ý nghĩa | Ghi | Xóa |
|---|---|---|---|
| `secondaries map[uint]*application.WebviewWindow` | chỉ cửa sổ phụ Go đã tạo; **không bao giờ** chứa cửa sổ chính | `openWindow` (chỗ được giữ trước, xem dưới) | hook `WindowClosing` của cửa sổ đó, `closeAll` |
| `pending int` | số chỗ đã giữ cho cửa sổ đang tạo | `openWindow` trước khi tạo | `openWindow` sau khi tạo, kể cả khi lỗi |
| `lastOpen time.Time` | nhịp 250 ms | `openWindow` khi giữ chỗ | không |
| `epoch uint64` | tăng mỗi lần đổi đích, sang trang offline, `updateDone`, đóng cửa sổ chính | `bumpEpoch` | không |
| `mainClosed bool` | cửa sổ chính đã đóng; mọi lời gọi tới `d.win` sau đó thành no-op | hook `WindowClosing` của `d.win` | không |
| `mainOffline bool` | cửa sổ chính đang ở `/desktop/offline` (chỉ dùng cho tiêu đề, không chặn route nào [RT-2]) | `refresh()` khi `check()` lỗi | `refresh()` khi thành công; closure `Retry` khi `check()` thành công (đường `/desktop/retry` chuyển về `/` mà không qua `refresh()`, `internal/core/proxy.go:307-310`); `setTitle` từ cửa sổ chính (trang offline không có token, nên một tiêu đề từ cửa sổ chính chứng tỏ PWA đã nạp lại) |
| `pageTitles map[uint]string` | tiêu đề trang gần nhất của từng cửa sổ, **kể cả cửa sổ chính** (map riêng, không lẫn với `secondaries`) | `setTitle` | `WindowClosing` của cửa sổ đó; xóa mục của cửa sổ chính khi `bumpEpoch` |

`count()` của giới hạn 8 = `len(secondaries) + pending`, không tính cửa sổ chính.

**Quy tắc khóa [RT-4]:** không bao giờ gọi `InvokeSync`, `InvokeSyncWithResult` hay bất kỳ phương thức cửa sổ nào
của Wails khi đang giữ mutex; chụp những gì cần dưới khóa, nhả khóa, rồi mới thao tác. Không bao giờ lấy mutex
bên trong một closure chạy trên main thread. Test có một trường hợp gọi `quiet()` song song với `closeAll()` dưới
`-race` và giới hạn thời gian.

## Requirements

- [ ] **Một hàm dựng tùy chọn**: `windowOptions(url string, popup bool) application.WebviewWindowOptions` trả
      `Permissions: windowPermissions()`, `MinWidth/MinHeight` như cũ, `KeyBindings` Reload/Quit khi dùng tray,
      `UseApplicationMenu` khi dùng menu bar. Cửa sổ chính và cửa sổ phụ đều qua hàm này, để không cửa sổ nào
      thiếu quyền (Wails cấp mọi quyền mặc định trên Windows).
- [ ] **Gắn hook trước khi cửa sổ chạy [RT-5]**: một callback `d.app.Window.OnCreate` đăng ký một lần lúc khởi động.
      Wails gọi nó trong `addAndRun` **trước** `runOrDeferToAppRun` (`window_manager.go:60-71`), nên mọi cửa sổ, kể
      cả cửa sổ tạo sau khi app đã chạy, có `giveToken` (sự kiện `WindowRuntimeReady`) và hook `WindowClosing` trước
      khi webview bắt đầu tải. Không đăng ký các hook này sau khi `NewWithOptions` trả về (cửa sổ tạo sau `app.Run`
      chạy ngay trong `NewWithOptions`, nên một trang nạp nhanh sẽ phát `WindowRuntimeReady` trước khi có listener
      và không bao giờ nhận token).
- [ ] **Cấp token**: tách đoạn `WindowRuntimeReady` hiện tại (`desktop/main.go:169-172`) thành
      `d.giveToken(w *application.WebviewWindow)`, gọi từ callback `OnCreate`; giữ nguyên kiểm tra
      `location.protocol+'//'+location.host === AppOrigin()` trước khi đặt token. Một token cho cả lần chạy (proxy
      chỉ có một token; mọi cửa sổ là cùng trang của app, cùng mức tin cậy). Lý do không làm token riêng từng cửa
      sổ: proxy sẽ phải biết token nào thuộc cửa sổ nào mà không tăng an toàn, vì script nào trong main frame của một
      cửa sổ cũng đã dùng được proxy.
- [ ] **Mở cửa sổ phụ** (`d.openWindow(link, popup)`, gắn vào `proxy.OpenWindow`) [RT-4]:
      1. Dưới khóa: `mainClosed` hoặc chưa có đích → `core.ErrNotReady`; `len(secondaries)+pending >= 8` →
         `core.ErrTooManyWindows`; `now-lastOpen < 250 ms` → `core.ErrTooFast` [RT-12]; ngược lại `pending++`,
         `lastOpen = now`, nhớ `epoch` hiện tại. Nhả khóa.
      2. URL = `core.AppOrigin()` + link (link đã qua `ValidWindowLink` ở proxy; kiểm tra lại ở đây để hàm an toàn
         khi gọi trực tiếp). Kích thước 1100×800 khi `popup`, còn lại 1280×820. `Name` = `"win-<n>"`. Tiêu đề ban
         đầu là tiêu đề dự phòng. `NewWithOptions` tự chuyển việc tạo sang main thread (`webview_window.go:513`).
      3. Dưới khóa: `pending--`; nếu `epoch` đã đổi hoặc `mainClosed`, nhả khóa rồi `Close` cửa sổ vừa tạo và trả
         `core.ErrNotReady`; ngược lại thêm vào `secondaries`.
      Trang offline **không** là điều kiện của `not_ready` [RT-2]: trang offline không có token nên không gọi được
      route này; chỉ trang PWA (đã kết nối đích) gọi được.
- [ ] **Về cửa sổ chính** (`d.openInMain(sender, link)`, gắn vào `proxy.OpenInMain`): dưới khóa, `sender` phải có
      trong `secondaries` và `mainClosed` phải sai, khác thì `core.ErrNotAWindow`. Nhả khóa, rồi trên main thread:
      `d.win.SetURL(AppOrigin()+link)` (hoặc `/` khi link rỗng), `UnMinimise`, `Show`, `Focus`, rồi `Close` cửa sổ
      gửi.
- [ ] **Đang được nhìn [RT-7]**: bỏ `focused atomic.Bool` và hai listener Focus/LostFocus; không theo dõi focus bằng
      sự kiện (sự kiện cửa sổ chạy trên goroutine riêng, đến không theo thứ tự, và cửa sổ đã gỡ khỏi Wails không còn
      nhận `LostFocus`). `quiet()` chụp danh sách cửa sổ (cửa sổ chính nếu chưa đóng, cộng `secondaries`) dưới khóa,
      nhả khóa, rồi trong một `InvokeSyncWithResult` hỏi từng cửa sổ `IsFocused() && IsVisible() && !IsMinimised()`
      (các hàm này tự kiểm tra cửa sổ đã hủy, `webview_window.go:791-823`); đúng khi có ít nhất một cửa sổ thỏa.
- [ ] **Từng chỗ đang dùng `d.win`** (mọi lời gọi tới `d.win` đi qua một hàm kiểm tra `mainClosed` trước [RT-4]):
      | Chỗ | Hành vi |
      |---|---|
      | `setTarget(…, reload=true)` | **trước** `d.proxy.SetBackend(b)` [RT-11]: `bumpEpoch`, `closeAll` rồi chờ (tối đa 2 s) tới khi hook `WindowClosing` của mọi cửa sổ phụ đã chạy, để không cửa sổ phụ nào của đích cũ gửi request hay mở stream tới đích mới; sau đó như cũ (`SetBackend`, `SetURL("/")`) và đặt lại tiêu đề cửa sổ chính (mục Tiêu đề) |
      | `refresh()` → `SetURL("/desktop/offline")` | `bumpEpoch`, `closeAll` (quyết định số 2), rồi như cũ |
      | `refresh()` → `SetTitle` | bỏ: `refresh()` chỉ cập nhật đầu vào của tiêu đề (nhãn đích, offline) và gọi `applyTitle` (mục Tiêu đề); phiên bản server chỉ còn ở mục menu "Server version …" |
      | `reload()` qua phím tắt `KeyBindings` (chế độ tray) | hàm nhận `application.Window` của cửa sổ có phím: cửa sổ phụ thì `ExecJS("location.reload()")` cho chính nó; cửa sổ chính như cũ (quyết định số 6) |
      | `reload()` qua mục menu Reload (chế độ menu bar: macOS, GNOME không tray) [RT-6] | `OnClick` tra `d.app.Window.Current()` (`window_manager.go:75-83`): cửa sổ phụ thì `location.reload()` cho nó; cửa sổ chính, hoặc không tìm thấy, như cũ |
      | `updateDone` → `SetURL("/")` | `bumpEpoch`, `closeAll`, rồi như cũ |
      | `showWindow` (click tray) | cửa sổ chính như cũ |
      | `open(link)` (click thông báo) | cửa sổ chính như cũ (quyết định số 5) |
      | `pickTarget(first)` → `d.win.Show()` | như cũ; lúc này chưa có cửa sổ phụ |
      | `askSavePath` → `AttachToWindow(d.win)` | tra cửa sổ có ID từ `x-wails-window-id` (truyền qua `Proxy.Save`) lúc mở hộp thoại; không thấy thì cửa sổ chính |
      | `quiet()` | xem mục Đang được nhìn |
- [ ] **Đóng cửa sổ chính** (quyết định số 1) [RT-4]: hook `WindowClosing` của `d.win` đặt `mainClosed = true` và
      `bumpEpoch` dưới khóa, rồi `closeAll`. Nhờ `epoch`, một `openWindow` đang tạo dở sẽ tự đóng cửa sổ của nó ở
      bước 3, nên không còn cửa sổ nào sống sót và app thoát như hiện nay trên Windows và Linux
      (`application_windows.go:360`, `application_linux_gtk4_shared.go:115`).
- [ ] **Tiêu đề** (quyết định số 4; dùng cho cả cửa sổ chính) [RT-10] [RT-14]:
      - `d.setTitle(sender uint, title string) error`, gắn vào `proxy.SetTitle`. Dưới khóa: `sender` phải là ID của
        `d.win` (khi chưa đóng) hoặc có trong `secondaries`, khác thì `core.ErrNotAWindow`; tiêu đề trùng với mục
        trong `pageTitles` thì bỏ qua; ngược lại ghi vào `pageTitles`. Nhả khóa, gọi `applyTitle(sender)`.
      - `applyTitle(id)`: chụp dưới khóa (tiêu đề trang, nhãn đích, có hơn một đích không, cửa sổ chính có đang ở trang
        offline không), tính chuỗi bằng hàm thuần `composeTitle`, rồi `InvokeAsync` một closure tra lại cửa sổ theo
        ID trong `d.app.Window.GetByID` và chỉ gọi `SetTitle` khi cửa sổ còn đó (Wails không kiểm tra cửa sổ đã hủy
        trong `SetTitle`, `webview_window.go:443-450`). Mọi chỗ đổi tiêu đề (trang báo, `refresh()`, đổi đích, offline)
        đều qua `applyTitle`, không chỗ nào gọi `SetTitle` thẳng, để thứ tự cuối cùng luôn là thứ tự trên main thread
        của các closure đọc trạng thái mới nhất.
      - `composeTitle` [RT-14]: Go luôn giữ phần đuôi của chính nó, nằm ngoài giới hạn độ dài của phần trang. Phần
        trang = tiêu đề trang đã lọc, bỏ đuôi `" · Termote"` nếu có (đuôi `pageTitle()` thêm,
        `pwa/src/utils/page-title.ts:27-31`), cắt còn 80 ký tự. Kết quả = phần trang + `" — Termote"`, cộng
        `" (<nhãn đích>)"` khi có hơn một đích. Phần trang rỗng, hoặc cửa sổ chính đang ở trang offline: `"Termote"`,
        cộng `" — <nhãn đích>"` khi có hơn một đích. Nhãn đích lấy từ danh sách đích của app, không từ trang. Như
        vậy văn bản do trang, pane hay một Máy khác đặt không bao giờ đẩy được "Termote" ra khỏi tiêu đề.
      - `bumpEpoch` xóa `pageTitles[mainID]` và gọi `applyTitle(mainID)`, để tiêu đề của đích cũ không ở lại. Khi
        cửa sổ chính đang ở trang offline, `composeTitle` bỏ qua phần trang, nên một `/desktop/title` của trang cũ đến
        muộn không hiện ra. Khi cửa sổ chính sang `/` của đích mới, trang mới báo tiêu đề ngay khi nạp (Phase 4), nên
        một tiêu đề cũ đến muộn chỉ hiện tới lần báo đó.

## Implementation Steps

1. Tách `windowOptions` và `giveToken`; đăng ký `OnCreate`; cửa sổ chính chuyển sang dùng chúng; chạy app để chắc
   hành vi cũ không đổi.
2. Viết `windows.go` theo bảng trạng thái; giới hạn, nhịp, `epoch` và `composeTitle` là hàm thuần để test không cần
   Wails.
3. Gắn `proxy.OpenWindow`, `proxy.OpenInMain`, `proxy.SetTitle`; bỏ `SetTitle` trong `refresh()`; đổi `Proxy.Save`
   sang nhận ID cửa sổ (sửa `save.go` và test của nó).
4. Sửa từng chỗ trong bảng trên, kể cả mục menu Reload.
5. Test:
   - `windowOptions` có đủ `windowPermissions()` cho cả popup và không popup (so map);
   - giới hạn 8 tính cả `pending`; 20 lời gọi `openWindow` song song với opener giả chỉ tạo tối đa 8 cửa sổ; nhịp
     250 ms trả `ErrTooFast`, không phải `ErrTooManyWindows`;
   - `epoch` đổi giữa bước 1 và bước 3 thì cửa sổ vừa tạo bị đóng và không vào `secondaries`; sau `mainClosed`,
     `openWindow`, `openInMain`, `setTitle` cho cửa sổ chính đều từ chối;
   - `openInMain` từ chối ID cửa sổ chính và ID lạ; `count()` không tính cửa sổ chính;
   - `quiet()` với cửa sổ giả: cửa sổ phụ đang focus bị đóng thì `quiet()` sai;
   - `quiet()` chạy song song với `closeAll()` dưới `-race` không treo (giới hạn thời gian);
   - `composeTitle`: một đích, hai đích, trang rỗng, trang offline, tiêu đề trang 300 ký tự (phần đuôi
     `" — Termote"` vẫn còn), tiêu đề trang có sẵn `" · Termote"` (không lặp);
   - `setTitle` từ chối ID lạ, bỏ qua tiêu đề trùng (setter native giả đếm số lần gọi); `bumpEpoch` xóa tiêu đề đã
     nhớ của cửa sổ chính;
   - `setTarget` gọi `closeAll` và chờ trước `SetBackend` (ghi thứ tự bằng opener và backend giả).

## Todo

- [ ] `windowOptions`, `giveToken`, `OnCreate`
- [ ] Trạng thái `windows`, giới hạn, nhịp, `epoch`, `mainClosed`
- [ ] `openWindow`, `openInMain`, đóng hàng loạt, thứ tự đóng trước khi đổi backend
- [ ] `quiet()` hỏi trạng thái thật của từng cửa sổ
- [ ] Reload theo cửa sổ ở cả chế độ tray và menu bar
- [ ] Hộp thoại lưu gắn đúng cửa sổ
- [ ] Tiêu đề: `setTitle`, `applyTitle`, `composeTitle`, bỏ phiên bản server khỏi tiêu đề
- [ ] Test và `go vet` cho linux, windows, darwin (`GOOS=… go vet ./...` trong `desktop/`)

## Success Criteria

`make test-desktop` qua trên Linux, kể cả các test dưới `-race`; trên app thật (Phase 5) cửa sổ phụ có terminal
chạy, có token, bị từ chối camera/micro, và mọi chỗ trong bảng làm đúng hành vi đã ghi.

## Risk

- Gọi API cửa sổ từ goroutine của HTTP handler làm GTK hỏng trạng thái (đã từng gặp với menu, xem chú thích
  `updateMenu`). Giảm: mọi thao tác cửa sổ đi qua `InvokeSync`/`InvokeAsync` hoặc hàm Wails đã tự chuyển sang main
  thread, và theo quy tắc khóa ở trên.
- Cửa sổ phụ đóng trong lúc request của nó đang chờ (`/desktop/save` mở hộp thoại, `/desktop/title` đang xếp hàng).
  Giảm: tra cửa sổ theo ID lúc dùng, không giữ con trỏ; không thấy thì bỏ qua hoặc gắn vào cửa sổ chính.
- `closeAll` không đồng bộ (`Close()` chỉ phát `WindowClosing`, `webview_window.go:1287-1294`), nên chờ trong
  `setTarget` có thể hết 2 s trên một máy chậm. Giảm: sau 2 s vẫn đổi backend; các cửa sổ phụ còn lại đã có `epoch`
  cũ và sẽ đóng; ghi log số cửa sổ chưa đóng kịp.
