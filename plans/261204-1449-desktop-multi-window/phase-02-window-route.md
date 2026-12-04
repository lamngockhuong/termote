---
title: "Phase 2: Route /desktop/window, /desktop/title, kiểm tra link và lọc runtime Wails"
status: completed
priority: P1
effort: "1d"
dependencies: [1]
---

# Phase 2: Route /desktop/window, /desktop/title, kiểm tra link và lọc runtime Wails

## Overview

Thêm vào proxy của app ba route có token: `POST /desktop/window` (mở một cửa sổ phụ trên một link của app),
`POST /desktop/window/main` (cửa sổ phụ giao link cho cửa sổ chính rồi đóng) và `POST /desktop/title` (trang báo
`document.title` để Go đặt tiêu đề cho chính cửa sổ của nó; quyết định số 4 trong plan.md). Proxy chỉ kiểm tra và chuyển yêu cầu
cho Go qua ba hàm gắn vào `Proxy` (cùng kiểu `Save`, `Retry`, `StartUpdate`); việc tạo cửa sổ thuộc Phase 3.
Ngoài ra, proxy chỉ cho `POST /wails/runtime` đi tiếp khi lời gọi nằm trong danh sách cho phép (quyết định số 7
trong plan.md, đóng RT-15): trang không còn tự gọi `Window.SetTitle`, `Close`, `Hide` hay bất kỳ phương thức runtime
nào PWA không dùng. Toàn bộ logic nằm trong `desktop/internal/core`, để test không cần Wails.

## Files

- Create: `desktop/internal/core/windows.go` (ngữ pháp link, lọc tiêu đề, xử lý ba route, kiểu yêu cầu)
- Create: `desktop/internal/core/windows_test.go`
- Modify: `desktop/internal/core/proxy.go` (ba `case` trong `serveOwn`, ba trường mới của `Proxy`)
- Modify: `desktop/internal/core/proxy_test.go` (token, Origin, `Sec-Fetch-Site` cho ba route mới)
- Modify: `desktop/internal/core/notify.go` (chỉ nếu cần xuất `unsafeRune` cho file mới; cùng package nên có thể
  dùng thẳng)
- Create: `desktop/internal/core/runtime_filter.go` và `runtime_filter_test.go` (lọc `/wails/runtime`)
- Modify: `desktop/internal/core/proxy.go` (nhánh `/wails/` của `Middleware`, `desktop/internal/core/proxy.go:196-201`)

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
      - fragment rỗng, hoặc bắt đầu bằng `#/s/` hay `#/overview`, phần còn lại chỉ gồm `[A-Za-z0-9%\-_.!~*'()/?=&]`
        (đúng tập ký tự `encodeURIComponent` và `formatDeepLink`/`formatOverviewLink` tạo ra). Fragment rỗng hợp lệ
        cho **cả hai** route [RT-1]: cửa sổ Máy mở `machineURL(id)` không có hash (`/?machine=<16 hex>`, hoặc `/` cho
        server này; `pwa/src/utils/api-base.ts:44-46`, `pwa/src/utils/open-window.ts:26-28`), và đó vẫn là trang của
        app;
      - toàn bộ link dài tối đa 3584 byte [RT-13]: `formatDeepLink` mã hóa phần trăm `file`, `orig`, `place` và mọi
        `/` thành `%2F`, một ký tự tiếng Việt hay CJK thành tới 9 byte, nên diff của một file đổi tên dưới đường dẫn
        sâu vượt 2048 byte; 3584 byte vẫn nằm trong thân 4 KB (tập ký tự trên không có ký tự nào JSON phải thoát);
      - không ký tự điều khiển, khoảng trắng, `"`, `<`, `>`, `` ` ``, `\`, không `#` thứ hai.
      Link sai thì 400 `bad_link`. Go không phân tích sâu hơn: cửa sổ mới tự đọc fragment như mọi deep link, và
      mọi thứ nó mở vẫn qua route của server.
- [ ] `/desktop/window`: không kiểm tra cửa sổ gửi (cửa sổ chính là nơi mở chính, cửa sổ phụ Máy cũng mở được);
      gọi `p.OpenWindow(link, popup)`; `ErrTooManyWindows` (đủ 8) thì 429 `too_many_windows`; `ErrTooFast` (chưa đủ
      250 ms từ lần mở trước, ví dụ nhấp đúp) thì 429 `too_fast` [RT-12], trang bỏ qua mã này không báo gì;
      `ErrNotReady` (chưa có đích, cửa sổ chính đã đóng, hoặc đích đổi trong lúc tạo; Phase 3) thì 409 `not_ready`;
      thành công 200 `{"ok":true}`. Trang offline không phải điều kiện của `not_ready` [RT-2].
