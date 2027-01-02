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

Điều khiển từ xa các công cụ CLI (Claude Code, Codex, OpenCode hay terminal bất kỳ) từ điện thoại hoặc máy tính qua PWA.

> [!NOTE]
> Termote 1.0 không nâng cấp được bản cài 0.x. Hãy gỡ 0.x theo
> [tài liệu 0.x đã lưu trữ](https://termote.ohnice.app/vi/0.x/), rồi cài 1.0 bằng các lệnh ở
> [Bắt đầu nhanh](#bắt-đầu-nhanh).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/vi/#xem-trong-một-phút"><img src="website/public/video/termote-intro.jpg" alt="Xem video Termote trong một phút" width="720" /></a>
</p>

## Tính năng

- **Chuyển phiên**: nhiều phiên tmux, tạo, sửa và xóa được
- **Tab phiên**: thanh tab ngang để chuyển nhanh giữa các window
- **Backend Herdr** (native hoặc trong container): điều khiển workspace của Herdr thay cho tmux, kèm huy hiệu trạng thái agent lập trình trên từng pane — xem [Cài đặt Native](https://termote.ohnice.app/vi/installation/native/)
- **Chế độ xem Chat**: đọc và trả lời một pane đang chạy Claude Code, Codex (khởi động với `--no-daemon`) hoặc OpenCode 2 dưới dạng cuộc trò chuyện, có gợi ý slash command, nút trả lời hộp thoại, trích một đoạn trong chat vào câu trả lời và danh sách subagent đang chạy; chạm một lần là mở được cuộc trò chuyện riêng của từng subagent — xem [Chat với agent](https://termote.ohnice.app/vi/usage/agent-chat/)
- **Lịch sử phiên**: liệt kê các phiên Claude Code, Codex và OpenCode đã chạy trong thư mục của pane, đọc lại một phiên, mở tiếp phiên đó trong tab mới hoặc fork một phiên đang chạy — xem [Tiếp tục phiên cũ](https://termote.ohnice.app/vi/usage/agent-chat/#tiếp-tục-phiên-cũ)
- **Token và chi phí**: số token và chi phí ước tính của từng phiên agent, kèm tổng theo ngày — xem [Token và chi phí](https://termote.ohnice.app/vi/usage/overview/#token-và-chi-phí)
- **File một phiên đã sửa**: các file mà một phiên agent đã sửa, liệt kê trong Thay đổi và trong lịch sử phiên; chạm vào file nào là mở diff của file đó — xem [View Changes](https://termote.ohnice.app/vi/usage/changes/#file-mà-một-session-đã-sửa)
- **Chế độ xem File và Thay đổi**: duyệt thư mục của pane và các thay đổi git trong đó, có xem trước Markdown, trên mọi backend kể cả psmux trên Windows — xem [View Files](https://termote.ohnice.app/vi/usage/files/)
- **Hàng đợi tin nhắn và link file trong Chat**: xếp hàng một tin nhắn trong lúc agent còn đang làm; chạm vào đường dẫn file mà agent đã viết để mở file đó trong File, đúng dòng
- **Review và stage**: comment trên từng dòng trong Thay đổi và File rồi gửi bản review cho agent; stage, bỏ stage hoặc hủy một thay đổi theo từng file hay từng hunk
- **Xem trước và sửa trong File**: xem PDF, .xlsx, .docx ở chế độ chỉ đọc; mở và lưu file Shift-JIS, EUC-JP, UTF-16; sửa Markdown ngay cạnh bản xem trước cập nhật trực tiếp
- **Mở trong Windows** (WSL): khi server chạy trong WSL, sao chép đường dẫn Windows của một file, hoặc mở file hay thư mục bằng chương trình tương ứng của Windows
- **Place**: đưa một thư mục nằm ngoài pane vào File bằng `termote start --allow-path <dir>` — xem [Places](https://termote.ohnice.app/vi/usage/files/#places)
- **Task**: chạy script trong `package.json` và target trong Makefile của pane, gửi lần chạy lỗi cho agent — xem [Task](https://termote.ohnice.app/vi/usage/tasks/)
- **Worktree**: mở một git worktree thành một group riêng, từ nhánh mới hoặc nhánh có sẵn (Herdr, tmux, Zellij, herdr-core, psmux) — xem [Worktree](https://termote.ohnice.app/vi/usage/sessions/#worktree)
- **Cửa sổ riêng** (desktop): mở một file, diff, tab, pane hoặc trang Tổng quan trong cửa sổ riêng
- **Đính kèm ảnh**: gửi ảnh từ điện thoại vào terminal hoặc vào tin nhắn trong chế độ xem Chat để agent đọc ảnh qua đường dẫn; ảnh đã dán vào Claude Code, Codex hay OpenCode mở lại được từ chế độ xem Chat
- **Backend Zellij** (Linux, macOS hoặc trong container): điều khiển các phiên, tab và pane Zellij của bạn thay cho tmux (Zellij 0.45.0 trở lên), chọn bằng `--mux zellij` — xem [Cài đặt Native](https://termote.ohnice.app/vi/installation/native/)
- **Backend herdr-core** (native, mọi hệ điều hành): hiện đúng các space, tab và pane mà ứng dụng herdr đang hiện, với Termote là thêm một client của herdr-core (`hc` 0.1.16 trở lên), chọn bằng `--mux hc` — xem [Backend herdr-core](https://termote.ohnice.app/vi/installation/native/#backend-herdr-core)
- **Máy**: theo dõi và điều khiển agent trên các máy khác của bạn từ một Termote, qua SSH bằng một khóa chỉ dùng được để vào Termote ở máy đó (`termote machine add <alias>`) — xem [Máy](https://termote.ohnice.app/vi/usage/machines/)
- **Orchestrator**: một phiên Claude Code hoặc Codex điều phối các agent ở những pane khác của bạn: xem trạng thái của chúng, giao cho một agent một nhiệm vụ, đọc câu trả lời và trả lời hộp thoại của agent đó, mở một agent mới trong worktree riêng (`termote agents`) — xem [Orchestrator](https://termote.ohnice.app/vi/usage/orchestrator/). Skill của nó đi kèm Termote (`termote skills install`) hoặc có dạng plugin từ [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` trong Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` trong Codex); chỉ cài một trong hai, đừng cài cả hai
- **Kế hoạch và việc**: phần việc orchestrator giao đi, chia thành các việc có mức ưu tiên, có các việc phải chờ và một workspace, kèm pull request và check CI của chúng (check lỗi được gửi lại cho agent), cùng bước hoàn tất đóng tab và xóa worktree sau khi bạn đồng ý (`termote agents job ...`) — xem [Orchestrator](https://termote.ohnice.app/vi/usage/orchestrator/)
- **Câu hỏi cho bạn**: orchestrator ghi lại những gì nó hỏi bạn (`termote agents ask add`); bạn trả lời hoặc bỏ qua từng câu ở tab Kế hoạch hay trong chat của orchestrator đã hỏi, trên Termote này hoặc trên Termote của một máy; việc nào có agent đang chờ ở một hộp thoại thì hiện trong mục **Đang chờ bạn** — xem [Câu hỏi chờ bạn](https://termote.ohnice.app/vi/usage/orchestrator/#câu-hỏi-chờ-bạn)
- **Tự động hóa**: Termote tự khởi động lần lượt từng việc bạn đã duyệt khi máy còn rảnh, và tạo việc theo lịch cron hoặc mỗi khi có người mở pull request vào repo của bạn (**Cài đặt → Tự động**, mặc định tắt) — xem [Tự khởi động việc](https://termote.ohnice.app/vi/usage/orchestrator/#tự-khởi-động-việc)
- **Xếp hàng lệnh nặng**: `termote gate -- <lệnh>` chờ đến khi máy còn đủ sức rồi mới chạy một lượt build hay test, mỗi lúc chỉ vài lệnh cho tất cả agent trên máy; bảng **Server** cho biết lệnh nào đang chạy, lệnh nào đang chờ, kể cả trên các máy khác của bạn — xem [Xếp hàng lệnh nặng](https://termote.ohnice.app/vi/usage/command-gate/)
- **Gửi cảnh báo sang dịch vụ khác**: server gửi thêm cảnh báo tới ntfy, Slack, Discord, Telegram, hoặc JSON tới URL bất kỳ; vì server tự gửi nên cảnh báo vẫn tới khi ứng dụng đã đóng — xem [Gửi thêm tới](https://termote.ohnice.app/vi/usage/settings/#gửi-thêm-tới)
- **Plugin Herdr**: mở pane Herdr đang được chọn trong Termote, hiện liên kết thành mã QR để mở trên điện thoại, bật hoặc tắt server mà không rời Herdr — xem [Plugin Herdr](https://termote.ohnice.app/vi/usage/herdr-plugin/)
- **Hợp với điện thoại**: thanh phím ảo (Tab/Ctrl/Shift/mũi tên, mở rộng được)
- **Cử chỉ**: vuốt để gửi Ctrl+C, Tab hoặc để cuộn
- **Lịch sử lệnh**: gọi lại các lệnh đã gửi, có tìm kiếm
- **Thao tác nhanh**: phím ⋯ ghim ở cuối thanh công cụ trên điện thoại mở hàng Thao tác gồm các lệnh hay dùng (clear, cancel, exit)
- **Kiểu giao diện**: Trung tính, Terminal hoặc Theo hệ thống, chọn trong Cài đặt, không phụ thuộc chế độ sáng/tối, kèm một màu nhấn dùng chung cho mọi kiểu và các theme màu có sẵn như Dracula hay Gruvbox
- **Ngôn ngữ giao diện**: tiếng Anh hoặc tiếng Việt, chọn trong Cài đặt; Tự động thì theo ngôn ngữ của trình duyệt
- **Mang cài đặt theo**: xuất cài đặt của trình duyệt này ra file rồi nhập vào trình duyệt khác, hoặc xem lại các cài đặt mà một agent lập trình đề xuất bằng `termote settings propose` — xem [Cài đặt](https://termote.ohnice.app/vi/usage/settings/#xuất-và-nhập)
- **Terminal vẽ bằng GPU**: trên thiết bị có GPU, terminal được vẽ bằng WebGL2, nhờ vậy output lớn vẫn mượt
- **Chỉ báo kết nối**: trạng thái server theo thời gian thực, tự phát hiện khi mất kết nối
- **Kiểm tra cập nhật**: tự động báo khi GitHub có bản phát hành mới
- **PWA**: cài được ra màn hình chính, dùng được cả khi offline
- **Phiên bền vững**: tmux giữ các phiên luôn chạy
- **Sidebar thu gọn được**: giao diện desktop có sidebar phiên bật/tắt được
- **Ứng dụng desktop** (Windows, macOS, Linux; chưa ký mã): Termote trong một cửa sổ riêng, không cần cổng web (`termote start --web=false`), có thông báo của hệ điều hành, và trên Windows còn chọn được Termote trong WSL làm đích — xem [Ứng dụng desktop](https://termote.ohnice.app/vi/installation/desktop/)
- **Chế độ toàn màn hình**: terminal chiếm trọn màn hình
- **Chạy như một service**: `termote start` đăng ký một service cấp người dùng (systemd, launchd, Scheduled Task), tự chạy khi bạn đăng nhập
- **Lưu cấu hình**: `termote start` lưu các tùy chọn, riêng mật khẩu thì chỉ lưu hash argon2id

## Ảnh chụp màn hình

**[Dùng thử bản demo](https://termote.ohnice.app/demo/)**: chính ứng dụng thật, chạy ngay trong trình duyệt trên điện thoại hay máy tính, với dữ liệu giả và không cần cài đặt.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat và Thay đổi trên điện thoại" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Lịch sử phiên, OpenCode và Máy trên điện thoại" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat và Thay đổi trên Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="Ứng dụng desktop trên Windows: chế độ xem Chat trong cửa sổ riêng của ứng dụng" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Tab Kế hoạch: một câu hỏi đang chờ bạn trả lời, một lượt chạy theo lịch bị lỡ và các việc xếp thành cột theo trạng thái" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Ba kiểu giao diện Trung tính, Terminal và Theo hệ thống, ở chế độ sáng và tối" width="720" />
</p>

## Kiến trúc

```mermaid
flowchart TB
    subgraph Client["Client (Mobile/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Điều khiển cử chỉ"]
        Keyboard["Bàn phím ảo"]
    end

    subgraph Server["Termote Server :7680"]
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

Termote tự truyền luồng terminal (PTY trên Unix, ConPTY trên Windows) tới xterm.js trong PWA; không có tiến trình terminal riêng nào đứng sau để proxy tới. Xem mô hình chặn request đầy đủ ở [`docs/system-architecture.md`](docs/system-architecture.md).

## Bắt đầu nhanh

> 📖 **Mới dùng Termote?** Xem [Hướng dẫn bắt đầu](docs/vi/getting-started.md) để đi qua từng bước, có kèm ví dụ.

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

Bản cài bằng Homebrew cập nhật qua brew chứ không qua `termote update`: `brew upgrade termote && termote restart`. Gỡ bằng `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Cài bằng agent lập trình:** dán prompt ở trang [Cài bằng agent](https://termote.ohnice.app/vi/installation/agent/) vào Claude Code, Codex hoặc agent khác. Agent làm theo [`agents.md`](https://termote.ohnice.app/agents.md), kiểm tra server đã trả lời, và để phần mật khẩu cho bạn tự lo.

Trình cài đặt chỉ cần `curl`, `tar` và `sha256sum`/`shasum` (trên Windows là PowerShell), không cần sudo hay quyền admin. Nó kiểm tra checksum của gói tải về, cài lệnh `termote` và không khởi động gì cả. `termote start` lưu các tùy chọn, tạo mật khẩu ở lần chạy đầu (chỉ in ra một lần, và chỉ khi chạy trong terminal; Termote chỉ giữ hash của nó, nên quên thì đặt mật khẩu mới bằng `termote restart --fresh`), đăng ký service rồi khởi động nó. Sau đó mở `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

Bạn cần cài sẵn một backend terminal. Theo thứ tự Termote ưu tiên, đó là: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 trở lên, chỉ chạy native), [Herdr](https://termote.ohnice.app/vi/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; trên Windows là psmux, `winget install psmux`) hoặc [Zellij](https://zellij.dev/documentation/installation) 0.45.0 trở lên (Linux, macOS). Trên Windows ARM, Herdr đứng đầu vì herdr-core chưa có bản cho máy này. `termote backend install hc` (hoặc `herdr`) hỏi bạn rồi cài backend đó cho riêng tài khoản của bạn; `termote backend list` cho biết máy đang có những backend nào. Lần `start` đầu tiên chọn herdr-core hoặc Herdr nếu một trong hai đang chạy, nếu không thì lấy backend đã cài đứng đầu thứ tự trên; khi máy có nhiều backend và lệnh chạy trong terminal, nó sẽ hỏi bạn. Muốn đổi về sau thì chạy `termote restart --mux <backend>`.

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
termote restart --fresh              # Forgot the password: set a new one, shown once
termote url --qr                     # The link to open, as a QR code for a phone
termote pair                         # A one-time code that signs a new device in
termote devices                      # List the paired devices (devices revoke <id>)
termote machine add <ssh alias>      # Reach another computer's Termote (Machines in the sidebar)
termote gate -- pnpm build           # Run a heavy command once the machine has room
termote skills install               # The orchestrator skill for Claude Code and Codex
termote update                       # Update to the latest release
termote uninstall                    # Remove the service, the command, the install and uploads
```

`update` chuyển sang phiên bản mới, khởi động lại service và quay về phiên bản cũ nếu bản mới không chạy lên được. `uninstall` giữ lại cấu hình (`~/.config/termote`) và log (`~/.local/state/termote`), đồng thời in ra cả hai đường dẫn; `uninstall --purge` xóa luôn cả hai.

## Cài đặt

### Cài một phiên bản cố định

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Nếu không đặt `TERMOTE_VERSION`, trình cài đặt lấy bản phát hành ổn định mới nhất (từ 1.0 trở lên) và để nguyên bản đã cài. Nếu đặt, phiên bản đó được cài cạnh bản hiện tại và trở thành bản đang dùng; cách này cũng sửa được một bản cài bị hỏng. Bản pre-release (`X.Y.Z-rc.N`) chỉ được cài khi bạn chỉ định đúng phiên bản đó theo cách này (hoặc bằng `termote update --version`), và chỉ khi nó đã được phát hành; xem [Hướng dẫn triển khai](docs/deployment-guide.md#pre-releases).

### Chế độ container

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` chạy image `ghcr.io/lamngockhuong/termote` cùng phiên bản với `termote` đã cài, bằng podman (ưu tiên) hoặc docker, trên port 7680, gắn `~/termote-workspace` vào `/workspace`. Lệnh nhận `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` và `--build` (chỉ trong bản checkout), lưu riêng, tách khỏi các tùy chọn của `start`. Tên đăng nhập dùng chung với server native, nhưng container có mật khẩu riêng (`--fresh` chỉ đổi mật khẩu của container). Docker tự khởi động lại container sau khi máy khởi động lại; Podman chạy rootless không có daemon nào làm điều đó, nên hãy chạy container dưới dạng Quadlet unit.

> **Lưu ý bảo mật**: Đừng mount thẳng `$HOME`, vì khi đó container truy cập được các thư mục nhạy cảm như `.ssh`, `.gnupg`. Hãy mount từng thư mục dự án cụ thể.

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

| Biến môi trường | Mô tả                                                                                   |
| --------------- | --------------------------------------------------------------------------------------- |
| `TERMOTE_USER`  | Tên đăng nhập basic auth (mặc định: `admin`)                                            |
| `TERMOTE_PASS`  | Mật khẩu basic auth (mặc định: tự sinh, lưu ở `/home/termote/.config/termote/password`) |
| `NO_AUTH`       | Đặt `true` để tắt xác thực                                                              |

### Ứng dụng desktop

Ứng dụng desktop (Windows, macOS, Linux) được tải riêng từ [trang tải](https://termote.ohnice.app/vi/download/) (mọi file và checksum nằm ở [trang phát hành](https://github.com/lamngockhuong/termote/releases)): trình cài đặt và `termote update` không bao giờ cài hay cập nhật nó. Ứng dụng cần server native trên cùng máy và kết nối tới server qua `termote desktop-link` chứ không qua mạng, nên bạn có thể tắt hẳn cổng web:

```bash
termote start --web=false                  # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --expires never   # A code for the app's sign-in page (it names the device after the computer)
```

Ứng dụng chưa được ký mã, nên lần đầu mở, macOS Gatekeeper và Windows SmartScreen sẽ cảnh báo: hãy đối chiếu file với `.sha256` của nó trước, rồi bấm `Open Anyway` trong `System Settings → Privacy & Security`, hoặc `More info` → `Run anyway`. Trên Windows, ứng dụng còn kết nối được tới Termote chạy trong một bản phân phối WSL (`Termote → Target → WSL: <distro>`). Chi tiết xem ở trang [Ứng dụng desktop](https://termote.ohnice.app/vi/installation/desktop/).

### Build từ mã nguồn

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` build PWA rồi nhúng vào `server/termote`; lệnh này cần Go, Node.js và pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) chỉ dùng để chạy bản checkout: nó build lại binary phát triển khi có mã nguồn mới hơn, rồi chạy binary đó với cùng các tham số. `termote update` từ chối chạy trong bản checkout; hãy dùng `git pull && make build`.

### Nâng cấp từ 0.x

Không có đường nâng cấp từ 0.x: bản 1.0 cài vào chỗ khác và không đọc cấu hình của 0.x. Hãy gỡ 0.x theo [tài liệu 0.x đã lưu trữ](https://termote.ohnice.app/vi/0.x/), rồi cài 1.0 bằng các lệnh ở trên.

## Chế độ triển khai

```mermaid
flowchart LR
    subgraph Container["Chế độ container"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (tự truyền luồng terminal)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Chế độ native"]
        direction TB
        N1["Hệ thống host"] --> N2["Termote :7680 (tự truyền luồng terminal)"] --> N3["tmux/psmux, Herdr, Zellij hoặc herdr-core + công cụ trên host"]
    end

    User["Người dùng"] --> Container & Native
```

| Chế độ    | Lệnh                   | Trường hợp sử dụng                      | Nền tảng              |
| --------- | ---------------------- | --------------------------------------- | --------------------- |
| Native    | `termote start`        | Truy cập công cụ trên host (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Môi trường tách biệt                    | macOS, Linux, Windows |

Server native chạy dưới dạng service cấp người dùng: systemd user unit trên Linux (một tiến trình chạy tách riêng ở nơi không có systemd cho người dùng, chẳng hạn WSL2 không bật systemd), launchd agent trên macOS, Scheduled Task chạy khi đăng nhập trên Windows.

### Tùy chọn của `start`

| Cờ                                | Mô tả                                                                                                                                                                                                                                                                  |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (mặc định: 7680, Windows: 7690)                                                                                                                                                                                                                                   |
| `--lan[=false]`                   | Lắng nghe trên mọi interface (mặc định: chỉ localhost)                                                                                                                                                                                                                 |
| `--tailscale <host[:port]>`       | Công bố qua Tailscale HTTPS (port mặc định 443)                                                                                                                                                                                                                        |
| `--no-tailscale`                  | Ngừng công bố qua Tailscale                                                                                                                                                                                                                                            |
| `--cloudflare <host>`             | Tên máy của một Cloudflare Tunnel do bạn chạy; cảnh báo khi phía trước nó không có Cloudflare Access                                                                                                                                                                   |
| `--no-cloudflare`                 | Bỏ tên máy Cloudflare đã lưu                                                                                                                                                                                                                                           |
| `--proxy-client-header <name>`    | Header mà proxy đặt địa chỉ của client vào (mặc định khi có `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                                                        |
| `--no-proxy-client-header`        | Ngừng đọc header đó                                                                                                                                                                                                                                                    |
| `--no-auth[=false]`               | Tắt xác thực basic auth                                                                                                                                                                                                                                                |
| `--mux <tmux\|herdr\|zellij\|hc>` | Backend terminal (mặc định: backend đã lưu; lần đầu là hc hoặc herdr nếu đang chạy, nếu không thì là backend đã cài đứng đầu theo thứ tự hc, herdr, tmux, zellij; với `--no-auth`, hc và herdr chỉ được chọn khi có cờ cho phép; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Cho phép thêm một giá trị header Host (lặp lại được; không có ký tự đại diện, xem ghi chú bảo mật)                                                                                                                                                                     |
| `--remove-host <name>`            | Bỏ một tên Host đã cho phép (lặp lại được)                                                                                                                                                                                                                             |
| `--allow-local-user <name>`       | Cho một người dùng hệ điều hành khác trên máy này kết nối, ví dụ một reverse proxy (lặp lại được; Linux, Windows)                                                                                                                                                      |
| `--remove-local-user <name>`      | Thôi cho người dùng đó kết nối (lặp lại được)                                                                                                                                                                                                                          |
| `--allow-path <dir>`              | Đưa một thư mục vào File, trong mục Place (lặp lại được)                                                                                                                                                                                                               |
| `--remove-path <dir>`             | Bỏ một thư mục đã cho phép (lặp lại được)                                                                                                                                                                                                                              |
| `--allow-herdr-no-auth`           | Bắt buộc khi dùng cùng `--mux herdr --no-auth`                                                                                                                                                                                                                         |
| `--allow-hc-no-auth`              | Bắt buộc khi dùng cùng `--mux hc --no-auth`                                                                                                                                                                                                                            |
| `--user <name>`                   | Tên đăng nhập (mặc định: `admin`; dùng chung với container)                                                                                                                                                                                                            |
| `--fresh`                         | Đặt mật khẩu mới                                                                                                                                                                                                                                                       |

### Với Tailscale HTTPS

Dùng `tailscale serve` để có HTTPS tự động (không cần tự quản lý chứng chỉ):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

Ánh xạ được áp dụng lại mỗi lần server khởi động. `stop`, `start --no-tailscale` và `uninstall` chỉ gỡ ánh xạ của riêng Termote.

## Hỗ trợ nền tảng

| Nền tảng | Container | Native | Trình cài đặt |
| -------- | --------- | ------ | ------------- |
| Linux    | ✓         | ✓      | `install.sh`  |
| macOS    | ✓         | ✓      | `install.sh`  |
| Windows  | ✓         | ✓      | `install.ps1` |

> **Hỗ trợ Windows**: Chế độ container yêu cầu Docker Desktop hoặc Podman Desktop; chế độ native yêu cầu một backend terminal: [herdr-core](https://herdr.dev/core/) (trừ máy ARM), [Herdr](https://herdr.dev/#install) hoặc [psmux](https://github.com/psmux/psmux) (bộ ghép kênh terminal tương thích tmux cho Windows), cài bằng `winget install psmux`.

## Sử dụng mobile

| Hành động              | Cử chỉ             |
| ---------------------- | ------------------ |
| Hủy/ngắt               | Vuốt trái (Ctrl+C) |
| Tự hoàn thành bằng Tab | Vuốt phải          |
| Cuộn xuống             | Vuốt lên           |
| Cuộn lên               | Vuốt xuống         |
| Dán                    | Nhấn giữ           |
| Cỡ chữ                 | Chụm vào/ra        |

Thanh công cụ ảo có: Tab, Esc, Ctrl, Shift, các phím mũi tên và những tổ hợp phím thường dùng, kể cả tổ hợp Ctrl+Shift (dán, sao chép). Chuyển giữa chế độ gọn và mở rộng để có thêm phím (Home, End, Delete, v.v.).

## Cấu trúc dự án

```
termote/
├── Makefile                # Build/test/run commands
├── Dockerfile              # Container image (Termote + tmux + herdr + zellij)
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
│   ├── gate_*.go           # termote gate: load, slots, the guard that runs a command, watcher, caches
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

## Phát triển

```bash
make build          # Build the PWA and embed it in server/termote
make test           # Run all tests
make health         # Check service health
make clean          # Stop containers
make build-desktop  # The desktop app (needs the system libraries in desktop/README.md)
make test-desktop   # Its tests (not part of make test, same libraries)

# E2E tests: a throwaway server with no saved config (its own HOME and XDG dirs), never your own;
# the specs need TERMOTE_PASS (or TERMOTE_NO_AUTH=true): Termote keeps only a hash of a saved password
TERMOTE_PASS=<pw> ./server/termote-dev serve &          # or TERMOTE_NO_AUTH=true
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e       # Run Playwright tests
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e:ui    # Run with UI debugger
```

**Kiểm thử thủ công:** xem [Danh sách tự kiểm tra](docs/vi/self-test-checklist.md)

## Xử lý sự cố

### Phiên không được giữ lại

- Kiểm tra tmux: `tmux ls`
- Termote gắn vào phiên bằng `tmux new-session -A` (có phiên thì gắn vào, chưa có thì tạo mới)

### Lỗi WebSocket

- Xem log của Termote: `termote container logs` (container) hoặc `termote logs server` (native)
- WebSocket của terminal là `/api/mux/stream`, do chính Termote phục vụ — không có tiến trình terminal riêng nào cần kiểm tra

### Vấn đề bàn phím mobile

- Đảm bảo có viewport meta tag
- Kiểm tra trên thiết bị thật, không dùng trình giả lập

### Chế độ native: server không khởi động

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Ghi chú bảo mật

- **Mặc định chỉ localhost** - không mở ra LAN trừ khi dùng `--lan`
- **Basic auth bật sẵn** - dùng `--no-auth` để tắt khi phát triển trên máy mình; mật khẩu được tạo ở lần `termote start` đầu tiên, và Termote chỉ lưu hash argon2id của mật khẩu đó
- **Danh sách Host được phép**: request có header `Host` lạ bị từ chối (chống tấn công DNS rebinding); thêm các tên tin cậy bằng `--allow-host`, không có ký tự đại diện nào để tắt lớp kiểm tra này
- **Chặn Origin/CSRF**: các request thay đổi trạng thái tới `/api/mux/*` và WebSocket `/api/mux/stream` từ chối request có `Sec-Fetch-Site`/`Origin` đến từ site khác, đồng thời yêu cầu stream token cùng origin và chỉ dùng một lần
- **Có sẵn chống dò mật khẩu** - giới hạn số lần thử (5 lần sai/phút mỗi IP, 20/phút mỗi dải IPv6 /64)
- **Backend Herdr**: để lộ mọi workspace Herdr trên máy host, nên `--mux herdr --no-auth` bị từ chối nếu không kèm `--allow-herdr-no-auth`
- **Backend Zellij**: để lộ mọi phiên Zellij đang chạy của người dùng, giống tmux (không có thêm chốt chặn cho `--no-auth`); phím và tin nhắn Chat chỉ đến pane qua terminal của một client Zellij do Termote mở, không bao giờ qua tham số tiến trình mà người dùng cục bộ khác đọc được
- **Backend herdr-core**: herdr-core không có đăng nhập riêng, nên `--mux hc --no-auth` bị từ chối nếu không kèm `--allow-hc-no-auth`, còn `container up --mux hc` luôn bị từ chối
- **File service không chứa bí mật**: systemd unit, launchd agent và Scheduled Task không bao giờ chứa mật khẩu
- Dùng HTTPS (Tailscale) khi chạy production
- Chỉ dùng trong mạng tin cậy hoặc qua VPN
- Thiết bị đã đăng nhập hoặc đã ghép cặp làm được gì, và phải làm gì khi mất một thiết bị: [Mô hình bảo mật](docs/security-model.md)

## Dự Án Khác

| Dự án                                          | Mô tả                                                                                                                                                                           |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | Bộ skill cho Claude Code, Cursor và Codex, hỗ trợ cả nhóm dự án từ lúc nhận yêu cầu đến khi phát hành                                                                           |
| [GitHub Flex](https://github-flex.ohnice.app/) | Tiện ích cho Chrome và Firefox, bổ sung vào giao diện GitHub các tính năng giúp bạn làm việc hiệu quả hơn                                                                       |
| [TabRest](https://tabrest.ohnice.app/)         | Tiện ích Chrome tự tạm ngưng các tab không dùng đến để giải phóng bộ nhớ                                                                                                        |
| [Specpin](https://specpin.ohnice.app/)         | Ghim đặc tả nghiệp vụ lên từng phần tử của giao diện web đang chạy; đặc tả luôn được cập nhật và quản lý phiên bản bằng Git (tiện ích trình duyệt + một tiến trình Go chạy kèm) |

## Giấy phép

MIT
