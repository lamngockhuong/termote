---
title: "Phase 2: Route /desktop/window, /desktop/title và kiểm tra link"
status: todo
priority: P1
effort: "6h"
dependencies: [1]
---

# Phase 2: Route /desktop/window, /desktop/title và kiểm tra link

## Overview

Thêm vào proxy của app ba route có token: `POST /desktop/window` (mở một cửa sổ phụ trên một link của app),
`POST /desktop/window/main` (cửa sổ phụ giao link cho cửa sổ chính rồi đóng) và `POST /desktop/title` (trang báo
`document.title` để Go đặt tiêu đề cho chính cửa sổ của nó; quyết định số 4 trong plan.md). Proxy chỉ kiểm tra và chuyển yêu cầu
cho Go qua ba hàm gắn vào `Proxy` (cùng kiểu `Save`, `Retry`, `StartUpdate`); việc tạo cửa sổ thuộc Phase 3.
Toàn bộ logic nằm trong `desktop/internal/core`, để test không cần Wails.

## Files

- Create: `desktop/internal/core/windows.go` (ngữ pháp link, lọc tiêu đề, xử lý ba route, kiểu yêu cầu)
- Create: `desktop/internal/core/windows_test.go`
- Modify: `desktop/internal/core/proxy.go` (ba `case` trong `serveOwn`, ba trường mới của `Proxy`)
- Modify: `desktop/internal/core/proxy_test.go` (token, Origin, `Sec-Fetch-Site` cho ba route mới)
- Modify: `desktop/internal/core/notify.go` (chỉ nếu cần xuất `unsafeRune` cho file mới; cùng package nên có thể
  dùng thẳng)

## Requirements

- [ ] Ba route đi qua `serveOwn`, nên kế thừa kiểm tra token (`tokenOK`), Origin và `Sec-Fetch-Site`
      (`sameOrigin`) và `Cache-Control: no-store`. Không có ngoại lệ nào như `/desktop/offline`.
- [ ] Chỉ `POST`; khác thì 405 với `Allow: POST`. `Content-Type` phải là `application/json` (cho phép tham số
      `charset`), khác thì 415. Thân đọc qua `http.MaxBytesReader` 4 KB; quá thì 413; JSON lỗi hoặc có trường lạ
      (`DisallowUnknownFields`) thì 400 `bad_request`.
