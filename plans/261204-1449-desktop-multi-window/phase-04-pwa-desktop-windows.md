---
title: "Phase 4: PWA bản desktop mở cửa sổ qua Go"
status: completed
priority: P1
effort: "6h"
dependencies: [2]
---

# Phase 4: PWA bản desktop mở cửa sổ qua Go

## Overview

Bản desktop của PWA bật lại các lối "Open in new window" và cho chúng gọi `POST /desktop/window` thay vì
`window.open`; "Open in main window" gọi `POST /desktop/window/main` thay vì dựa vào `window.opener` (cửa sổ do Go
tạo không có opener). Trang của mọi cửa sổ (kể cả cửa sổ chính) báo `document.title` cho Go qua
`POST /desktop/title` (quyết định số 4). Bản web giữ hành vi cũ: mọi nhánh mới chỉ chạy khi `isDesktop()` đúng. Vite chỉ bỏ hẳn mã khỏi bản web khi điều kiện
`import.meta.env.MODE === 'desktop'` nằm ngay tại chỗ dùng (`pwa/src/utils/desktop.ts:14-17`); hằng số đường dẫn
khai báo ở cấp module vẫn có trong bản web, như `/desktop/prefs` hôm nay [RT-8].

## Files

- Create: `pwa/src/utils/desktop-windows.ts` (hai hàm gọi route, trả kết quả có kiểu)
- Create: `pwa/src/utils/desktop-windows.test.ts`
- Modify: `pwa/src/utils/open-window.ts` (nhánh desktop cho `openInWindow`, `openMachineInWindow`)
- Modify: `pwa/src/utils/open-window.test.ts`
- Modify: `pwa/src/App.tsx` (`otherWindows`, `openLinkWindow`, `openMachineWindow`, `openInMain`, `mainWindowURL`)
- Modify: `pwa/src/utils/desktop-net.ts` (chú thích đầu file: app vẫn không để webview tự mở cửa sổ, Go mở; thêm
  `installTitle`)
- Modify: `pwa/src/utils/desktop-net.test.ts` (test cho `installTitle`; test hiện có giữ nguyên)
- Modify: `pwa/src/i18n/messages/en/shell.ts`, `pwa/src/i18n/messages/vi/shell.ts` (hai câu mới)

## Requirements

- [ ] `desktop-windows.ts`:
      - `openDesktopWindow(link: string, popup: boolean): Promise<'ok' | 'too_many' | 'too_fast' | 'failed'>` gửi
        `fetch('/desktop/window', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body })`; token
        do `installFetch` của `desktop-net.ts` tự thêm (đã thêm cho mọi request tới app, không cần làm gì thêm).
      - `openInMainDesktop(link: string): Promise<boolean>` gửi `/desktop/window/main`.
      - `link` luôn là đường dẫn tương đối dựng bằng `machineURL(currentMachine(), hash)`, không bao giờ có origin,
        nên khớp ngữ pháp ở Phase 2 (`/`, tùy chọn `?machine=…`, tùy chọn `#/…`); cửa sổ Máy gửi link không có
        fragment [RT-1].
- [ ] `open-window.ts`: giữ chữ ký đồng bộ `(…) => boolean` cho bản web. Bản desktop: hai hàm gọi
      `openDesktopWindow` và trả `true` ngay (kết quả báo sau qua một callback lỗi), hoặc đổi chữ ký thành
      `Promise<boolean | 'too_many'>` cho cả hai bản. Chọn cách ít đụng chạm nhất khi viết; ghi rõ trong code review.
- [ ] `App.tsx`:
      - `otherWindows = desktop` (bỏ `&& !isDesktop()`), để Máy, file, diff, tab/pane, overview và Mod+Enter trong
        palette đều hiện lối mở cửa sổ trên app desktop.
      - `openLinkWindow` và `openMachineWindow`: trên desktop, `too_many` hiện toast `shell.tooManyWindows`,
        `failed` hiện `shell.windowFailed`, `too_fast` không báo gì (nhấp đúp: cửa sổ đầu đã mở) [RT-12]; trên web giữ
        `shell.popupBlocked`.
      - Shift (popup) chỉ đổi kích thước: gửi `popup: true`, Go dùng 1100×800.
      - `openInMain` trên desktop: dựng link như `mainWindowURL` nhưng tương đối (bỏ `solo`), gọi
        `openInMainDesktop`; Go đóng cửa sổ này, nên trang không gọi `window.close()`. Thất bại thì toast
        `shell.windowFailed` và cửa sổ ở lại.
      - `focus` (cửa sổ `solo=1`) vẫn ẩn mọi lối mở cửa sổ khác như hiện nay; cửa sổ Máy (không `solo`) là app đầy
        đủ như trên trình duyệt.
- [ ] `desktop-net.ts` không đổi hành vi: `win.open` vẫn trả `null`, `blockedLink` vẫn chặn link của app có `target`
      mở cửa sổ mới. Không thêm đường nào cho trang tự mở cửa sổ.
