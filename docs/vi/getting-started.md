# Bắt đầu với Termote

Điều khiển Claude Code, Codex, OpenCode, GitHub Copilot hay bất kỳ công cụ terminal nào từ điện thoại, cài đặt chưa tới 5 phút.

## Termote là gì?

Termote (Terminal + Remote) biến trình duyệt thành một terminal dễ dùng trên điện thoại. Termote thêm cử chỉ cảm ứng, bàn phím ảo và quản lý phiên cho các công cụ CLI bạn đang dùng, tất cả trong một PWA bạn có thể cài lên màn hình chính.

Từ bản 1.0.0, một file thực thi duy nhất là `termote` lo mọi việc: phục vụ PWA và API, xử lý xác thực, và tự truyền terminal (PTY trên Unix, ConPTY trên Windows) qua WebSocket `/api/mux/stream` tới xterm.js trong trình duyệt. Termote không còn dùng `ttyd`. CLI cũng nằm trong chính file đó: trình cài đặt đưa thẳng `termote` vào `PATH`, nên không còn lớp shim riêng nào để gọi.

**Bạn có thể dùng Termote để:**

- Điều khiển Claude Code từ điện thoại khi không ngồi ở bàn làm việc
- Theo dõi tiến trình chạy lâu ngay trên điện thoại
- Lập trình cặp bằng cách chia sẻ một phiên terminal
- Chạy công cụ CLI trên server từ xa với giao diện hợp cho cảm ứng

## Cài đặt

> Các tùy chọn chi tiết (cờ của chế độ native, chế độ container, Windows, Tailscale) có trong [Hướng dẫn triển khai](../deployment-guide.md).

Chỉ hai lệnh, trên Linux hoặc macOS:

```bash
curl -fsSL https://termote.ohnice.app/install.sh | sh
termote start
```

Hoặc dùng Homebrew, trên macOS hoặc Linux:

```bash
brew install lamngockhuong/tap/termote
termote start
```

Nếu cài bằng Homebrew, bạn cập nhật bằng `brew upgrade termote && termote restart` thay cho `termote update`, và gỡ bằng `termote uninstall && brew uninstall termote`.

Trên Windows (PowerShell):

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

Trình cài đặt chỉ tải bản phát hành đúng hệ điều hành và kiến trúc máy, kiểm tra checksum rồi đặt file vào chỗ; nó không tự khởi động thứ gì. Lần đầu chạy, `termote start` tạo mật khẩu và in ra đúng một lần (chỉ khi chạy trong terminal: agent lập trình hay pipe chỉ thấy tên đăng nhập). Lệnh này cũng đăng ký server với hệ điều hành (systemd/launchd/Scheduled Task) để server vẫn chạy sau mỗi lần đăng nhập, rồi in URL khi server đã phản hồi. Bạn mở URL đó trong trình duyệt. Termote chỉ giữ hash của mật khẩu, không lệnh nào hiện lại được, nên hãy ghi lại ngay. Không có mật khẩu, bạn vẫn đăng nhập được trình duyệt của máy này bằng:

```bash
termote url --open
```

