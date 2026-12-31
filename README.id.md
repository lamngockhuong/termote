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

Kendalikan alat CLI (Claude Code, Codex, OpenCode, terminal apa pun) dari jarak jauh melalui mobile/desktop via PWA.

> [!NOTE]
> Termote 1.0 tidak meng-upgrade instalasi 0.x. Hapus instalasi 0.x sesuai
> [dokumentasi 0.x yang diarsipkan](https://termote.ohnice.app/0.x/), lalu pasang 1.0 dengan
> perintah di [Mulai Cepat](#mulai-cepat).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Tonton Termote dalam semenit (video)" width="720" /></a>
</p>

## Fitur

- **Pergantian session**: Banyak tmux sessions dengan buat/edit/hapus
- **Tab session**: Bilah tab horizontal untuk berpindah jendela dengan cepat
- **Backend Herdr** (native atau di dalam container): kendalikan workspace Herdr sebagai pengganti tmux, dengan lencana status coding agent di setiap pane — lihat [Instalasi Native](https://termote.ohnice.app/installation/native/)
- **Tampilan Chat**: baca dan balas pane yang menjalankan Claude Code, Codex (dijalankan dengan `--no-daemon`) atau OpenCode 2 sebagai obrolan, dengan saran slash command, jawaban dialog, kutipan teks dari chat ke dalam balasan, dan subagent yang sedang berjalan, dengan percakapan tiap subagent cukup sekali ketuk — lihat [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **Riwayat session**: tampilkan daftar session Claude Code, Codex, dan OpenCode yang pernah berjalan di folder sebuah pane, baca salah satunya, lanjutkan di tab baru, atau fork session yang sedang berjalan — lihat [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Token dan biaya**: token dan perkiraan biaya setiap session agent, dengan total harian — lihat [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **File yang diubah session**: file yang diedit oleh session agent, tercantum di Changes dan di riwayat session, masing-masing membuka diff-nya — lihat [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Tampilan Files dan Changes**: jelajahi direktori pane dan perubahan git-nya, dengan pratinjau Markdown, di semua backend termasuk psmux di Windows — lihat [Files and Changes](https://termote.ohnice.app/usage/files/)
- **Antrean pesan dan tautan file di Chat**: antrekan pesan saat agent masih bekerja; ketuk path file yang ditulis agent untuk membukanya di Files, tepat di barisnya
- **Review dan staging**: beri komentar pada baris di Changes dan Files lalu kirim review ke agent; stage, unstage, atau buang perubahan per file atau per hunk
- **Pratinjau dan pengeditan di Files**: PDF, .xlsx, dan .docx hanya-baca; buka dan simpan file Shift-JIS, EUC-JP, dan UTF-16; edit Markdown di samping pratinjau langsung
- **Buka di Windows** (WSL): salin path Windows sebuah file, atau buka file atau folder dengan program Windows-nya, saat server berjalan di WSL
- **Places**: tawarkan folder di luar pane di Files dengan `termote start --allow-path <dir>` — lihat [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks**: jalankan script `package.json` dan target Makefile milik pane, kirim run yang gagal ke agent — lihat [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktree**: buka git worktree sebagai grup tersendiri, dari branch baru atau yang sudah ada (Herdr, tmux, Zellij, herdr-core, psmux) — lihat [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Jendela terpisah** (desktop): buka file, diff, tab, pane, atau ringkasan di jendelanya sendiri
- **Lampiran gambar**: kirim gambar dari ponsel ke terminal atau ke pesan di tampilan Chat, agar agent dapat membacanya lewat path; gambar yang ditempel ke Claude Code, Codex, atau OpenCode dapat dibuka lagi dari tampilan Chat
- **Backend Zellij** (Linux, macOS, atau di dalam container): kendalikan sesi, tab, dan pane Zellij Anda alih-alih tmux (Zellij 0.45.0 atau lebih baru), dipilih dengan `--mux zellij` — lihat [Instalasi Native](https://termote.ohnice.app/installation/native/)
- **Backend herdr-core** (native, semua OS): tampilkan space, tab, dan pane yang ditampilkan aplikasi herdr, sebagai satu klien lagi dari herdr-core (`hc` 0.1.16 atau lebih baru), dipilih dengan `--mux hc` — lihat [Backend herdr-core](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines**: pantau dan kendalikan agent di komputer Anda yang lain dari satu Termote, lewat SSH dengan kunci yang hanya bisa menjangkau Termote di sana (`termote machine add <alias>`) — lihat [Machines](https://termote.ohnice.app/usage/machines/)
- **Orkestrator**: satu sesi Claude Code atau Codex yang mengoordinasikan agent di pane Anda yang lain: statusnya, tugas untuk salah satunya, jawabannya, dialognya, agent baru di worktree sendiri (`termote agents`) — lihat [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Skill-nya ikut bersama Termote (`termote skills install`) atau sebagai plugin dari [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` di Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` di Codex); pasang salah satu saja
- **Plan dan job**: pekerjaan yang dibagikan orkestrator, sebagai job dengan prioritas, job yang ditunggunya, dan workspace, beserta pull request dan cek CI-nya (yang gagal dikirim balik ke agent), serta penyelesaian yang menutup tab dan menghapus worktree setelah Anda setuju (`termote agents job ...`) — lihat [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Pertanyaan untuk Anda**: orkestrator mencatat apa yang ditanyakannya kepada Anda (`termote agents ask add`); jawab atau abaikan tiap pertanyaan dari tab **Plan** atau chat orkestrator yang bertanya, di Termote ini atau di Termote sebuah mesin; job yang agent-nya menunggu di dialog muncul di **Waiting for you** — lihat [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Otomatisasi**: Termote menjalankan sendiri job yang sudah Anda setujui, satu per satu selama sumber daya mesin masih cukup, dan membuat job dari jadwal cron serta dari pull request yang dibuka ke repositori Anda (Settings → Automation, nonaktif secara default) — lihat [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Peringatan ke layanan lain**: server juga mengirim peringatannya ke ntfy, Slack, Discord, Telegram, atau JSON ke URL mana pun, walau aplikasi ditutup — lihat [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Plugin Herdr**: buka pane Herdr yang sedang aktif di Termote, tampilkan link-nya sebagai kode QR untuk ponsel, mulai atau hentikan server, tanpa meninggalkan Herdr — lihat [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Ramah mobile**: Toolbar keyboard virtual (Tab/Ctrl/Shift/panah, dapat diperluas)
- **Dukungan gestur**: Geser untuk Ctrl+C, Tab, menggulir
- **Riwayat perintah**: Panggil ulang perintah yang pernah dikirim dengan pencarian
- **Aksi cepat**: Tombol ⋯ yang tersemat di ujung toolbar mobile menampilkan baris Actions berisi operasi umum (clear, cancel, exit)
- **Gaya antarmuka**: Neutral, Terminal, atau Native, dipilih di Pengaturan, terpisah dari tema terang/gelap, dengan warna aksen yang sama untuk semua gaya
- **Bahasa antarmuka**: Inggris atau Vietnam, dipilih di Pengaturan; Auto mengikuti browser
- **Pengaturan yang bisa dibawa**: ekspor pengaturan browser ini ke file lalu impor di browser lain, atau tinjau pengaturan yang diusulkan coding agent dengan `termote settings propose` — lihat [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **Terminal GPU**: terminal digambar dengan WebGL2 jika perangkat memiliki GPU, sehingga output yang besar tetap lancar
- **Indikator koneksi**: Status server real-time, deteksi otomatis koneksi terputus
- **Pemeriksa pembaruan**: Notifikasi otomatis versi baru dari GitHub releases
- **PWA**: Dapat dipasang di homescreen, tersedia offline
- **Session persisten**: tmux menjaga session tetap hidup
- **Sidebar dapat dilipat**: UI desktop dengan sidebar session yang bisa ditampilkan/disembunyikan
- **Aplikasi desktop** (Windows, macOS, Linux; belum ditandatangani): Termote di jendelanya sendiri tanpa port web (`termote start --web=false`), dengan notifikasi native, dan di Windows Termote di dalam WSL sebagai target — lihat [Aplikasi desktop](https://termote.ohnice.app/installation/desktop/)
- **Mode layar penuh**: Pengalaman terminal secara layar penuh
- **Berjalan sebagai service**: `termote start` mendaftarkan service pengguna (systemd, launchd, Scheduled Task) yang berjalan saat login
- **Penyimpanan konfigurasi**: `termote start` menyimpan opsinya, dan dari password hanya menyimpan hash argon2id-nya

## Tangkapan Layar

**[Coba demonya](https://termote.ohnice.app/demo/)**: aplikasi sungguhan di browser Anda, di ponsel atau desktop, dengan data palsu dan tanpa instalasi.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat, dan Changes di ponsel" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Riwayat sesi, OpenCode, dan Machines di ponsel" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="Aplikasi desktop di Windows: Chat di jendelanya sendiri" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Plan: pertanyaan yang menunggu Anda, jadwal yang terlewat, dan job menurut statusnya" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Gaya antarmuka Neutral, Terminal, dan Native, terang dan gelap" width="720" />
</p>

## Arsitektur

```mermaid
flowchart TB
    subgraph Client["Client (Mobile/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Kontrol Gestur"]
        Keyboard["Keyboard Virtual"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Static Files"]
        Stream["WebSocket terminal /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Daftar host yang diizinkan + penjaga Origin/CSRF"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Backend Mux (tmux/psmux, Herdr, Zellij atau herdr-core)"]
        Mux["Antarmuka Mux"]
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

Termote mengalirkan terminal sendiri (PTY di Unix, ConPTY di Windows) ke xterm.js di PWA; tidak ada lagi proses terminal terpisah yang perlu di-proxy. Model lengkap penjagaan request ada di [`docs/system-architecture.md`](docs/system-architecture.md).

## Mulai Cepat

> 📖 **Baru mengenal Termote?** Lihat [Panduan Memulai](docs/getting-started.md) untuk panduan lengkap beserta contoh.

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

Instalasi Homebrew diperbarui lewat brew, bukan `termote update`: `brew upgrade termote && termote restart`. Hapus dengan `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Dengan coding agent:** tempel prompt dari [Install with an agent](https://termote.ohnice.app/installation/agent/) ke Claude Code, Codex, atau agent lain. Agent mengikuti [`agents.md`](https://termote.ohnice.app/agents.md), memeriksa bahwa server menjawab, dan membiarkan Anda melihat kata sandinya sendiri.

Installer hanya membutuhkan `curl`, `tar` dan `sha256sum`/`shasum` (PowerShell di Windows), tanpa sudo atau hak admin. Installer memverifikasi checksum arsip, memasang perintah `termote`, dan tidak menjalankan apa pun. `termote start` menyimpan opsi, membuat password saat pertama kali (ditampilkan sekali, dan hanya di terminal; Termote hanya menyimpan hash-nya, jadi jika lupa, `termote restart --fresh` membuat yang baru), mendaftarkan service lalu menjalankannya. Buka `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

Backend terminal harus sudah terpasang lebih dulu, menurut urutan yang diutamakan Termote: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 atau lebih baru, hanya native), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; di Windows psmux, `winget install psmux`), atau [Zellij](https://zellij.dev/documentation/installation) 0.45.0 atau lebih baru (Linux, macOS). Di Windows ARM, Herdr yang pertama karena herdr-core tidak tersedia di sana. `start` yang pertama memakai herdr-core atau Herdr yang sudah berjalan, jika tidak ada maka yang pertama terpasang, dan bertanya jika ada beberapa dan dijalankan di terminal; ubah nanti dengan `termote restart --mux <backend>`.

### Opsi umum

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Opsi disimpan: flag yang tidak diberikan tetap memakai nilai tersimpannya, dan opsi boolean dimatikan dengan `=false` (`termote start --lan=false`). Flag-nya sama di semua OS, termasuk PowerShell.

### Perintah sehari-hari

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
termote skills install               # The orchestrator skill for Claude Code and Codex
termote update                       # Update to the latest release
termote uninstall                    # Remove the service, the command, the install and uploads
```

`update` beralih ke versi baru, me-restart service, dan kembali ke versi sebelumnya jika versi baru tidak berjalan. `uninstall` tetap menyimpan konfigurasi (`~/.config/termote`) dan log (`~/.local/state/termote`) serta menampilkan kedua path tersebut; `uninstall --purge` juga menghapus keduanya.

## Instalasi

### Menetapkan versi

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Tanpa `TERMOTE_VERSION`, installer mengambil rilis stabil terbaru (1.0 atau lebih baru) dan tidak mengubah instalasi yang sudah ada. Dengan variabel itu, versi tersebut dipasang di samping versi saat ini dan menjadi versi aktif, sekaligus cara untuk memperbaiki instalasi yang rusak. Pre-release (`X.Y.Z-rc.N`) hanya dipasang bila disebut dengan cara ini (atau dengan `termote update --version`), dan hanya setelah diterbitkan; lihat [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Mode Container

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` menjalankan `ghcr.io/lamngockhuong/termote` pada versi `termote` yang terpasang, dengan podman (diutamakan) atau docker, di port 7680 dengan `~/termote-workspace` di-mount ke `/workspace`. Perintah ini menerima `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` dan `--build` (hanya di checkout), yang disimpan terpisah dari opsi `start`; username dan password-nya sama dengan server native. Docker menjalankan ulang container setelah reboot; Podman rootless tidak punya daemon untuk itu, jadi jalankan sebagai unit Quadlet.

> **Catatan keamanan**: Hindari mount `$HOME` secara langsung — direktori sensitif seperti `.ssh`, `.gnupg` akan dapat diakses di dalam container. Mount direktori proyek tertentu saja.

### Docker tanpa CLI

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

| Variabel Lingkungan | Deskripsi                                                                                            |
| ------------------- | ---------------------------------------------------------------------------------------------------- |
| `TERMOTE_USER`      | Username basic auth (default: `admin`)                                                               |
| `TERMOTE_PASS`      | Password basic auth (default: dibuat otomatis, disimpan di `/home/termote/.config/termote/password`) |
| `NO_AUTH`           | Isi dengan `true` untuk menonaktifkan autentikasi                                                    |

### Aplikasi desktop

Aplikasi desktop (Windows, macOS, Linux) diunduh terpisah dari [halaman unduhan](https://termote.ohnice.app/download/) (semua file dan checksum-nya ada di [halaman rilis](https://github.com/lamngockhuong/termote/releases)): installer dan `termote update` tidak pernah memasang atau memperbaruinya. Aplikasi ini membutuhkan server native di komputer yang sama dan menjangkaunya lewat `termote desktop-link`, bukan lewat jaringan, sehingga port web bisa tetap mati:

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Aplikasi ini belum ditandatangani, jadi macOS Gatekeeper dan Windows SmartScreen memberi peringatan saat pertama kali dibuka: periksa dulu file dengan `.sha256`-nya, lalu klik `Open Anyway` di `System Settings → Privacy & Security`, atau `More info` → `Run anyway`. Di Windows, aplikasi ini juga bisa menjangkau Termote di dalam distro WSL (`Termote → Target → WSL: <distro>`). Detailnya di [Aplikasi desktop](https://termote.ohnice.app/installation/desktop/).

### Build dari source

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` mem-build PWA dan menyematkannya ke `server/termote`; dibutuhkan Go, Node.js dan pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) hanya menjalankan checkout: skrip ini mem-build ulang binary pengembangan jika ada source yang lebih baru, lalu menjalankannya dengan argumen yang sama. `termote update` menolak berjalan di dalam checkout; gunakan `git pull && make build`.

### Upgrade dari 0.x

Tidak ada upgrade dari 0.x: 1.0 terpasang di lokasi baru dan tidak membaca konfigurasi 0.x. Hapus instalasi 0.x sesuai [dokumentasi 0.x yang diarsipkan](https://termote.ohnice.app/0.x/), lalu pasang 1.0 dengan perintah di atas.

## Mode Deployment

```mermaid
flowchart LR
    subgraph Container["Mode Container"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (mengalirkan terminal sendiri)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Mode Native"]
        direction TB
        N1["Sistem Host"] --> N2["Termote :7680 (mengalirkan terminal sendiri)"] --> N3["tmux/psmux, Herdr, Zellij atau herdr-core + Alat Host"]
    end

    User["Pengguna"] --> Container & Native
```

| Mode      | Perintah               | Kasus Penggunaan             | Platform              |
| --------- | ---------------------- | ---------------------------- | --------------------- |
| Native    | `termote start`        | Akses alat host (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Lingkungan terisolasi        | macOS, Linux, Windows |

Server native berjalan sebagai service pengguna: unit systemd user di Linux (proses terpisah jika tidak ada systemd user, misalnya WSL2 tanpa systemd), agent launchd di macOS, dan Scheduled Task saat logon di Windows.

### Opsi `start`

| Flag                              | Deskripsi                                                                                                                                                                                                                                                            |
| --------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (default: 7680, Windows: 7690)                                                                                                                                                                                                                                  |
| `--lan[=false]`                   | Mendengarkan di semua interface (default: hanya localhost)                                                                                                                                                                                                           |
| `--tailscale <host[:port]>`       | Publikasikan melalui Tailscale HTTPS (port default 443)                                                                                                                                                                                                              |
| `--no-tailscale`                  | Berhenti memublikasikan melalui Tailscale                                                                                                                                                                                                                            |
| `--cloudflare <host>`             | Hostname Cloudflare Tunnel yang Anda jalankan; memberi peringatan bila Cloudflare Access tidak berada di depannya                                                                                                                                                    |
| `--no-cloudflare`                 | Lupakan hostname Cloudflare                                                                                                                                                                                                                                          |
| `--proxy-client-header <name>`    | Header yang diisi proxy dengan alamat klien (default dengan `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                                                      |
| `--no-proxy-client-header`        | Berhenti membacanya                                                                                                                                                                                                                                                  |
| `--no-auth[=false]`               | Nonaktifkan basic authentication                                                                                                                                                                                                                                     |
| `--mux <tmux\|herdr\|zellij\|hc>` | Backend terminal (default: yang tersimpan; pertama kali, hc atau herdr yang sedang berjalan, jika tidak ada yang pertama terpasang dari hc, herdr, tmux, zellij; dengan `--no-auth`, hc dan herdr hanya dengan flag allow-nya; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Izinkan nilai header Host tambahan (dapat diulang; tanpa wildcard, lihat catatan keamanan)                                                                                                                                                                           |
| `--remove-host <name>`            | Hapus nama Host yang diizinkan (dapat diulang)                                                                                                                                                                                                                       |
| `--allow-local-user <name>`       | Izinkan pengguna OS lain di mesin ini terhubung, mis. reverse proxy (dapat diulang; Linux, Windows)                                                                                                                                                                  |
| `--remove-local-user <name>`      | Berhenti mengizinkan pengguna itu terhubung (dapat diulang)                                                                                                                                                                                                          |
| `--allow-path <dir>`              | Tawarkan folder di Files, di bawah Places (dapat diulang)                                                                                                                                                                                                            |
| `--remove-path <dir>`             | Hapus folder yang diizinkan (dapat diulang)                                                                                                                                                                                                                          |
| `--allow-herdr-no-auth`           | Wajib bersama `--mux herdr --no-auth`                                                                                                                                                                                                                                |
| `--allow-hc-no-auth`              | Wajib bersama `--mux hc --no-auth`                                                                                                                                                                                                                                   |
| `--user <name>`                   | Username login (default: `admin`; sama dengan container)                                                                                                                                                                                                             |
| `--fresh`                         | Buat password baru                                                                                                                                                                                                                                                   |

### Dengan Tailscale HTTPS

Menggunakan `tailscale serve` untuk HTTPS otomatis (tanpa mengelola sertifikat secara manual):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

Pemetaan diterapkan setiap kali server dijalankan. `stop`, `start --no-tailscale` dan `uninstall` hanya menghapus pemetaan milik Termote sendiri.

## Dukungan Platform

| Platform | Container | Native | Installer     |
| -------- | --------- | ------ | ------------- |
| Linux    | ✓         | ✓      | `install.sh`  |
| macOS    | ✓         | ✓      | `install.sh`  |
| Windows  | ✓         | ✓      | `install.ps1` |

> **Dukungan Windows**: Mode container membutuhkan Docker Desktop atau Podman Desktop; mode native membutuhkan backend terminal: [herdr-core](https://herdr.dev/core/) (tidak untuk ARM), [Herdr](https://herdr.dev/#install), atau [psmux](https://github.com/psmux/psmux) (terminal multiplexer yang kompatibel dengan tmux untuk Windows), dipasang dengan `winget install psmux`.

## Penggunaan Mobile

| Aksi            | Gestur              |
| --------------- | ------------------- |
| Batal/interupsi | Geser kiri (Ctrl+C) |
| Tab completion  | Geser kanan         |
| Gulir ke bawah  | Geser ke atas       |
| Gulir ke atas   | Geser ke bawah      |
| Tempel          | Tekan lama          |
| Ukuran font     | Cubit masuk/keluar  |

Toolbar virtual menyediakan: Tab, Esc, Ctrl, Shift, tombol panah, dan kombinasi tombol umum. Mendukung kombinasi Ctrl+Shift (tempel, salin). Beralih antara mode minimal dan diperluas untuk tombol tambahan (Home, End, Delete, dll.).

## Struktur Proyek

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

## Pengembangan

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

**Pengujian Manual:** Lihat [Self-Test Checklist](docs/self-test-checklist.md)

## Pemecahan Masalah

### Session tidak tersimpan

- Periksa tmux: `tmux ls`
- Termote melakukan attach dengan `tmux new-session -A` (attach-or-create)

### Error WebSocket

- Periksa log Termote: `termote container logs` (container) atau `termote logs server` (native)
- WebSocket terminal adalah `/api/mux/stream`, dilayani langsung oleh Termote — tidak ada proses terminal terpisah yang perlu diperiksa

### Masalah keyboard mobile

- Pastikan meta tag viewport tersedia
- Uji di perangkat nyata, bukan emulator

### Mode native: server tidak berjalan

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Catatan Keamanan

- **Default: hanya localhost** - tidak diekspos ke LAN kecuali flag `--lan` digunakan
- **Basic auth aktif secara default** - gunakan `--no-auth` untuk menonaktifkannya saat pengembangan lokal; password dibuat oleh `termote start` yang pertama dan hanya hash argon2id-nya yang disimpan
- **Allowlist Host**: request dengan header `Host` yang tidak dikenal ditolak (perlindungan DNS rebinding); tambahkan nama tepercaya dengan `--allow-host`, tidak ada wildcard untuk mematikan pemeriksaan ini
- **Guard Origin/CSRF**: request `/api/mux/*` yang mengubah state dan WebSocket `/api/mux/stream` menolak `Sec-Fetch-Site`/`Origin` lintas situs dan mewajibkan stream token sekali pakai dari origin yang sama
- **Perlindungan brute-force bawaan** - pembatasan laju (5 percobaan gagal/menit per IP, 20/menit per IPv6 /64)
- **Backend Herdr**: mengekspos setiap workspace Herdr di host, sehingga `--mux herdr --no-auth` ditolak kecuali `--allow-herdr-no-auth` juga diberikan
- **Backend Zellij**: mengekspos setiap sesi Zellij pengguna yang sedang berjalan, seperti tmux (tanpa penjagaan `--no-auth` tambahan); tombol dan pesan Chat sampai ke pane hanya lewat terminal klien Zellij milik Termote, tidak pernah lewat argumen proses yang bisa dibaca pengguna lokal lain
- **Backend herdr-core**: herdr-core tidak punya login sendiri, sehingga `--mux hc --no-auth` ditolak kecuali `--allow-hc-no-auth` juga diberikan, dan `container up --mux hc` ditolak
- **File service tidak menyimpan rahasia**: unit systemd, agent launchd, dan Scheduled Task tidak pernah berisi password
- Gunakan HTTPS (Tailscale) untuk produksi
- Batasi ke jaringan tepercaya/VPN
- Apa yang bisa dilakukan perangkat yang masuk atau dipasangkan, dan apa yang harus dilakukan jika perangkat hilang: [Model keamanan](docs/security-model.md)

## Proyek Lainnya

| Proyek                                         | Deskripsi                                                                                                                                    |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | Skill untuk Claude Code, Cursor, dan Codex yang mendampingi pekerjaan tim proyek dari permintaan hingga rilis                                |
| [GitHub Flex](https://github-flex.ohnice.app/) | Ekstensi lintas browser (Chrome & Firefox) yang meningkatkan antarmuka GitHub dengan fitur produktivitas                                     |
| [TabRest](https://tabrest.ohnice.app/)         | Ekstensi Chrome yang secara otomatis melepaskan tab tidak aktif untuk membebaskan memori                                                     |
| [Specpin](https://specpin.ohnice.app/)         | Menyematkan spesifikasi bisnis hidup yang diversikan dengan Git ke elemen antarmuka web yang sedang berjalan (ekstensi browser + Go sidecar) |

## Lisensi

MIT