- [ ] `/desktop/window/main`: đọc ID cửa sổ gửi từ header `x-wails-window-id` (Wails ghi đè, xem plan.md); gọi
      `p.OpenInMain(senderID, link)`. Nếu cửa sổ gửi là cửa sổ chính hoặc không phải cửa sổ phụ Go đã tạo thì 403
      `not_a_window`; thành công 200 `{"ok":true}`.
- [ ] `/desktop/title`: thân `{"title": string}`, giới hạn 2 KB (128 ký tự, mỗi ký tự tối đa 4 byte UTF-8 hoặc 6 byte
      khi JSON viết `\uXXXX`, cộng phần còn lại của JSON), cùng kiểm tra phương thức, `Content-Type` và trường lạ như
      hai route trên. Lọc bằng `cleanTitle` [RT-14], chặt hơn `unsafeRune` của thông báo (danh sách đó bỏ sót các
      ký tự trống như `U+2800`, `U+3000`, `U+2000`–`U+200A`, `U+205F`, `U+034F`, `U+180B`–`U+180D`,
      `U+FE00`–`U+FE0F`; `desktop/internal/core/notify.go:437-451`):
      - bỏ mọi ký tự `unsafeRune` bỏ, cộng mọi ký tự thuộc nhóm Unicode `Cc`, `Cf`, `Co`, `Cs`, `Cn`, các bộ chọn
        biến thể (`U+FE00`–`U+FE0F`, `U+E0100`–`U+E01EF`, `U+180B`–`U+180D`), `U+034F`, `U+115F`, `U+1160`,
        `U+3164`, `U+FFA0`, `U+2800`;
      - đổi mọi ký tự nhóm `Zs`, `Zl`, `Zp` thành dấu cách thường, rồi gộp các chuỗi dấu cách thành một và
        `TrimSpace`;
      - cắt còn 128 rune.
      Như vậy văn bản không thể dùng ký tự trống để đẩy phần đuôi "Termote" mà Go thêm (Phase 3) ra khỏi vùng nhìn
      thấy, cũng không đổi chiều hiển thị. Gọi `p.SetTitle(senderID, title)` với `senderID` từ `x-wails-window-id`; cửa sổ không phải cửa sổ
      chính hay cửa sổ phụ Go đã tạo thì 403 `not_a_window`; thành công 204. Tiêu đề rỗng sau khi lọc vẫn hợp lệ: Go
      dùng tiêu đề dự phòng (Phase 3).
- [ ] Ba trường mới của `Proxy` để nil thì ba route trả 404 `not_found` (như route chưa có), để test cũ và bản
      build không gắn chúng vẫn đúng.
- [ ] **Lọc runtime Wails** (`/wails/runtime`, đúng đường dẫn đó; mọi đường dẫn `/wails/*` khác như Streams giữ kiểm
      tra `sameOrigin` như hiện nay). Lời gọi runtime là `POST /wails/runtime` với thân JSON `{object, method, args}`
      (`@wailsio/runtime` 3.1.0, `src/runtime.ts:140-163`; Go đọc ở `pkg/application/transport_http.go:156-345`).
      Sau `sameOrigin`, proxy xác định cặp (object, method) **đúng như Wails sẽ đọc** rồi so với danh sách cho phép:
      - thân không rỗng: đọc toàn bộ thân (tối đa 1 MiB; runtime tự chia thân trên 512 KB thành nhiều phần, nên một
        thân lớn hơn mà không chia là bất thường, trả 413), giải mã JSON chỉ lấy `object` và `method` (số nguyên), rồi
        trả lại thân nguyên vẹn cho Wails (`io.NopCloser(bytes.NewReader(buf))`); JSON lỗi, thiếu `object` hay
        `method` thì từ chối;
      - thân rỗng: Wails đọc `object` và `method` từ query (đường dự phòng cho WebKitGTK 6.0,
        `transport_http.go:291-310`); proxy đọc đúng hai tham số đó;
      - thân và query cùng nêu `object` hoặc `method` mà khác nhau thì từ chối (không để proxy và Wails hiểu khác
        nhau);
      - gửi chia phần (header `x-wails-chunk-id`, `x-wails-chunk-index`, `x-wails-chunk-total`): runtime gửi tuần tự,
        phần 0 trước, và `JSON.stringify` ghi `object`, `method` trước `args` (`runtime.ts:142-145`). Proxy đọc phần 0
        bằng `json.Decoder` theo từng token cho tới khi có cả `object` và `method` ở cấp ngoài cùng (phần 0 bị cắt giữa
        `args` là bình thường); cho phép thì ghi nhớ chunk-id (tối đa 16 cùng lúc, hết hạn sau 60 s); các phần sau
        chỉ đi tiếp khi chunk-id đã được ghi nhớ; phần 0 đến sau phần khác, chunk-id lạ, hoặc không tìm thấy hai
        khóa trong phần 0 thì từ chối và quên chunk-id;
      - từ chối: 403 `desktop_refused` (như `/api/*`), không chuyển cho Wails, log object và method (số), không log
        thân.
      Danh sách cho phép (Phase 1 xác nhận bằng log thật, không thêm gì ngoài những gì PWA dùng):
      | Object (ID trong Wails 3.1.0) | Method | PWA dùng ở |
      |---|---|---|
      | Clipboard (1) | `SetText` (0), `Text` (1) | `pwa/src/utils/copy-text.ts:7,12` |
      | Browser (9) | `OpenURL` (0) | `pwa/src/utils/desktop.ts:48` (`openExternal`) |
      Mọi object khác bị từ chối, kể cả Window (6), Application (2), Events (3), Dialog (5), System (8), Call (0) và
      CancelCall (10) (app không bind service nào). Streams (`/wails/stream/…`) và tín hiệu `wails:runtime:ready`
      không qua `/wails/runtime` (tín hiệu này đi qua kênh native `System.invoke`, `src/index.ts:101-103`), nên không
      bị ảnh hưởng. Kênh native đó chỉ nhận kéo, đổi cỡ, vùng tiêu đề, runtime-ready và phát sự kiện
      (`pkg/application/webview_window.go:848-910`), không đổi tiêu đề hay đóng cửa sổ.