Bạn nhờ agent lập trình (Claude Code, Codex...) cài Termote? Hãy chỉ cho nó [`/agents.md`](https://termote.ohnice.app/agents.md), hoặc `termote help agent` sau khi đã cài.

Muốn chạy trong container thay vì cài native? Chạy `termote container up` (cần podman hoặc docker) thay cho `termote start`; các cờ của lệnh này có trong [Hướng dẫn triển khai](../deployment-guide.md).

## Truy cập từ điện thoại

### Mạng nội bộ (LAN)

Để truy cập Termote từ các thiết bị khác trong cùng mạng:

```bash
termote start --lan
```

Server khi đó lắng nghe trên `0.0.0.0` thay vì `127.0.0.1` (ví dụ: truy cập được qua `http://192.168.1.100:7680`). Mở URL đó trên điện thoại.

Server chỉ nhận request có header `Host` nằm trong danh sách cho phép: luôn có địa chỉ loopback; với `--lan` thì có thêm đúng địa chỉ mà request thực sự gửi tới (nên vẫn chạy khi IP LAN của bạn đổi); cộng với tên Tailscale khi dùng `--tailscale` và hostname Cloudflare khi dùng `--cloudflare`. Nếu bạn truy cập bằng một hostname khác (ví dụ tên máy trong mạng nội bộ), hãy thêm nó bằng `--allow-host <name>` (lặp lại được):

```bash
termote start --lan --allow-host mypc.local
```

File hiện thư mục của pane. Muốn sửa một thư mục nằm ngoài đó (thư mục cấu hình shell, ghi chú), hãy thêm nó thành một Place bằng `--allow-path <dir>` (lặp lại được; `--remove-path <dir>` để bỏ một thư mục), rồi chọn nó trong **Place** ở đầu màn hình File. Termote từ chối chính thư mục home, `~/.ssh` và các thư mục riêng của Termote; xem [Places](../deployment-guide.md#places-folders-outside-the-pane).

```bash
termote start --allow-path ~/.config/fish --allow-path ~/notes
```

### Cài thành PWA

Để dùng trên điện thoại thoải mái nhất, hãy cài Termote thành Progressive Web App:

1. Mở Termote trong trình duyệt của điện thoại
2. **iOS:** Nhấn Chia sẻ → "Thêm vào Màn hình chính"
3. **Android:** Nhấn menu → "Cài đặt ứng dụng" hoặc "Thêm vào Màn hình chính"

PWA chạy được khi không có mạng và dùng như một ứng dụng gốc.

## Sử dụng Termote

### Phiên

Termote cần một backend terminal. Lần `termote start` đầu tiên chọn herdr-core hoặc Herdr nếu một trong hai đang chạy, nếu không thì lấy backend đã cài đứng đầu theo thứ tự [herdr-core](https://herdr.dev/core/) (nên dùng), [Herdr](https://herdr.dev/#install), tmux (psmux trên Windows), [Zellij](https://zellij.dev/documentation/installation). Khi máy có nhiều backend và lệnh chạy trong terminal, nó sẽ hỏi bạn. Trên Windows ARM, Herdr đứng đầu vì herdr-core chưa có bản cho máy này. Nếu máy chưa có backend nào, hãy chạy `termote backend install hc` (hoặc `herdr`); `termote backend list` cho biết máy đang có những backend nào. Lựa chọn được lưu lại; muốn đổi thì chạy `termote backend switch <backend>`: lệnh này tạo lại các workspace và tab của bạn trong herdr-core hoặc Herdr, và cũng đưa bạn quay lại được (còn `termote restart --mux <backend>` chỉ đổi backend).

Termote sắp xếp terminal theo ba cấp: **group → tab → pane**. Với tmux, mỗi group là một phiên tmux (Termote liệt kê mọi phiên trên tmux server, kể cả phiên bạn tự mở) và mỗi tab là một window tmux:

- **Tạo mới:** Nhấn nút "+" trong thanh bên
- **Chuyển phiên:** Nhấn tên phiên trong thanh bên
- **Xóa:** Vuốt sang trái trên một phiên (hoặc dùng biểu tượng xóa)

Các phiên độc lập với nhau: chạy Claude Code ở phiên này, một tiến trình build ở phiên khác.

Để dùng [Herdr](https://herdr.dev/#install), chạy `termote start --mux herdr` (native) hoặc `termote container up --mux herdr` (container). Khi đó một tab có thể có nhiều pane, và mỗi pane hiện một nhãn cho biết trạng thái của agent lập trình đang chạy trong đó. Trong container, Herdr chạy ngay bên trong nên chỉ thấy các terminal của container.

Trên Linux và macOS, bạn cũng có thể dùng [Zellij](https://zellij.dev/documentation/installation) 0.45.0 trở lên bằng `termote start --mux zellij`, hoặc `termote container up --mux zellij` trên mọi máy (image đã có sẵn Zellij). Khi đó một group là một phiên Zellij (Termote liệt kê mọi phiên đang chạy của bạn), một tab là một tab Zellij và một pane là một pane terminal.

Nếu bạn dùng ứng dụng herdr, `termote start --mux hc` hiện đúng các space, tab và pane mà ứng dụng đang hiện trên máy này; Termote khi đó là thêm một client của [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 trở lên, trên mọi hệ điều hành). Tab hay pane chia mới tạo trong Termote hiện trong ứng dụng sau khoảng một giây, và ngược lại. herdr-core không bao giờ chạy trong container.

### Cử chỉ cảm ứng

| Cử chỉ     | Hành động                               |
| ---------- | --------------------------------------- |
| Vuốt trái  | Gửi `Ctrl+C` (ngắt lệnh)                |
| Vuốt phải  | Gửi `Tab` (tự động hoàn thành)          |
| Vuốt lên   | Cuộn xuống (quay lại phần output mới)   |
| Vuốt xuống | Cuộn lên (xem lại phần output trước đó) |

### Bàn phím ảo

Thanh công cụ ở dưới cùng có các phím bổ trợ:

- **Tab** — tự động hoàn thành
- **Ctrl** — chạm một lần rồi chạm phím khác để gửi Ctrl+phím
- **Shift** — chạm một lần để áp Shift cho phím kế tiếp (Shift+Tab = lùi tab)
- **Esc** — phím Esc (hữu ích khi dùng vim)
- **↑ / ↓** — duyệt lịch sử lệnh

## Cách dùng thường gặp

### Chạy Claude Code từ điện thoại

1. Mở một phiên trong Termote
2. Gõ `claude` để khởi động Claude Code
3. Dùng cử chỉ cảm ứng: vuốt xuống/lên để cuộn output, vuốt phải để tự động hoàn thành bằng Tab
4. Dùng bàn phím ảo cho các phím đặc biệt (Ctrl+C để ngắt)

### Trả lời agent trong chế độ xem Chat

Khi một pane chạy Claude Code, Codex (khởi động bằng `codex --no-daemon`) hoặc OpenCode 2, thanh
tiêu đề có thêm chế độ xem **Chat**: cuộc trò chuyện hiện thành các tin nhắn, có ô để gửi tin tiếp theo
(kèm ảnh), lệnh `/`, và các thẻ để trả lời hộp thoại xin quyền của agent. Tin bạn gửi lúc agent
đang làm sẽ chờ tới khi lượt đó kết thúc. Xem [Agent Chat](https://termote.ohnice.app/vi/usage/agent-chat/).

### Mở lại một phiên cũ

**Lịch sử phiên** (nút lịch sử trong chế độ xem Chat, hoặc Bảng lệnh) liệt kê các phiên Claude Code,
Codex và OpenCode đã chạy trong thư mục của pane, kèm số token, chi phí ước tính và các file phiên đó
đã sửa. Bạn có thể đọc một phiên, tiếp tục nó trong tab mới, hoặc rẽ nhánh một phiên còn đang chạy.
Xem [Tiếp tục phiên cũ](https://termote.ohnice.app/vi/usage/agent-chat/#tiếp-tục-phiên-cũ).

### Điều phối các agent từ một phiên

Một phiên Claude Code hoặc Codex có thể điều phối các agent ở những pane khác của bạn: xem trạng
thái của chúng, giao nhiệm vụ cho một agent trong git worktree riêng, chờ nhiều agent cùng lúc, xem
lại thay đổi của chúng và hỏi bạn những gì chỉ bạn mới quyết được. Cài skill của nó bằng
`termote skills install`, hoặc cài dạng plugin từ [termote-plugins](https://github.com/lamngockhuong/termote-plugins)
(trong Claude Code: `/plugin marketplace add lamngockhuong/termote-plugins`, rồi
`/plugin install termote@termote`); chỉ cài theo một cách. Các việc và câu hỏi nó dành cho bạn hiện
trong tab **Kế hoạch** của màn hình tổng quan, nơi bạn trả lời ngay trên điện thoại. Xem
[Orchestrator](https://termote.ohnice.app/vi/usage/orchestrator/).

### Theo dõi tiến trình chạy lâu

1. Khởi động tiến trình trong một phiên (ví dụ: `npm run build`)
2. Chuyển sang phiên khác trong lúc nó chạy
3. Quay lại xem output; phiên vẫn còn nguyên

### Làm việc với nhiều phiên

1. **Phiên 1:** Chạy dev server (`npm run dev`)
2. **Phiên 2:** Chạy Claude Code để lập trình cùng AI
3. **Phiên 3:** Theo dõi log (`tail -f logs/app.log`)
4. Chuyển giữa các phiên bằng thanh bên

## Xử lý sự cố

### Không truy cập được từ điện thoại

- Kiểm tra bạn đã khởi động với cờ `--lan`
- Kiểm tra hai thiết bị có cùng mạng không
- Đối chiếu URL với IP nội bộ của server (`ip addr` hoặc `ifconfig`)
- Kiểm tra tường lửa có cho phép cổng 7680 không
- Nếu nhận lỗi 403 vì Host bị từ chối, `termote logs` ghi đúng lệnh `termote start --allow-host <name>` cần chạy

### Quên mật khẩu

Termote chỉ giữ hash của mật khẩu nên không hiện lại được. Hãy tự chạy các lệnh dưới đây trong terminal của bạn, đừng nhờ agent lập trình, vì transcript của agent sẽ giữ lại mật khẩu:

- `termote url --open` đăng nhập trình duyệt của máy này mà không cần mật khẩu; `termote pair` tạo mã để đăng nhập một thiết bị khác
- `termote restart --fresh` đặt mật khẩu mới và in ra một lần; `termote restart --password-stdin` đọc từ stdin một mật khẩu do bạn tự chọn. Mật khẩu của container: `termote container up --fresh`
- Đặt mật khẩu mới thì mọi thiết bị đã ghép và mọi trình duyệt của server đó đều bị đăng xuất

### Cho thiết bị khác truy cập

Chạy `termote pair` để lấy mã dùng một lần (hiệu lực 5 phút) rồi mở `/pair` trên thiết bị mới; thiết bị
đó có phiên đăng nhập riêng trong 30 ngày (`--expires`), chỉ được xem trừ khi dùng `--role full`. Xem
hoặc đăng xuất thiết bị bằng `termote devices` và `termote devices revoke <id>`, hoặc trong Cài đặt > Thiết bị & đăng nhập.
Tính năng này cần đăng nhập (không dùng được với `--no-auth`). Có thể tin thiết bị đã ghép cặp tới mức
nào: xem [`security-model.md`](../security-model.md).

### Terminal hiển thị không đúng

- Dùng trình duyệt hiện đại (Chrome, Safari, Firefox)
- Xoay ngang màn hình để terminal rộng hơn
- Nếu chữ quá nhỏ, chụm hai ngón để phóng to rồi tải lại trang

### Mất phiên sau khi khởi động lại

- Phiên vẫn còn khi bạn tải lại trang, nhưng mất khi server khởi động lại
- Muốn phiên tự mở lại, hãy thêm lệnh khởi động vào file cấu hình của shell
- Dùng `termote health` để kiểm tra trạng thái dịch vụ

### Mất kết nối

- Kiểm tra cường độ sóng Wi-Fi
- Nếu dùng qua internet (không phải LAN), hãy cân nhắc đặt một reverse proxy có HTTPS phía trước
- PWA tự kết nối lại khi có mạng trở lại

### Chạy được trên Wi-Fi, treo khi dùng dữ liệu di động (Tailscale)

- Thanh tiêu đề đứng ở "Đang tải…", hoặc terminal trắng trơn, và một thông báo cho biết mạng có vẻ
  đang làm rơi các phản hồi lớn
- Đường IPv6 của nhà mạng làm rơi các gói đủ kích thước của Tailscale: hãy hạ MTU của Tailscale trên
  server (`TS_DEBUG_MTU=1200` trong `/etc/default/tailscaled`, rồi khởi động lại `tailscaled`)
- Xem [Treo khi dùng dữ liệu di động](https://termote.ohnice.app/vi/installation/tailscale/)
  để biết cách kiểm tra và các tác dụng phụ

## Nếu bạn đang dùng bản 0.x

Không có cách nâng cấp tại chỗ từ 0.x lên 1.0: cấu trúc cài đặt, định dạng cấu hình và CLI đều đã đổi, và bản 1.0 không đọc gì 0.x để lại. Hãy gỡ hẳn bản 0.x trước. Lệnh `uninstall` của 0.x chỉ dừng dịch vụ, nên bạn cần xóa thêm lệnh `termote` và thư mục cài đặt (`~/.termote`, trừ khi đã đặt `TERMOTE_INSTALL_DIR`):

```bash
# Linux, macOS
~/.termote/scripts/termote.sh uninstall all   # dừng native + container, reset Tailscale serve
~/.termote/scripts/termote.sh unlink          # xóa symlink 'termote'
rm -rf ~/.termote
hash -r                                       # zsh: rehash
```

```powershell
# Windows (PowerShell)
& "$HOME\.termote\scripts\termote.ps1" uninstall all
& "$HOME\.termote\scripts\termote.ps1" unlink
Remove-Item -Recurse -Force "$HOME\.termote"
```

`uninstall all` chạy `tailscale serve reset`, lệnh này xóa mọi mapping `tailscale serve` trên máy chứ không riêng của Termote. Bản cài container còn để lại image đã build (`docker images | grep termote`). Xem thêm các trang lưu trữ của 0.x: [native](https://termote.ohnice.app/vi/0.x/installation/native/#gỡ-cài-đặt) và [container](https://termote.ohnice.app/vi/0.x/installation/docker/#gỡ-cài-đặt). Sau đó cài mới bản 1.0 bằng hai lệnh ở trên.
