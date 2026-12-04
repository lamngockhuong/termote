<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/branding/termote/social/banner-readme-dark.svg" />
    <img src="assets/branding/termote/social/banner-readme-light.svg" alt="Termote" width="600" />
  </picture>
</p>

<p align="center">
  <a href="https://github.com/lamngockhuong/termote/releases"><img src="https://img.shields.io/github/v/release/lamngockhuong/termote?style=flat-square&color=blue" alt="Release" /></a>
  <a href="https://github.com/lamngockhuong/termote/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/lamngockhuong/termote/ci.yml?branch=main&style=flat-square&label=CI" alt="CI" /></a>
  <a href="https://github.com/lamngockhuong/termote/blob/main/LICENSE"><img src="https://img.shields.io/github/license/lamngockhuong/termote?style=flat-square" alt="License" /></a>
  <a href="https://github.com/lamngockhuong/termote/stargazers"><img src="https://img.shields.io/github/stars/lamngockhuong/termote?style=flat-square&logo=github" alt="GitHub stars" /></a>
  <a href="https://ghcr.io/lamngockhuong/termote"><img src="https://img.shields.io/badge/GHCR-termote-blue?style=flat-square&logo=github" alt="GHCR" /></a>
  <a href="https://hub.docker.com/r/lamngockhuong/termote"><img src="https://img.shields.io/docker/pulls/lamngockhuong/termote?style=flat-square&logo=docker" alt="Docker Pulls" /></a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react&logoColor=black" alt="React" />
  <img src="https://img.shields.io/badge/TypeScript-7.0-3178C6?style=flat-square&logo=typescript&logoColor=white" alt="TypeScript" />
  <img src="https://img.shields.io/badge/PWA-ready-5A0FC8?style=flat-square&logo=pwa&logoColor=white" alt="PWA" />
</p>

<p align="center">
  <a href="https://launch.j2team.dev/products/termote?utm_source=badge-launched&utm_medium=badge&utm_campaign=badge-termote" target="_blank" rel="noopener noreferrer"><img src="https://launch.j2team.dev/badge/termote/dark" alt="Termote - Launched on J2TEAM Launch" width="170" height="36" loading="lazy" /></a>
  &nbsp;
  <a href="https://unikorn.vn/p/termote?ref=embed-termote" target="_blank"><img src="https://unikorn.vn/api/widgets/badge/termote?theme=dark" alt="Termote trên Unikorn.vn" width="170" height="42" /></a>
</p>

Điều khiển từ xa các công cụ CLI (Claude Code, Codex, OpenCode, terminal bất kỳ) từ mobile/desktop qua PWA.