- [ ] **Ghim phiên bản**: ID object và method là hằng số nội bộ của Wails, có thể đổi giữa các bản. Test đọc
      `desktop/go.mod` (`github.com/wailsapp/wails/v3`) và `pwa/package.json` (`@wailsio/runtime`) và thất bại khi một
      trong hai khác `3.1.0`, với thông báo yêu cầu kiểm lại danh sách cho phép theo `messageprocessor.go` và
      `messageprocessor_clipboard.go`/`messageprocessor_browser.go` của bản mới.
- [ ] Không log link hay tiêu đề (có thể chứa đường dẫn file, tên tab, tiêu đề agent của người dùng); chỉ log mã
      lỗi.

## Implementation Steps

1. `windows.go`: hằng `maxWindowBody = 4 << 10`, hàm `ValidWindowLink(link string) bool`
   dùng một regexp neo hai đầu, cộng kiểm tra độ dài (`maxWindowLink = 3584`) trước regexp.
2. `windows.go`: `type WindowOpener func(link string, popup bool) error`, `type MainOpener func(sender uint,
   link string) error`, các lỗi `ErrTooManyWindows`, `ErrTooFast`, `ErrNotReady`, `ErrNotAWindow`; `serveWindow` và `serveWindowMain`.
3. `windows.go`: `const maxTitleBody = 2 << 10`, `maxTitle = 128`; `cleanTitle(s string) string` theo quy tắc ở trên
   (dùng `unsafeRune` cộng gói `unicode`); `type TitleSetter func(sender uint, title string) error`; `serveTitle`.
4. `proxy.go`: thêm `OpenWindow WindowOpener`, `OpenInMain MainOpener` và `SetTitle TitleSetter` vào `Proxy`, ba
   `case` trong `serveOwn`.
5. Test bảng cho `ValidWindowLink`: link hợp lệ do `formatDeepLink` tạo (pane, view, file có `%2F`, `staged`,
   `orig`, `place`, overview `?solo=1`, `?machine=…`), `/` và `/?machine=<16 hex>` không có fragment (cửa sổ Máy) [RT-1],
   một link diff đổi tên có `file` và `orig` dài khoảng 3000 byte với tên tiếng Việt [RT-13]; và link sai: `//evil.example/`, `/\evil`, `http://…`,
   `/?machine=XYZ`, `/?machine=…&x=1`, `/login`, `/desktop/offline`, `#/s/a"b`, `#javascript:`, ký tự U+2028,
   `#` thứ hai, link 3585 byte, `/%2e%2e/`.
6. Test bảng cho `cleanTitle`: tiêu đề thường giữ nguyên (có dấu tiếng Việt, emoji, `●`); `\x00`, `\x1b` (của `\x1b[31m`; phần `[31m` còn lại là chữ thường), `\n`,
   `\u0085`, `\u202e` (đổi chiều), `\u2066`, `\u200b`, `\ufeff`, `\u00ad`, `\u2800`, `\u3000`, `\u034f`,
   `\ufe0f` bị bỏ hoặc thành dấu cách; `"A\u2003\u2003\u2003B"` thành `"A B"`; chuỗi 200 rune bị cắt còn 128 mà
   không cắt giữa một ký tự nhiều byte; chuỗi chỉ gồm khoảng trắng và ký tự bị bỏ thành rỗng.