- [ ] Thân `/desktop/window`: `{"link": string, "popup": bool}`. Thân `/desktop/window/main`: `{"link": string}`.
- [ ] Ngữ pháp link (`ValidWindowLink`), so trên chuỗi thô, không qua `url.Parse` rồi ghép lại:
      - bắt đầu bằng `/`, phần đường dẫn đúng bằng `/` (không có đoạn path nào khác, không `//`, không `\`);
      - query rỗng hoặc đúng `?machine=` + 16 ký tự `[0-9a-f]` (giống `MACHINE_ID` của PWA và `linkRe` của
        thông báo);
      - fragment rỗng (chỉ cho `/desktop/window/main`, khi cửa sổ phụ không có link) hoặc bắt đầu bằng `#/s/` hay
        `#/overview`, phần còn lại chỉ gồm `[A-Za-z0-9%\-_.!~*'()/?=&]` (đúng tập ký tự `encodeURIComponent` và
        `formatDeepLink`/`formatOverviewLink` tạo ra), dài tối đa 2048 byte;
      - không ký tự điều khiển, khoảng trắng, `"`, `<`, `>`, `` ` ``, `\`, không `#` thứ hai.
      Link sai thì 400 `bad_link`. Go không phân tích sâu hơn: cửa sổ mới tự đọc fragment như mọi deep link, và
      mọi thứ nó mở vẫn qua route của server.
- [ ] `/desktop/window`: gọi `p.OpenWindow(link, popup)`; lỗi "đã đủ cửa sổ" thì 429 `too_many_windows`, lỗi
      nhịp (mở quá nhanh) cũng 429 `too_many_windows`; chưa có đích hoặc trang offline đang hiện
      (`ErrNotReady`, Phase 3) thì 409 `not_ready`; thành công 200 `{"ok":true}`.
- [ ] `/desktop/window/main`: đọc ID cửa sổ gửi từ header `x-wails-window-id` (Wails ghi đè, xem plan.md); gọi
      `p.OpenInMain(senderID, link)`. Nếu cửa sổ gửi là cửa sổ chính hoặc không phải cửa sổ phụ Go đã tạo thì 403
      `not_a_window`; thành công 200 `{"ok":true}`.
- [ ] `/desktop/title`: thân `{"title": string}`, giới hạn 2 KB (128 ký tự, mỗi ký tự tối đa 4 byte UTF-8 hoặc 6 byte
      khi JSON viết `\uXXXX`, cộng phần còn lại của JSON), cùng kiểm tra phương thức, `Content-Type` và trường lạ như
      hai route trên. Lọc bằng `cleanTitle`: bỏ mọi ký tự mà `unsafeRune` (quy tắc tên trong thông báo, khớp
      `UNSAFE_CHARS` của `notify-sw.js`) coi là không an toàn, tức ký tự điều khiển C0/C1, ký tự định dạng, vô hình
      và đổi chiều (`U+202A`–`U+202E`, `U+2066`–`U+2069`, `U+200E`, `U+200F`, `U+061C`), rồi `TrimSpace`, rồi cắt
      còn 128 rune. Gọi `p.SetTitle(senderID, title)` với `senderID` từ `x-wails-window-id`; cửa sổ không phải cửa sổ
      chính hay cửa sổ phụ Go đã tạo thì 403 `not_a_window`; thành công 204. Tiêu đề rỗng sau khi lọc vẫn hợp lệ: Go
      dùng tiêu đề dự phòng (Phase 3).
- [ ] Ba trường mới của `Proxy` để nil thì ba route trả 404 `not_found` (như route chưa có), để test cũ và bản
      build không gắn chúng vẫn đúng.
- [ ] Không log link hay tiêu đề (có thể chứa đường dẫn file, tên tab, tiêu đề agent của người dùng); chỉ log mã
      lỗi.

## Implementation Steps

1. `windows.go`: hằng `maxWindowBody = 4 << 10`, `maxWindowLink = 2048`; hàm `ValidWindowLink(link string,
   allowEmptyHash bool) bool` dùng một regexp neo hai đầu, cộng kiểm tra độ dài trước regexp.
2. `windows.go`: `type WindowOpener func(link string, popup bool) error`, `type MainOpener func(sender uint,
   link string) error`, các lỗi `ErrTooManyWindows`, `ErrNotAWindow`; `serveWindow` và `serveWindowMain`.
3. `windows.go`: `const maxTitleBody = 2 << 10`, `maxTitle = 128`; `cleanTitle(s string) string` dùng
   `unsafeRune`; `type TitleSetter func(sender uint, title string) error`; `serveTitle`.
4. `proxy.go`: thêm `OpenWindow WindowOpener`, `OpenInMain MainOpener` và `SetTitle TitleSetter` vào `Proxy`, ba
   `case` trong `serveOwn`.
5. Test bảng cho `ValidWindowLink`: link hợp lệ do `formatDeepLink` tạo (pane, view, file có `%2F`, `staged`,
   `orig`, `place`, overview `?solo=1`, `?machine=…`), và link sai: `//evil.example/`, `/\evil`, `http://…`,
   `/?machine=XYZ`, `/?machine=…&x=1`, `/login`, `/desktop/offline`, `#/s/a"b`, `#javascript:`, ký tự ` `,
   `#` thứ hai, link 2049 byte, `/%2e%2e/`.
6. Test bảng cho `cleanTitle`: tiêu đề thường giữ nguyên (có dấu tiếng Việt, emoji, `●`); `\x00`, `\x1b` (của `\x1b[31m`; phần `[31m` còn lại là chữ thường), `\n`,
   `\u0085`, `\u202e` (đổi chiều), `\u2066`, `\u200b`, `\ufeff`, `\u00ad` bị bỏ; chuỗi 200 rune bị cắt còn 128 mà
   không cắt giữa một ký tự nhiều byte; chuỗi chỉ gồm khoảng trắng và ký tự bị bỏ thành rỗng.
7. Test route tiêu đề: thiếu token 403, Origin khác 403, GET 405, `text/plain` 415, thân 3 KB 413, trường lạ 400,
   `x-wails-window-id` lạ 403 `not_a_window`, thành công gọi setter với đúng ID và tiêu đề đã lọc; một header
   `x-wails-window-id` do test đặt chỉ mô phỏng giá trị Wails ghi đè (ghi chú điều này trong test).
8. Test route mở cửa sổ: thiếu token 403, Origin khác 403, `Sec-Fetch-Site: cross-site` 403, GET 405, `text/plain` 415,
   thân 5 KB 413, trường lạ 400, link sai 400, opener trả `ErrTooManyWindows` 429, opener nil 404, `x-wails-window-id`
   của cửa sổ chính 403 `not_a_window`, thành công gọi opener đúng một lần với đúng link.

## Todo

- [ ] `ValidWindowLink` và test bảng
- [ ] `cleanTitle`, route `/desktop/title` và test
- [ ] Hai route cửa sổ và test
- [ ] `go vet ./...` và `go test ./internal/core/...` trong `desktop/`

## Success Criteria

Mọi test trên qua; không route nào mở cửa sổ hay đổi tiêu đề khi kiểm tra thất bại (opener và setter giả đếm số lần
gọi bằng 0).

## Risk

- Ngữ pháp quá chặt làm hỏng một link hợp lệ trong tương lai (ví dụ view mới thêm tham số). Giảm: tập ký tự lấy
  từ những gì `encodeURIComponent` để nguyên, không liệt kê tên tham số; test dùng link do chính hàm của PWA tạo
  (sao chép vài mẫu vào test Go, ghi chú nguồn).
- Header `x-wails-window-id` thiếu trên một OS (Phase 1 sẽ biết). Phương án thay thế ở Phase 1.