- [ ] **Báo tiêu đề** (`installTitle(win)` trong `desktop-net.ts`, gọi từ `installDesktop`, nên chỉ chạy trong trang
      của app ở bản desktop; khung sandbox Mermaid là trang riêng không nạp `desktop-init.ts`):
      - một `MutationObserver` trên `document.head` (`childList`, `subtree`, `characterData`) bắt mọi lần đổi
        `<title>`, bất kể chỗ nào trong app đặt `document.title`;
      - chờ 250 ms không đổi thêm rồi mới gửi (dấu ● và số agent chờ đổi nhanh); gửi lần đầu ngay khi trang nạp;
      - chỉ gửi khi khác tiêu đề đã gửi lần trước; cắt còn 128 ký tự ở trang cho gọn (Go vẫn lọc và cắt lại, không
        tin trang);
      - gửi qua `fetch('/desktop/title', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body })`,
        token do `installFetch` thêm; lỗi thì bỏ qua (tiêu đề không quan trọng tới mức báo lỗi), không thử lại liên
        tục.
- [ ] i18n: `shell.tooManyWindows` ("Too many windows are open. Close one and try again." / "Đang mở quá nhiều cửa
      sổ. Đóng bớt một cửa sổ rồi thử lại.") và `shell.windowFailed` (en + vi), qua `check-i18n.mjs`.

## Implementation Steps

1. Viết `desktop-windows.ts` và test: mock `fetch`, kiểm tra URL, phương thức, header `Content-Type`, thân JSON;
   200 → `ok`, 429 `too_many_windows` → `too_many`, 429 `too_fast` → `too_fast`, 403/409/400/lỗi mạng →
   `failed`.
2. Nhánh desktop trong `open-window.ts`; test với `isDesktop` giả (cách các test khác của bản desktop đang làm,
   ví dụ `desktop-update.test.ts`): `openInWindow('#/s/g/t/p?solo=1', true)` gửi link
   `/#/s/g/t/p?solo=1` (hoặc có `?machine=` khi đang ở một Máy) và `popup: true`; `window.open` không bị gọi.
3. `installTitle` và test với timer giả: đổi `document.title` ba lần trong 100 ms chỉ gửi một request với tiêu đề
   cuối; đặt lại cùng tiêu đề không gửi; tiêu đề 300 ký tự gửi 128; request có `Content-Type: application/json`
   và đi qua `fetch` đã bọc (có header token); bản web (không gọi `installDesktop`) không gửi gì.
4. Sửa `App.tsx`; giữ test hiện có của bản web; thêm test cho `openInMain` nhánh desktop nếu `App` đã có test
   tương tự, không thì kiểm ở Phase 5 bằng app thật.
5. Test `desktop-net.test.ts` hiện có phải qua không sửa (bằng chứng invariant không đổi).
6. `pnpm --filter termote lint`, `pnpm --filter termote exec tsc --noEmit`, vitest các file đã chạm
   (không chạy cả bộ vitest trên máy này; CI chạy).

## Todo

- [ ] `desktop-windows.ts` và test
- [ ] Nhánh desktop trong `open-window.ts` và test
- [ ] `App.tsx`: bật lối mở cửa sổ, `openInMain` bản desktop
- [ ] `installTitle` và test
- [ ] i18n en + vi
- [ ] Lint, tsc, vitest các file liên quan

## Success Criteria

Trong bản build desktop (`vite build --mode desktop`), không còn lời gọi `window.open` trên đường mở cửa sổ. Bản web
không bao giờ gọi `/desktop/window`, `/desktop/window/main` hay `/desktop/title`: test vitest của `open-window.ts`,
`App` (`openInMain`) và `desktop-net.ts` ở chế độ web kiểm `fetch` không được gọi với các đường dẫn đó [RT-8]. Không
dùng grep trên `pwa/dist` làm tiêu chí: bản web hôm nay đã chứa chuỗi `/desktop/prefs` (hằng ở cấp module trong
`pwa/src/utils/desktop-prefs.ts:9`) mà vẫn đúng. Đổi tab trong bất
kỳ cửa sổ nào thì tiêu đề cửa sổ đó đổi theo.

## Risk

- Bản web vô tình mang nhánh desktop. Giảm: điều kiện `import.meta.env.MODE === 'desktop'` nằm ngay trong hàm như
  `wailsRuntime()` ở những chỗ có `fetch`, và test chế độ web ở Success Criteria.
- Đổi chữ ký `openInWindow` làm vỡ nơi gọi khác (`command-palette.tsx`, `files-view.tsx`, `changes-view.tsx`,
  `file-actions-menu.tsx`, `settings-menu.tsx`, `sidebar-machines.tsx`). Giảm: các nơi này nhận callback từ `App.tsx`,
  không gọi `open-window.ts` trực tiếp; `tsc` bắt phần còn lại.