7. Test route tiêu đề: thiếu token 403, Origin khác 403, GET 405, `text/plain` 415, thân 3 KB 413, trường lạ 400,
   `x-wails-window-id` lạ 403 `not_a_window`, thành công gọi setter với đúng ID và tiêu đề đã lọc; một header
   `x-wails-window-id` do test đặt chỉ mô phỏng giá trị Wails ghi đè (ghi chú điều này trong test).
8. Test `/desktop/window` [RT-9]: thiếu token 403, Origin khác 403, `Sec-Fetch-Site: cross-site` 403, GET 405,
   `text/plain` 415, thân 5 KB 413, trường lạ 400, link sai 400, opener trả `ErrTooManyWindows` 429
   `too_many_windows`, `ErrTooFast` 429 `too_fast`, `ErrNotReady` 409, opener nil 404; gửi từ ID của cửa sổ chính
   và từ ID một cửa sổ phụ đều 200, opener được gọi đúng một lần với đúng link.
9. Test `/desktop/window/main` (danh sách riêng) [RT-9]: các kiểm tra token, Origin, phương thức, thân như trên;
   opener trả `ErrNotAWindow` khi ID là cửa sổ chính hoặc ID lạ thì 403 `not_a_window`; ID cửa sổ phụ thì 200.

10. Test lọc runtime (`runtime_filter_test.go`), với một handler Wails giả ghi lại thân nhận được:
    - Clipboard `SetText`/`Text` và Browser `OpenURL` đi tiếp; thân Wails nhận giống hệt thân gửi;
    - Window `SetTitle` (object 6), `Close`, `Hide`; Application; Events; Call (0); CancelCall (10); object hay method
      lạ: 403, handler giả không được gọi;
    - thân rỗng với query `object=1&method=0` đi tiếp; query `object=6`: 403;
    - thân nói Clipboard, query nói Window: 403;
    - JSON lỗi, thiếu `method`, `object` là chuỗi: 403; thân 2 MiB không chia: 413;
    - chia phần: phần 0 Clipboard `SetText` với `args` bị cắt giữa chừng rồi phần 1, 2 cùng chunk-id: đi tiếp; phần 0
      Window: 403 và phần 1 cùng chunk-id cũng 403; phần 1 với chunk-id chưa từng thấy: 403; 17 chunk-id cùng lúc:
      cái thứ 17 bị từ chối; chunk-id quá 60 s bị quên;
    - một `copyText` 600 KB thật (tạo thân bằng đúng cách `runtime.ts` chia) đi qua đủ;
    - Origin khác vẫn 403 trước mọi bước trên (thứ tự kiểm tra không đổi);
    - test ghim phiên bản ở trên.

## Todo

- [ ] `ValidWindowLink` và test bảng
- [ ] `cleanTitle`, route `/desktop/title` và test
- [ ] Hai route cửa sổ và test
- [ ] Lọc `/wails/runtime`, xử lý chia phần, test và test ghim phiên bản
- [ ] `go vet ./...` và `go test ./internal/core/...` trong `desktop/`

## Success Criteria

Mọi test trên qua; không route nào mở cửa sổ hay đổi tiêu đề khi kiểm tra thất bại (opener và setter giả đếm số lần
gọi bằng 0); không lời gọi runtime nào ngoài danh sách cho phép tới được handler của Wails.

## Risk

- Lọc runtime làm hỏng một tính năng desktop đang dùng một lời gọi runtime mà danh sách bỏ sót (ví dụ thư viện bên
  thứ ba gọi `Events`). Giảm: Phase 1 ghi log mọi cặp (object, method) trong một phiên dùng đủ tính năng; proxy log
  mỗi lần từ chối (chỉ số), nên lỗi hiện ra ngay khi chạy checklist Phase 5.
- Wails đổi cách mã hóa lời gọi (thứ tự khóa, đường dự phòng query, chia phần). Giảm: test ghim phiên bản; proxy từ
  chối mọi thứ không hiểu (mặc định đóng), nên một thay đổi làm hỏng tính năng chứ không mở lỗ.

- Ngữ pháp quá chặt làm hỏng một link hợp lệ trong tương lai (ví dụ view mới thêm tham số). Giảm: tập ký tự lấy
  từ những gì `encodeURIComponent` để nguyên, không liệt kê tên tham số; test dùng link do chính hàm của PWA tạo
  (sao chép vài mẫu vào test Go, ghi chú nguồn).
- Header `x-wails-window-id`: mã nguồn Wails v3.1.0 ghi đè nó trên cả ba OS (Phase 1). Một bản Wails mới đổi điều
  này sẽ làm `/desktop/window/main` và `/desktop/title` từ chối mọi request (an toàn nhưng hỏng tính năng); test của
  Phase 5 trên app thật sẽ bắt được khi nâng Wails.