> [!NOTE]
> Termote 1.0 không nâng cấp được bản cài 0.x. Hãy gỡ 0.x theo
> [tài liệu 0.x đã lưu trữ](https://termote.ohnice.app/vi/0.x/), rồi cài 1.0 bằng các lệnh ở
> [Bắt Đầu Nhanh](#bắt-đầu-nhanh).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/vi/#xem-trong-một-phút"><img src="website/public/video/termote-intro.jpg" alt="Xem video Termote trong một phút" width="720" /></a>
</p>

## Tính Năng

- **Chuyển đổi session**: Nhiều tmux sessions với tạo/sửa/xóa
- **Tab sessions**: Thanh tab ngang để chuyển nhanh giữa các cửa sổ
- **Backend Herdr** (native hoặc trong container): điều khiển workspace của Herdr thay cho tmux, kèm huy hiệu trạng thái của agent lập trình trên từng pane — xem [Cài đặt Native](https://termote.ohnice.app/vi/installation/native/)
- **View Chat**: đọc và trả lời một pane đang chạy Claude Code, Codex (khởi động với `--no-daemon`) hoặc OpenCode 2 như một cuộc trò chuyện, có gợi ý slash command, nút trả lời hộp thoại, trích một đoạn trong chat vào câu trả lời và danh sách subagent đang chạy, chạm một lần là đọc được hội thoại riêng của từng subagent — xem [Chat với agent](https://termote.ohnice.app/vi/usage/agent-chat/)
- **Lịch sử phiên**: liệt kê các phiên Claude Code, Codex và OpenCode đã chạy trong thư mục của pane, đọc lại một phiên, tiếp tục nó trong tab mới hoặc fork một phiên đang chạy — xem [Tiếp tục phiên cũ](https://termote.ohnice.app/vi/usage/agent-chat/#tiếp-tục-phiên-cũ)
- **Token và chi phí**: số token và chi phí ước tính của từng phiên agent, kèm tổng theo ngày — xem [Token và chi phí](https://termote.ohnice.app/vi/usage/overview/#token-và-chi-phí)
- **File mà một phiên đã sửa**: danh sách file một phiên agent đã sửa, có trong Changes và trong lịch sử phiên, chạm vào file nào thì mở diff của file đó — xem [Changes](https://termote.ohnice.app/vi/usage/changes/#file-mà-một-session-đã-sửa)
- **View Files và Changes**: duyệt thư mục của pane và các thay đổi git trong đó, xem trước file Markdown, trên mọi backend kể cả psmux trên Windows — xem [Files và Changes](https://termote.ohnice.app/vi/usage/files/)
- **Hàng đợi tin nhắn và link file trong Chat**: viết sẵn tin nhắn khi agent còn đang làm, tin nhắn được gửi khi agent xong; chạm vào đường dẫn file agent đã viết để mở file đó trong Files, đúng dòng
- **Review và đưa vào stage**: comment trên từng dòng trong Changes và Files rồi gửi bản review cho agent; đưa vào stage, bỏ khỏi stage hoặc hủy thay đổi theo từng file hay từng hunk
- **Xem và sửa trong Files**: xem PDF, .xlsx, .docx ở chế độ chỉ đọc; mở và lưu file Shift-JIS, EUC-JP, UTF-16; sửa Markdown cạnh bản xem trước cập nhật ngay khi gõ
- **Mở trong Windows** (WSL): khi server chạy trong WSL, sao chép đường dẫn Windows của một file, hoặc mở file hay thư mục bằng chương trình tương ứng của Windows
- **Places**: đưa một thư mục nằm ngoài pane vào Files bằng `termote start --allow-path <dir>` — xem [Places](https://termote.ohnice.app/vi/usage/files/#places)
- **Task**: chạy script trong `package.json` và target trong Makefile của pane, gửi lần chạy lỗi cho agent — xem [Task](https://termote.ohnice.app/vi/usage/tasks/)
- **Worktree**: mở một git worktree thành nhóm riêng, từ nhánh mới hoặc nhánh có sẵn (Herdr, tmux, Zellij, herdr-core, psmux) — xem [Worktree](https://termote.ohnice.app/vi/usage/sessions/#worktree)
- **Cửa sổ riêng** (desktop): mở một file, diff, tab, pane hoặc trang tổng quan trong cửa sổ riêng
- **Đính kèm ảnh**: gửi ảnh từ điện thoại vào terminal hoặc vào tin nhắn trong view Chat, agent đọc ảnh qua đường dẫn; ảnh đã dán vào Claude Code, Codex hay OpenCode mở lại được từ view Chat
- **Backend Zellij** (Linux, macOS hoặc trong container): điều khiển các phiên, tab và pane Zellij của bạn thay cho tmux (Zellij 0.45.0 trở lên), chọn bằng `--mux zellij` — xem [Cài đặt Native](https://termote.ohnice.app/vi/installation/native/)
- **Backend herdr-core** (native, mọi hệ điều hành): hiện đúng các không gian làm việc, tab và pane mà ứng dụng herdr đang hiện, với Termote là thêm một client của herdr-core (`hc` 0.1.16 trở lên), chọn bằng `--mux hc` — xem [Backend herdr-core](https://termote.ohnice.app/vi/installation/native/#backend-herdr-core)
- **Máy**: theo dõi và điều khiển agent trên các máy khác của bạn từ một Termote, qua SSH bằng một khóa chỉ dùng được để vào Termote ở máy đó (`termote machine add <alias>`) — xem [Máy](https://termote.ohnice.app/vi/usage/machines/)
- **Orchestrator**: một phiên Claude Code hoặc Codex điều phối các agent ở những pane khác: trạng thái của chúng, giao việc cho một agent, câu trả lời của nó, hộp thoại của nó, một agent mới trong worktree riêng (`termote agents`) — xem [Orchestrator](https://termote.ohnice.app/vi/usage/orchestrator/). Skill của nó đi kèm Termote (`termote skills install`) hoặc cài dưới dạng plugin từ [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` trong Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` trong Codex); chỉ cài một trong hai cách
- **Kế hoạch và job**: việc orchestrator giao đi, thành các job có mức ưu tiên, các job phải chờ và workspace, kèm pull request và CI của chúng (check lỗi được gửi lại cho agent), và bước kết thúc đóng tab, xoá worktree sau khi bạn đồng ý (`termote agents job ...`) — xem [Orchestrator](https://termote.ohnice.app/vi/usage/orchestrator/)
- **Câu hỏi cho bạn**: orchestrator ghi lại những gì nó hỏi bạn (`termote agents ask add`); bạn trả lời hoặc bỏ qua từng câu ở tab **Kế hoạch** hay trong chat của orchestrator đã hỏi, trên Termote này hoặc của một máy khác; job có agent đang đứng ở hộp thoại nằm trong cột **Đang chờ bạn** — xem [Câu hỏi chờ bạn](https://termote.ohnice.app/vi/usage/orchestrator/#câu-hỏi-chờ-bạn)
- **Plugin Herdr**: mở pane Herdr đang dùng trong Termote, hiện liên kết thành mã QR để quét bằng điện thoại, bật hoặc tắt server mà không rời Herdr — xem [Plugin Herdr](https://termote.ohnice.app/vi/usage/herdr-plugin/)
- **Thân thiện mobile**: Bàn phím ảo (Tab/Ctrl/Shift/mũi tên, mở rộng được)
- **Hỗ trợ cử chỉ**: Vuốt cho Ctrl+C, Tab, cuộn màn hình
- **Lịch sử lệnh**: Gợi nhớ các lệnh đã gửi trước đó với tìm kiếm
- **Thao tác nhanh**: Phím ⋯ ghim ở cuối thanh công cụ mobile mở hàng Actions gồm các thao tác phổ biến (clear, cancel, exit)
- **Kiểu giao diện**: Neutral, Terminal hoặc Native, chọn trong Settings, độc lập với theme sáng/tối, kèm một màu nhấn dùng chung cho mọi kiểu
- **Ngôn ngữ giao diện**: tiếng Anh hoặc tiếng Việt, chọn trong Settings; Auto theo ngôn ngữ trình duyệt
- **Mang cài đặt theo**: xuất cài đặt của trình duyệt này ra file rồi nhập vào trình duyệt khác, hoặc xem lại các cài đặt mà agent lập trình đề xuất bằng `termote settings propose` — xem [Settings](https://termote.ohnice.app/vi/usage/settings/#xuất-và-nhập)
- **Vẽ terminal bằng GPU**: terminal được vẽ bằng WebGL2 khi thiết bị có GPU, nhờ vậy output dài vẫn cuộn mượt
- **Chỉ báo kết nối**: Trạng thái server real-time, tự phát hiện mất kết nối
- **Kiểm tra cập nhật**: Tự động thông báo khi GitHub có bản phát hành mới
- **PWA**: Cài được ra màn hình chính, hoạt động offline
- **Sessions bền vững**: tmux giữ sessions sống
- **Sidebar thu gọn**: Giao diện desktop với thanh sidebar bật/tắt
- **Ứng dụng desktop** (Windows, macOS, Linux; chưa ký mã): Termote trong cửa sổ riêng, không cần cổng web (`termote start --web=false`), có thông báo của hệ điều hành, và trên Windows còn chọn được termote trong WSL làm đích — xem [Ứng dụng desktop](https://termote.ohnice.app/vi/installation/desktop/)
- **Chế độ toàn màn hình**: Trải nghiệm terminal toàn màn hình
- **Chạy như một service**: `termote start` đăng ký một service của người dùng (systemd, launchd, Scheduled Task) tự khởi động khi đăng nhập
- **Lưu cấu hình**: `termote start` lưu các tùy chọn của nó, mật khẩu được lưu ở dạng mã hóa

## Ảnh Chụp Màn Hình

**[Dùng thử bản demo](https://termote.ohnice.app/demo/)**: chính ứng dụng chạy ngay trong trình duyệt, trên điện thoại hay máy tính, với dữ liệu giả và không cần cài đặt.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat và Changes trên điện thoại" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Lịch sử phiên, OpenCode và Machines trên điện thoại" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Ba kiểu giao diện Neutral, Terminal và Native, ở chế độ sáng và tối" width="720" />
</p>

## Kiến Trúc

```mermaid
flowchart TB
    subgraph Client["Client (Mobile/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Điều Khiển Cử Chỉ"]
        Keyboard["Bàn Phím Ảo"]
    end

    subgraph Server["termote Server :7680"]
        Static["Static Files"]
        Stream["Terminal WebSocket /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Danh sách Host được phép + chặn Origin/CSRF"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Mux Backend (tmux/psmux, Herdr, Zellij hoặc herdr-core)"]
        Mux["Mux interface"]
        tmux["tmux/psmux (PTY)"]
        herdr["Herdr"]
        zellij["Zellij"]
        hc["herdr-core (hc)"]
        Shell["Shell"]
        Tools["CLI Tools"]
    end

    Gestures --> PWA
    Keyboard --> PWA
    PWA --> Static
    PWA <--> Stream
    PWA --> API
    Guard -.-> Static & Stream & API
    Auth -.-> Static & Stream & API
    Stream --> Mux
    API --> Mux
    Mux --> tmux & herdr & zellij & hc
    tmux --> Shell --> Tools
```

Chính termote truyền luồng terminal (PTY trên Unix, ConPTY trên Windows) tới xterm.js trong PWA; không có tiến trình terminal riêng nào đứng sau để proxy tới. Mô hình chặn request đầy đủ nằm ở [`docs/system-architecture.md`](docs/system-architecture.md).

## Bắt Đầu Nhanh

> 📖 **Mới dùng Termote?** Xem [Hướng dẫn Bắt đầu](docs/vi/getting-started.md) để có hướng dẫn chi tiết kèm ví dụ.

**Linux / macOS:**

```bash
curl -fsSL https://termote.ohnice.app/install.sh | sh
termote start
```

**Homebrew (macOS, Linux):**

```bash
brew install lamngockhuong/tap/termote
termote start
```

Bản cài bằng Homebrew được cập nhật qua brew, không dùng `termote update`: `brew upgrade termote && termote restart`. Gỡ bằng `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Cài bằng agent lập trình:** dán prompt ở trang [Cài bằng agent](https://termote.ohnice.app/vi/installation/agent/) vào Claude Code, Codex hoặc agent khác. Agent làm theo [`agents.md`](https://termote.ohnice.app/agents.md), kiểm tra server đã trả lời rồi để bạn tự xem mật khẩu.

Trình cài đặt chỉ cần `curl`, `tar` và `sha256sum`/`shasum` (trên Windows là PowerShell), không cần sudo hay quyền admin. Nó kiểm tra mã băm SHA-256 của gói tải về, cài lệnh `termote` và không khởi động gì cả. `termote start` lưu các tùy chọn, tạo mật khẩu ở lần chạy đầu (chỉ in ra một lần, và chỉ khi chạy trong terminal; xem lại bằng `termote show-password`), đăng ký service rồi khởi động nó. Mở `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

Cần cài sẵn một backend terminal: tmux (`sudo apt install tmux`, `brew install tmux`), psmux trên Windows (`winget install psmux`), hoặc [Herdr](https://termote.ohnice.app/vi/installation/native/). Lần `start` đầu tiên sẽ tự nhận ra nên dùng backend nào. [Zellij](https://zellij.dev/documentation/installation) 0.45.0 trở lên (Linux, macOS) không bao giờ được tự nhận ra: hãy chọn bằng `--mux zellij`. [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 trở lên, mọi hệ điều hành, chỉ chạy native) cũng không được tự nhận ra: hãy chọn bằng `--mux hc`.

### Tùy chọn thường dùng

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Các tùy chọn được lưu lại: tham số nào không truyền thì giữ giá trị đã lưu, còn tham số kiểu bật/tắt thì tắt bằng `=false` (`termote start --lan=false`). Các tham số giống nhau trên mọi hệ điều hành, kể cả PowerShell.

### Lệnh hằng ngày

```bash
termote status                       # What the running server reports
termote stop                         # Stop (it starts again at the next login)
termote restart                      # Restart with the saved options
termote logs follow                  # Tail the logs
termote show-password                # Print the saved username and password
termote url --qr                     # The link to open, as a QR code for a phone
termote pair                         # A one-time code that signs a new device in
termote devices                      # List the paired devices (devices revoke <id>)
termote machine add <ssh alias>      # Reach another computer's Termote (Machines in the sidebar)
termote skills install               # The orchestrator skill for Claude Code and Codex
termote update                       # Update to the latest release
termote uninstall                    # Remove the service, the command, the install and uploads
```

`update` chuyển sang phiên bản mới, khởi động lại service và quay về phiên bản cũ nếu bản mới không chạy lên được. `uninstall` giữ lại cấu hình (`~/.config/termote`) và logs (`~/.local/state/termote`), đồng thời in ra cả hai đường dẫn; `uninstall --purge` xoá luôn cả hai.

## Cài Đặt

### Cài một phiên bản cố định

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Không có `TERMOTE_VERSION`, trình cài đặt lấy bản phát hành ổn định mới nhất (từ 1.0 trở lên) và để nguyên bản đã cài. Có biến này, phiên bản đó được cài bên cạnh bản hiện tại và trở thành phiên bản đang dùng; cách này cũng sửa được một bản cài bị hỏng. Bản phát hành thử (`X.Y.Z-rc.N`) chỉ được cài khi chỉ định tên theo cách này (hoặc bằng `termote update --version`), và chỉ sau khi đã phát hành; xem [Hướng dẫn triển khai](docs/deployment-guide.md#pre-releases).

### Chế độ container

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` chạy image `ghcr.io/lamngockhuong/termote` đúng với phiên bản của `termote` đã cài, bằng podman (ưu tiên) hoặc docker, trên port 7680, gắn thư mục `~/termote-workspace` vào `/workspace`. Lệnh nhận `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` và `--build` (chỉ trong bản checkout); các giá trị này được lưu riêng với tùy chọn của `start`, còn tên đăng nhập và mật khẩu thì dùng chung với server native. Docker tự khởi động lại container sau khi máy khởi động lại; Podman chạy không cần quyền root thì không có tiến trình nền nào khởi động lại container, nên hãy chạy nó dưới dạng Quadlet unit.

> **Lưu ý bảo mật**: Tránh mount trực tiếp `$HOME` — các thư mục nhạy cảm như `.ssh`, `.gnupg` sẽ truy cập được từ trong container. Hãy mount các thư mục dự án cụ thể.

### Docker không qua CLI

```bash
# Generates a password: docker exec termote cat /home/termote/.config/termote/password
docker run -d --name termote -p 7680:7680 \
  -v ~/projects:/workspace \
  ghcr.io/lamngockhuong/termote:latest

# With your own credentials
docker run -d --name termote -p 7680:7680 \
  -e TERMOTE_USER=admin -e TERMOTE_PASS=secret \
  ghcr.io/lamngockhuong/termote:latest
```

| Biến Môi Trường | Mô Tả                                                                                   |
| --------------- | --------------------------------------------------------------------------------------- |
| `TERMOTE_USER`  | Tên đăng nhập basic auth (mặc định: `admin`)                                            |
| `TERMOTE_PASS`  | Mật khẩu basic auth (mặc định: tự sinh, lưu ở `/home/termote/.config/termote/password`) |
| `NO_AUTH`       | Đặt `true` để tắt xác thực                                                              |

### Ứng dụng desktop

Ứng dụng desktop (Windows, macOS, Linux) được tải riêng từ [trang các bản phát hành](https://github.com/lamngockhuong/termote/releases): bộ cài và `termote update` không bao giờ cài hay cập nhật nó. Ứng dụng cần server native trên cùng máy và tới server qua `termote desktop-link` chứ không qua mạng, nên cổng web có thể tắt hẳn:

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Ứng dụng chưa được ký mã, nên lần đầu mở, macOS Gatekeeper và Windows SmartScreen sẽ cảnh báo: hãy kiểm tra file với `.sha256` của nó trước, rồi bấm `Open Anyway` trong `System Settings → Privacy & Security`, hoặc `More info` → `Run anyway`. Trên Windows, ứng dụng còn tới được termote chạy trong một bản WSL (`Termote → Target → WSL: <distro>`). Chi tiết ở trang [Ứng dụng desktop](https://termote.ohnice.app/vi/installation/desktop/).

### Biên dịch từ mã nguồn

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` tạo bản build của PWA rồi nhúng vào `server/termote`; cần có Go, Node.js và pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) chỉ dùng để chạy từ bản checkout: nó biên dịch lại binary dành cho phát triển khi mã nguồn mới hơn, rồi chạy binary đó với cùng các tham số. `termote update` từ chối chạy trong bản checkout; hãy dùng `git pull && make build`.

### Nâng cấp từ 0.x

Không có đường nâng cấp từ 0.x: bản 1.0 cài vào chỗ khác và không đọc cấu hình của 0.x. Hãy gỡ 0.x theo [tài liệu 0.x đã lưu trữ](https://termote.ohnice.app/vi/0.x/), sau đó cài 1.0 bằng các lệnh ở trên.

## Chế Độ Triển Khai

```mermaid
flowchart LR
    subgraph Container["Chế Độ Container"]
        direction TB
        C1["Docker/Podman"] --> C2["termote :7680 (tự truyền luồng terminal)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Chế Độ Native"]
        direction TB
        N1["Hệ Thống Host"] --> N2["termote :7680 (tự truyền luồng terminal)"] --> N3["tmux/psmux, Herdr, Zellij hoặc herdr-core + Công Cụ Host"]
    end

    User["Người Dùng"] --> Container & Native
```

| Chế Độ    | Lệnh                   | Trường Hợp Sử Dụng                      | Nền Tảng              |
| --------- | ---------------------- | --------------------------------------- | --------------------- |
| Native    | `termote start`        | Truy cập công cụ trên host (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Môi trường tách biệt                    | macOS, Linux, Windows |

Server native chạy dưới dạng service của người dùng: systemd user unit trên Linux (một tiến trình chạy tách riêng ở nơi không có systemd cho người dùng, chẳng hạn WSL2 không bật systemd), launchd agent trên macOS, Scheduled Task chạy khi đăng nhập trên Windows.

### Tùy chọn của `start`

| Flag                              | Mô Tả                                                                                                           |
| --------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (mặc định: 7680, Windows: 7690)                                                                            |
| `--lan[=false]`                   | Lắng nghe trên mọi interface (mặc định: chỉ localhost)                                                          |
| `--tailscale <host[:port]>`       | Công bố qua Tailscale HTTPS (port mặc định 443)                                                                 |
| `--no-tailscale`                  | Ngừng công bố qua Tailscale                                                                                     |
| `--cloudflare <host>`             | Tên máy của một Cloudflare Tunnel do bạn chạy; cảnh báo khi phía trước nó không có Cloudflare Access            |
| `--no-cloudflare`                 | Bỏ tên máy Cloudflare đã lưu                                                                                    |
| `--proxy-client-header <name>`    | Header mà proxy đặt địa chỉ của client vào (mặc định khi có `--cloudflare`: `CF-Connecting-IP`)                 |
| `--no-proxy-client-header`        | Ngừng đọc header đó                                                                                             |
| `--no-auth[=false]`               | Tắt xác thực (basic auth)                                                                                       |
| `--mux <tmux\|herdr\|zellij\|hc>` | Backend terminal (mặc định: herdr nếu đang chạy, nếu không thì tmux; zellij: Linux, macOS; hc: herdr-core)      |
| `--allow-host <name>`             | Cho phép thêm một giá trị header Host (lặp lại được; không có ký tự đại diện, xem ghi chú bảo mật)              |
| `--remove-host <name>`            | Bỏ một tên Host đã cho phép (lặp lại được)                                                                      |
| `--allow-local-user <name>`       | Cho một người dùng hệ điều hành khác trên máy này kết nối, ví dụ một proxy ngược (lặp lại được; Linux, Windows) |
| `--remove-local-user <name>`      | Thôi cho người dùng đó kết nối (lặp lại được)                                                                   |
| `--allow-path <dir>`              | Đưa một thư mục vào Files, trong mục Places (lặp lại được)                                                      |
| `--remove-path <dir>`             | Bỏ một thư mục đã cho phép (lặp lại được)                                                                       |
| `--allow-herdr-no-auth`           | Bắt buộc khi dùng cùng `--mux herdr --no-auth`                                                                  |
| `--allow-hc-no-auth`              | Bắt buộc khi dùng cùng `--mux hc --no-auth`                                                                     |
| `--user <name>`                   | Tên đăng nhập (mặc định: `admin`; dùng chung với container)                                                     |
| `--fresh`                         | Đặt mật khẩu mới                                                                                                |

### Với Tailscale HTTPS

Dùng `tailscale serve` để có HTTPS tự động (không cần tự quản lý chứng chỉ):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let termote run tailscale serve
```

Ánh xạ được áp dụng lại mỗi lần server khởi động. `stop`, `start --no-tailscale` và `uninstall` chỉ gỡ ánh xạ của riêng Termote.

## Hỗ Trợ Nền Tảng

| Nền Tảng | Container | Native | Trình Cài Đặt |
| -------- | --------- | ------ | ------------- |
| Linux    | ✓         | ✓      | `install.sh`  |
| macOS    | ✓         | ✓      | `install.sh`  |
| Windows  | ✓         | ✓      | `install.ps1` |

> **Hỗ trợ Windows**: Chế độ container yêu cầu Docker Desktop hoặc Podman Desktop; chế độ native yêu cầu [psmux](https://github.com/psmux/psmux) (bộ ghép kênh terminal tương thích tmux cho Windows), cài bằng `winget install psmux`, hoặc một server [Herdr](https://herdr.dev/#install) đang chạy.

## Sử Dụng Mobile

| Hành Động              | Cử Chỉ             |
| ---------------------- | ------------------ |
| Hủy/ngắt               | Vuốt trái (Ctrl+C) |
| Tự hoàn thành bằng Tab | Vuốt phải          |
| Cuộn xuống             | Vuốt lên           |
| Cuộn lên               | Vuốt xuống         |
| Dán                    | Nhấn giữ           |
| Cỡ chữ                 | Chụm vào/ra        |

Thanh công cụ ảo cung cấp: Tab, Esc, Ctrl, Shift, phím mũi tên, và các tổ hợp phím thường dùng. Hỗ trợ tổ hợp Ctrl+Shift (dán, sao chép). Chuyển đổi giữa chế độ thu gọn và mở rộng để có thêm phím (Home, End, Delete, v.v.).

## Cấu Trúc Dự Án

```
termote/
├── Makefile                # Build/test/run commands
├── Dockerfile              # Container image (termote + tmux + herdr + zellij)
├── docker-compose.yml      # Development from a checkout only
├── entrypoint.sh           # Container entrypoint
├── docs/                   # Documentation
│   └── images/screenshots/ # App screenshots
├── desktop/                # Desktop app (Wails v3), reaches the server through `termote desktop-link`
├── pwa/                    # React PWA
│   └── src/
│       ├── components/
│       ├── contexts/
│       ├── hooks/
│       ├── types/
│       └── utils/
├── server/                 # Go server + CLI (single binary)
│   ├── main.go             # Entry point (no args = menu, `serve` = server, else CLI)
│   ├── serve.go            # Server (PWA, auth, guards)
│   ├── mux.go              # Mux interface + /api/mux/* routes
│   ├── mux_tmux.go         # tmux/psmux backend
│   ├── mux_herdr.go        # Herdr backend
│   ├── mux_zellij*.go      # Zellij backend (commands, Chat view and Files)
│   ├── zellij_*.go         # Termote's Zellij clients, view-only stream, a pane's shell
│   ├── mux_hc*.go, hc_*.go # herdr-core backend (hc connect client, herdr-app document)
│   ├── stream.go           # Terminal WebSocket (xterm.js stream)
│   ├── agent_*.go          # Chat view, session history, tokens and cost (Claude Code, Codex, OpenCode)
│   ├── job_*.go, ask_*.go  # The orchestrator's job ledger and its questions for the user
│   ├── skills/             # The orchestrator skill (`termote skills install`, termote-plugins)
│   ├── cli*.go             # start/stop/update/container/logs/menu subcommands
│   └── webui/              # PWA embedded in the binary (filled by make build)
├── scripts/
│   ├── install.sh          # Unix online installer (curl | sh)
│   ├── install.ps1         # Windows online installer (irm | iex)
│   ├── termote.sh          # Unix shim: builds and runs a checkout
│   ├── termote.ps1         # Windows PowerShell shim: builds and runs a checkout
│   ├── termote-plugins.sh  # Writes the termote-plugins marketplace at each stable release
│   └── package-desktop.sh  # Builds and packages the desktop app for one platform
├── tests/                  # Test suite
│   ├── test-termote.sh     # Unix shim tests
│   ├── test-termote.ps1    # Windows shim tests
│   ├── test-install.sh     # Unix installer tests
│   ├── test-install.ps1    # Windows installer tests
│   └── test-entrypoints.sh # Container entrypoint tests
├── herdr-plugin/           # Herdr plugin (open a pane in Termote, QR code, start/stop)
├── video/                  # Remotion intro video
└── website/                # Astro Starlight docs site
    └── src/content/docs/   # MDX documentation
```

## Phát Triển

```bash
make build          # Build the PWA and embed it in server/termote
make test           # Run all tests
make health         # Check service health
make clean          # Stop containers
make build-desktop  # The desktop app (needs the system libraries in desktop/README.md)
make test-desktop   # Its tests (not part of make test, same libraries)

# E2E tests (requires running server)
./scripts/termote.sh start           # Start server first
pnpm --filter termote test:e2e       # Run Playwright tests
pnpm --filter termote test:e2e:ui    # Run with UI debugger
```

**Kiểm Tra Thủ Công:** Xem [Danh Sách Kiểm Tra](docs/vi/self-test-checklist.md)

## Xử Lý Sự Cố

### Session không lưu được

- Kiểm tra tmux: `tmux ls`
- termote gắn vào session bằng `tmux new-session -A` (có session thì gắn vào, chưa có thì tạo mới)

### Lỗi WebSocket

- Kiểm tra logs server: `termote container logs` (container) hoặc `termote logs server` (native)
- WebSocket của terminal là `/api/mux/stream`, do chính termote phục vụ — không có tiến trình terminal riêng nào cần kiểm tra

### Vấn đề bàn phím mobile

- Đảm bảo có viewport meta tag
- Test trên thiết bị thật, không dùng trình giả lập

### Chế độ native: server không khởi động

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Ghi Chú Bảo Mật

- **Mặc định: chỉ localhost** - không mở LAN trừ khi dùng tham số `--lan`
- **Basic auth bật mặc định** - dùng `--no-auth` để tắt khi phát triển trên máy; mật khẩu được tạo ở lần `termote start` đầu tiên và lưu ở dạng mã hóa
- **Danh sách Host được phép**: request có header `Host` lạ bị từ chối (chống tấn công đổi địa chỉ DNS); thêm các tên tin cậy bằng `--allow-host`, không có ký tự đại diện nào tắt được lớp kiểm tra này
- **Chặn Origin/CSRF**: các request thay đổi trạng thái tới `/api/mux/*` và WebSocket `/api/mux/stream` từ chối request có `Sec-Fetch-Site`/`Origin` đến từ site khác, đồng thời yêu cầu stream token cùng origin và chỉ dùng một lần
- **Chống dò mật khẩu tích hợp** - giới hạn số lần thử (5 lần thử sai/phút mỗi IP, 20/phút mỗi dải IPv6 /64)
- **Backend Herdr**: để lộ mọi workspace Herdr trên máy host, nên `--mux herdr --no-auth` bị từ chối nếu không kèm `--allow-herdr-no-auth`
- **Backend Zellij**: để lộ mọi phiên Zellij đang chạy của người dùng, giống tmux (không có thêm chốt chặn cho `--no-auth`); phím và tin nhắn Chat chỉ đến pane qua terminal của một client Zellij do Termote mở, không bao giờ qua tham số tiến trình mà người dùng cục bộ khác đọc được
- **Backend herdr-core**: herdr-core không có đăng nhập riêng, nên `--mux hc --no-auth` bị từ chối nếu không kèm `--allow-hc-no-auth`, và `container up --mux hc` luôn bị từ chối
- **File service không chứa bí mật**: systemd unit, launchd agent và Scheduled Task không bao giờ chứa mật khẩu
- Dùng HTTPS (Tailscale) cho production
- Giới hạn trong mạng tin cậy/VPN
- Thiết bị đã đăng nhập hoặc đã ghép nối làm được gì, và cần làm gì khi mất một thiết bị: [Mô hình bảo mật](docs/security-model.md)

## Dự Án Khác

| Dự án                                                       | Mô tả                                                                                                                                                          |
| ----------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [GitHub Flex](https://github.com/lamngockhuong/github-flex) | Tiện ích mở rộng đa trình duyệt (Chrome & Firefox) nâng cao giao diện GitHub với các tính năng tăng năng suất                                                  |
| [TabRest](https://github.com/lamngockhuong/tabrest)         | Tiện ích mở rộng Chrome tự động giải phóng các tab không hoạt động để giải phóng bộ nhớ                                                                        |
| [Specpin](https://github.com/lamngockhuong/specpin)         | Ghim các đặc tả nghiệp vụ sống, phiên bản hóa bằng Git lên các phần tử của giao diện web đang chạy (tiện ích mở rộng trình duyệt + một tiến trình Go chạy kèm) |

## Giấy Phép

MIT
