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

모바일/데스크톱에서 PWA를 통해 CLI 도구(Claude Code, Codex, OpenCode, 모든 터미널)를 원격 제어.

> [!NOTE]
> Termote 1.0은 0.x 설치를 업그레이드하지 않습니다. [보관된 0.x 문서](https://termote.ohnice.app/0.x/)에 따라 0.x를 제거한 다음, [빠른 시작](#빠른-시작)의 명령으로 1.0을 설치하세요.

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="1분 만에 보는 Termote (동영상)" width="720" /></a>
</p>

## 기능

- **세션 전환**: 생성/편집/삭제가 가능한 여러 tmux 세션
- **세션 탭**: 빠른 창 전환을 위한 가로 탭 바
- **Herdr 백엔드** (네이티브 또는 컨테이너 안): tmux 대신 Herdr 워크스페이스를 제어하고, 패널마다 코딩 에이전트 상태 배지를 표시 — [네이티브 설치](https://termote.ohnice.app/installation/native/) 참고
- **Chat 뷰**: Claude Code, Codex(`--no-daemon`으로 시작) 또는 OpenCode 2를 실행 중인 pane을 채팅처럼 읽고 답할 수 있으며, 슬래시 명령 제안, 대화상자 응답, 채팅에서 선택한 글을 답장에 인용, 실행 중인 서브에이전트 표시를 지원하며 서브에이전트를 탭하면 그 대화를 읽을 수 있음 — [Agent Chat](https://termote.ohnice.app/usage/agent-chat/) 참고
- **세션 기록**: pane의 폴더에서 실행된 Claude Code, Codex, OpenCode 세션을 나열하고, 세션을 읽거나 새 탭에서 재개하거나 실행 중인 세션을 포크 — [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session) 참고
- **토큰과 비용**: 에이전트 세션별 토큰 수와 예상 비용, 일별 합계 — [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost) 참고
- **세션이 변경한 파일**: 에이전트 세션이 편집한 파일을 Changes와 세션 기록에 나열하고, 각 파일에서 diff를 엶 — [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed) 참고
- **Files 및 Changes 뷰**: pane의 디렉터리와 git 변경 사항을 탐색하고 Markdown을 미리보기. Windows의 psmux를 포함한 모든 백엔드에서 동작 — [Files and Changes](https://termote.ohnice.app/usage/files/) 참고
- **Chat 메시지 대기열과 파일 링크**: 에이전트가 작업하는 동안 메시지를 대기열에 넣고, 에이전트가 쓴 파일 경로를 탭하면 Files에서 해당 줄로 파일을 엶
- **리뷰와 스테이징**: Changes와 Files에서 줄에 댓글을 달고 리뷰를 에이전트에게 보냄. 변경 사항을 파일 또는 hunk 단위로 stage, unstage, 폐기
- **Files의 미리보기와 편집**: PDF, .xlsx, .docx를 읽기 전용으로 미리보기. Shift-JIS, EUC-JP, UTF-16 파일 열기와 저장. 실시간 미리보기 옆에서 Markdown 편집
- **Windows에서 열기** (WSL): 서버가 WSL에서 실행될 때 파일의 Windows 경로를 복사하거나, 파일이나 폴더를 해당 Windows 프로그램으로 엶
- **Places**: `termote start --allow-path <dir>`로 pane 밖의 폴더를 Files에 표시 — [Places](https://termote.ohnice.app/usage/files/#places) 참고
- **Tasks**: pane의 `package.json` 스크립트와 Makefile 타깃을 실행하고, 실패한 실행을 에이전트에게 보냄 — [Tasks](https://termote.ohnice.app/usage/tasks/) 참고
- **Worktrees**: git worktree를 새 브랜치나 기존 브랜치에서 별도의 그룹으로 열기 (Herdr, tmux, Zellij, herdr-core, psmux) — [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees) 참고
- **별도 창** (데스크톱): 파일, diff, 탭, pane 또는 개요를 별도 창에서 열기
- **이미지 첨부**: 휴대폰의 이미지를 터미널이나 Chat 뷰 메시지로 보내 에이전트가 경로로 읽을 수 있게 함. Claude Code, Codex, OpenCode에 붙여 넣은 이미지는 Chat 뷰에서 다시 열 수 있음
- **Zellij 백엔드** (Linux, macOS 또는 컨테이너 안): tmux 대신 Zellij 세션, 탭, 패널을 제어 (Zellij 0.45.0 이상), `--mux zellij`로 선택 — [네이티브 설치](https://termote.ohnice.app/installation/native/) 참고
- **herdr-core 백엔드** (네이티브, 모든 OS): herdr-core의 클라이언트 하나로서 herdr 앱이 보여 주는 스페이스, 탭, 패널을 그대로 표시 (`hc` 0.1.16 이상), `--mux hc`로 선택 — [herdr-core 백엔드](https://termote.ohnice.app/installation/native/#herdr-core-backend) 참고
- **Machines**: 다른 컴퓨터의 에이전트를 하나의 Termote에서 SSH로 지켜보고 제어. 사용하는 키는 그 컴퓨터의 Termote에만 닿을 수 있음 (`termote machine add <alias>`) — [Machines](https://termote.ohnice.app/usage/machines/) 참고
- **오케스트레이터**: 하나의 Claude Code 또는 Codex 세션이 다른 pane의 에이전트를 조율합니다. 상태 확인, 작업 지시, 답변과 대화상자 처리, 전용 worktree에서 새 에이전트 시작(`termote agents`) — [Orchestrator](https://termote.ohnice.app/usage/orchestrator/) 참고. 스킬은 Termote에 포함되어 있거나(`termote skills install`) [termote-plugins](https://github.com/lamngockhuong/termote-plugins)에서 플러그인으로 설치할 수 있습니다(Claude Code에서는 `/plugin marketplace add lamngockhuong/termote-plugins`, Codex에서는 `codex plugin marketplace add lamngockhuong/termote-plugins`). 둘 중 하나만 설치하세요
- **Plan과 작업**: 오케스트레이터가 나눠 준 일을 우선순위, 기다리는 작업, 워크스페이스가 있는 작업으로 보여 주고, 풀 리퀘스트와 CI 검사(실패한 검사는 에이전트에게 다시 보냄), 승인 후 탭을 닫고 worktree를 지우는 마무리까지 다룹니다(`termote agents job ...`) — [Orchestrator](https://termote.ohnice.app/usage/orchestrator/) 참고
- **나에게 온 질문**: 오케스트레이터는 묻는 질문을 기록합니다(`termote agents ask add`). **Plan** 탭이나 질문한 오케스트레이터의 채팅에서, 이 Termote든 Machines의 다른 컴퓨터든 하나씩 답하거나 무시할 수 있습니다. 에이전트가 대화상자에서 멈춘 작업은 **Waiting for you**에 표시됩니다 — [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you) 참고
- **자동화**: 승인한 작업을 Termote가 직접 시작합니다. 머신에 여유가 있을 때 하나씩 실행하며, cron 일정이나 저장소에 새로 열린 풀 리퀘스트로 작업을 만듭니다(Settings → Automation, 기본값 꺼짐) — [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own) 참고
- **외부 알림**: 서버가 알림을 ntfy, Slack, Discord, Telegram이나 임의의 URL(JSON 형식)로도 보냅니다. 서버가 직접 보내므로 앱을 닫아도 전달됩니다 — [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to) 참고
- **Herdr 플러그인**: Herdr를 벗어나지 않고 포커스된 Herdr pane을 Termote에서 열고, 링크를 휴대폰용 QR 코드로 표시하고, 서버를 시작하거나 중지 — [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/) 참고
- **모바일 친화적**: 가상 키보드 툴바 (Tab/Ctrl/Shift/방향키, 확장 가능)
- **제스처 지원**: 스와이프로 Ctrl+C, Tab, 스크롤
- **명령 히스토리**: 검색 기능으로 이전에 전송한 명령 재호출
- **빠른 작업**: 모바일 툴바 끝에 고정된 ⋯ 키가 자주 쓰는 작업(clear, cancel, exit)의 Actions 줄을 보여 줍니다
- **인터페이스 스타일**: Neutral, Terminal, Native 중 설정에서 선택하며 라이트/다크 테마와 별개이며, 강조 색상은 모든 스타일이 함께 씁니다
- **인터페이스 언어**: 영어 또는 베트남어를 설정에서 선택하며, Auto는 브라우저 언어를 따릅니다
- **설정 내보내기와 가져오기**: 이 브라우저의 설정을 파일로 내보내 다른 브라우저에서 가져오거나, 코딩 에이전트가 `termote settings propose`로 제안한 설정을 검토합니다 — [Settings](https://termote.ohnice.app/usage/settings/#export-and-import) 참고
- **GPU 터미널**: 기기에 GPU가 있으면 터미널을 WebGL2로 그려, 출력이 많아도 부드럽게 표시합니다
- **연결 표시기**: 실시간 서버 상태 및 연결 끊김 자동 감지
- **업데이트 확인**: GitHub releases에서 새 버전 자동 알림
- **PWA**: 홈 화면에 설치 가능, 오프라인 지원
- **영구 세션**: tmux가 세션을 유지
- **접을 수 있는 사이드바**: 토글 가능한 세션 사이드바가 있는 데스크톱 UI
- **데스크톱 앱** (Windows, macOS, Linux; 아직 코드 서명 없음): 웹 포트가 필요 없는 전용 창에서 Termote를 엽니다(`termote start --web=false`). 네이티브 알림을 지원하고, Windows에서는 WSL 안의 Termote도 대상으로 쓸 수 있습니다 — [데스크톱 앱](https://termote.ohnice.app/installation/desktop/) 참고
- **전체 화면 모드**: 몰입형 터미널 경험
- **서비스로 실행**: `termote start`가 로그인 시 시작되는 사용자 서비스(systemd, launchd, 예약된 작업)를 등록
- **설정 저장**: `termote start`가 옵션을 저장하고, 비밀번호는 argon2id 해시만 저장

## 스크린샷

**[데모 체험하기](https://termote.ohnice.app/demo/)**: 설치 없이 휴대폰이나 데스크톱 브라우저에서 가짜 데이터로 실제 앱을 사용해 볼 수 있습니다.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="휴대폰의 터미널, Chat, Changes" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="휴대폰의 세션 기록, OpenCode, Machines" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="Windows의 데스크톱 앱: 자체 창에서 연 Chat" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Plan: 나를 기다리는 질문, 놓친 일정, 상태별 작업" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Neutral, Terminal, Native 인터페이스 스타일(라이트와 다크)" width="720" />
</p>

## 아키텍처

```mermaid
flowchart TB
    subgraph Client["클라이언트 (모바일/데스크톱)"]
        PWA["PWA - React + xterm.js"]
        Gestures["제스처 컨트롤"]
        Keyboard["가상 키보드"]
    end

    subgraph Server["Termote 서버 :7680"]
        Static["정적 파일"]
        Stream["터미널 WebSocket /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Host 허용 목록 + Origin/CSRF 가드"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Mux 백엔드 (tmux/psmux, Herdr, Zellij 또는 herdr-core)"]
        Mux["Mux 인터페이스"]
        tmux["tmux/psmux (PTY)"]
        herdr["Herdr"]
        zellij["Zellij"]
        hc["herdr-core (hc)"]
        Shell["Shell"]
        Tools["CLI 도구"]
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

Termote가 터미널을 직접(Unix에서는 PTY, Windows에서는 ConPTY) PWA의 xterm.js로 스트리밍하므로, 프록시할 별도의 터미널 프로세스가 없습니다. 요청 가드 모델 전체는 [`docs/system-architecture.md`](docs/system-architecture.md)를 참고하세요.

## 빠른 시작

> 📖 **Termote가 처음이신가요?** 예제와 함께하는 완전한 안내는 [시작 가이드](docs/getting-started.md)를 확인하세요.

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

Homebrew로 설치했다면 `termote update`가 아니라 brew로 업데이트합니다: `brew upgrade termote && termote restart`. 제거는 `termote uninstall && brew uninstall termote`입니다.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**코딩 에이전트로:** [Install with an agent](https://termote.ohnice.app/installation/agent/)의 프롬프트를 Claude Code, Codex 또는 다른 에이전트에 붙여 넣으세요. 에이전트는 [`agents.md`](https://termote.ohnice.app/agents.md)를 따르고, 서버가 응답하는지 확인하며, 비밀번호는 직접 확인하도록 남겨 둡니다.

설치 프로그램에는 `curl`, `tar`, `sha256sum`/`shasum`(Windows에서는 PowerShell)만 필요하며 sudo나 관리자 권한은 필요 없습니다. 아카이브의 체크섬을 검증한 뒤 `termote` 명령을 설치하고, 아무것도 실행하지 않습니다. `termote start`는 옵션을 저장하고, 처음 실행할 때 비밀번호를 만들고(터미널에서 실행할 때 한 번만 표시됨. Termote는 해시만 저장하므로 잊어버리면 `termote restart --fresh`로 새로 설정), 서비스를 등록해 시작합니다. `http://127.0.0.1:7680`(Windows: `http://127.0.0.1:7690`)을 여세요.

터미널 백엔드를 먼저 설치해야 합니다. Termote가 우선하는 순서는 [herdr-core](https://herdr.dev/core/)(`hc` 0.1.16 이상, 네이티브 전용), [Herdr](https://termote.ohnice.app/installation/native/), tmux(`sudo apt install tmux`, `brew install tmux`; Windows에서는 psmux, `winget install psmux`), [Zellij](https://zellij.dev/documentation/installation) 0.45.0 이상(Linux, macOS)입니다. ARM용 Windows에는 herdr-core 빌드가 없어 Herdr가 먼저입니다. 첫 `start`는 이미 실행 중인 herdr-core나 Herdr를 쓰고, 없으면 설치된 것 중 첫 번째를 쓰며, 터미널에서 실행했고 여러 개가 있으면 물어봅니다. 나중에 바꾸려면 `termote restart --mux <backend>`를 실행합니다.

### 자주 쓰는 옵션

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

옵션은 저장됩니다. 지정하지 않은 플래그는 저장된 값을 유지하고, 불리언 옵션은 `=false`로 끕니다(`termote start --lan=false`). 플래그는 PowerShell을 포함한 모든 OS에서 같습니다.

### 일상적인 명령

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

`update`는 새 버전으로 전환하고 서비스를 재시작하며, 새 버전이 올라오지 않으면 이전 버전으로 되돌립니다. `uninstall`은 설정(`~/.config/termote`)과 로그(`~/.local/state/termote`)를 남기고 두 경로를 출력합니다. `uninstall --purge`는 이 둘도 함께 제거합니다.

## 설치

### 버전 고정

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

`TERMOTE_VERSION`이 없으면 설치 프로그램은 최신 안정 릴리스(1.0 이상)를 가져오며 기존 설치는 건드리지 않습니다. 지정하면 해당 버전을 현재 버전 옆에 설치하고 활성 버전으로 전환하므로, 망가진 설치를 복구할 때도 쓸 수 있습니다. 프리릴리스(`X.Y.Z-rc.N`)는 이렇게 이름을 지정했을 때(또는 `termote update --version`)만, 그리고 공개된 뒤에만 설치됩니다. [Deployment Guide](docs/deployment-guide.md#pre-releases)를 참고하세요.

### 컨테이너 모드

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up`은 설치된 `termote`와 같은 버전의 `ghcr.io/lamngockhuong/termote`를 podman(우선) 또는 docker로 실행하며, 포트 7680을 쓰고 `~/termote-workspace`를 `/workspace`에 마운트합니다. `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace`, `--build`(체크아웃 전용)를 받으며, 이 값들은 `start`의 옵션과 따로 저장됩니다. 사용자 이름과 비밀번호는 네이티브 서버와 공유합니다. Docker는 재부팅 후 컨테이너를 다시 시작하지만, rootless Podman에는 이를 담당할 데몬이 없으므로 Quadlet 유닛으로 실행하세요.

> **보안 참고**: `$HOME`을 직접 마운트하지 마세요 — `.ssh`, `.gnupg` 같은 민감한 디렉토리가 컨테이너에서 접근 가능해집니다. 대신 특정 프로젝트 디렉토리를 마운트하세요.

### CLI 없이 Docker로 실행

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

| 환경 변수      | 설명                                                                                    |
| -------------- | --------------------------------------------------------------------------------------- |
| `TERMOTE_USER` | 기본 인증 사용자 이름 (기본값: `admin`)                                                 |
| `TERMOTE_PASS` | 기본 인증 비밀번호 (기본값: 자동 생성, `/home/termote/.config/termote/password`에 저장) |
| `NO_AUTH`      | `true`로 설정하면 인증 비활성화                                                         |

### 데스크톱 앱

데스크톱 앱(Windows, macOS, Linux)은 [다운로드 페이지](https://termote.ohnice.app/download/)에서 따로 내려받습니다(모든 파일과 체크섬은 [릴리스 페이지](https://github.com/lamngockhuong/termote/releases)에 있습니다). 설치 프로그램과 `termote update`는 앱을 설치하거나 업데이트하지 않습니다. 같은 컴퓨터의 네이티브 서버가 필요하며, 네트워크가 아니라 `termote desktop-link`로 서버에 연결하므로 웹 포트를 꺼 둘 수 있습니다.

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

아직 코드 서명이 없어서 처음 열 때 macOS Gatekeeper와 Windows SmartScreen이 경고합니다. 먼저 파일을 `.sha256`으로 확인한 뒤, 시스템 설정 → 개인정보 보호 및 보안에서 `Open Anyway`를, 또는 Windows에서 `More info` → `Run anyway`를 누르세요. Windows에서는 WSL 배포판 안의 Termote에도 연결할 수 있습니다(`Termote → Target → WSL: <distro>`). 자세한 내용은 [데스크톱 앱](https://termote.ohnice.app/installation/desktop/)을 참고하세요.

### 소스에서 빌드

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build`는 PWA를 빌드해 `server/termote`에 포함시키며, Go, Node.js, pnpm이 필요합니다. `scripts/termote.sh`(Windows: `scripts\termote.ps1`)는 체크아웃을 실행하는 용도로만 쓰이며, 소스가 더 새로우면 개발용 바이너리를 다시 빌드한 뒤 같은 인자로 실행합니다. `termote update`는 체크아웃 안에서는 실행을 거부하므로 `git pull && make build`를 사용하세요.

### 0.x에서 업그레이드

0.x에서 업그레이드하는 경로는 없습니다. 1.0은 다른 위치에 설치되며 0.x 설정을 읽지 않습니다. [보관된 0.x 문서](https://termote.ohnice.app/0.x/)에 따라 0.x를 제거한 다음, 위 명령으로 1.0을 설치하세요.

## 배포 모드

```mermaid
flowchart LR
    subgraph Container["컨테이너 모드"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (터미널 직접 스트리밍)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["네이티브 모드"]
        direction TB
        N1["호스트 시스템"] --> N2["Termote :7680 (터미널 직접 스트리밍)"] --> N3["tmux/psmux, Herdr, Zellij 또는 herdr-core + 호스트 도구"]
    end

    User["사용자"] --> Container & Native
```

| 모드     | 명령                   | 사용 사례                    | 플랫폼                |
| -------- | ---------------------- | ---------------------------- | --------------------- |
| 네이티브 | `termote start`        | 호스트 도구(claude, gh) 접근 | macOS, Linux, Windows |
| 컨테이너 | `termote container up` | 격리된 환경                  | macOS, Linux, Windows |

네이티브 서버는 사용자 서비스로 실행됩니다: Linux에서는 systemd 사용자 유닛(WSL2에서 systemd가 없는 경우처럼 사용자 systemd가 없으면 분리된 프로세스), macOS에서는 launchd 에이전트, Windows에서는 로그온 시 실행되는 예약된 작업입니다.

### `start` 옵션

| 플래그                            | 설명                                                                                                                                                                                                             |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | 포트 (기본값: 7680, Windows: 7690)                                                                                                                                                                               |
| `--lan[=false]`                   | 모든 인터페이스에서 수신 (기본값: localhost만)                                                                                                                                                                   |
| `--tailscale <host[:port]>`       | Tailscale HTTPS로 공개 (기본 포트 443)                                                                                                                                                                           |
| `--no-tailscale`                  | Tailscale 공개 중지                                                                                                                                                                                              |
| `--cloudflare <host>`             | 직접 운영하는 Cloudflare Tunnel의 호스트 이름. 앞단에 Cloudflare Access가 없으면 경고                                                                                                                            |
| `--no-cloudflare`                 | Cloudflare 호스트 이름 삭제                                                                                                                                                                                      |
| `--proxy-client-header <name>`    | 프록시가 클라이언트 주소를 담는 헤더 (`--cloudflare` 사용 시 기본값: `CF-Connecting-IP`)                                                                                                                         |
| `--no-proxy-client-header`        | 이 헤더를 더 이상 읽지 않음                                                                                                                                                                                      |
| `--no-auth[=false]`               | 기본 인증 비활성화                                                                                                                                                                                               |
| `--mux <tmux\|herdr\|zellij\|hc>` | 터미널 백엔드 (기본값: 저장된 것, 처음에는 실행 중인 hc나 herdr, 없으면 hc, herdr, tmux, zellij 중 설치된 첫 번째; `--no-auth`에서는 hc와 herdr는 허용 플래그가 있을 때만; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | 추가 Host 헤더 값 허용 (반복 가능, 와일드카드 없음, 보안 참고 참조)                                                                                                                                              |
| `--remove-host <name>`            | 허용된 Host 이름 제거 (반복 가능)                                                                                                                                                                                |
| `--allow-local-user <name>`       | 이 머신의 다른 OS 사용자(예: 리버스 프록시)의 연결 허용 (반복 가능; Linux, Windows)                                                                                                                              |
| `--remove-local-user <name>`      | 해당 사용자의 연결 허용 해제 (반복 가능)                                                                                                                                                                         |
| `--allow-path <dir>`              | 폴더를 Files의 Places에 표시 (반복 가능)                                                                                                                                                                         |
| `--remove-path <dir>`             | 허용된 폴더 제거 (반복 가능)                                                                                                                                                                                     |
| `--allow-herdr-no-auth`           | `--mux herdr --no-auth`와 함께 쓸 때 필수                                                                                                                                                                        |
| `--allow-hc-no-auth`              | `--mux hc --no-auth`와 함께 쓸 때 필수                                                                                                                                                                           |
| `--user <name>`                   | 로그인 사용자 이름 (기본값: `admin`, 컨테이너와 공유)                                                                                                                                                            |
| `--fresh`                         | 새 비밀번호 설정                                                                                                                                                                                                 |

### Tailscale HTTPS 사용

자동 HTTPS를 위해 `tailscale serve` 사용 (수동 인증서 관리 불필요):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

매핑은 서버가 시작될 때마다 적용됩니다. `stop`, `start --no-tailscale`, `uninstall`은 Termote 자신의 매핑만 제거합니다.

## 플랫폼 지원

| 플랫폼  | 컨테이너 | 네이티브 | 설치 프로그램 |
| ------- | -------- | -------- | ------------- |
| Linux   | ✓        | ✓        | `install.sh`  |
| macOS   | ✓        | ✓        | `install.sh`  |
| Windows | ✓        | ✓        | `install.ps1` |

> **Windows 지원**: 컨테이너 모드에는 Docker Desktop 또는 Podman Desktop이 필요하고, 네이티브 모드에는 터미널 백엔드가 필요합니다: [herdr-core](https://herdr.dev/core/)(ARM 제외), [Herdr](https://herdr.dev/#install) 또는 [psmux](https://github.com/psmux/psmux)(Windows용 tmux 호환 터미널 멀티플렉서, `winget install psmux`로 설치).

## 모바일 사용법

| 동작          | 제스처                 |
| ------------- | ---------------------- |
| 취소/중단     | 왼쪽 스와이프 (Ctrl+C) |
| Tab 자동 완성 | 오른쪽 스와이프        |
| 아래로 스크롤 | 위로 스와이프          |
| 위로 스크롤   | 아래로 스와이프        |
| 붙여넣기      | 길게 누르기            |
| 글꼴 크기     | 핀치 인/아웃           |

가상 툴바 제공: Tab, Esc, Ctrl, Shift, 방향키 및 일반 키 조합. Ctrl+Shift 조합(붙여넣기, 복사) 지원. 추가 키(Home, End, Delete 등)를 위해 최소 모드와 확장 모드 간 전환 가능.

## 프로젝트 구조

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

## 개발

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

**수동 테스트:** [셀프 테스트 체크리스트](docs/self-test-checklist.md) 참조

## 문제 해결

### 세션이 유지되지 않음

- tmux 확인: `tmux ls`
- Termote는 `tmux new-session -A`(attach-or-create)로 연결

### WebSocket 오류

- Termote 로그 확인: `termote container logs` (컨테이너) 또는 `termote logs server` (네이티브)
- 터미널 WebSocket은 Termote가 직접 제공하는 `/api/mux/stream`이므로 따로 확인할 터미널 프로세스가 없음

### 모바일 키보드 문제

- viewport meta 태그가 있는지 확인
- 에뮬레이터가 아닌 실제 기기에서 테스트

### 네이티브 모드: 서버가 시작되지 않음

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## 보안 참고

- **기본값: localhost만** - `--lan` 플래그를 사용하지 않으면 LAN에 노출되지 않음
- **기본 인증 기본 활성화** - 로컬 개발 시 `--no-auth`로 비활성화. 비밀번호는 첫 `termote start`에서 생성되어 argon2id 해시만 저장됨
- **Host 허용 목록** - 알 수 없는 `Host` 헤더를 가진 요청은 거부 (DNS 리바인딩 방지). 신뢰할 이름은 `--allow-host`로 추가하며, 검사를 끄는 와일드카드는 없음
- **Origin/CSRF 가드** - 상태를 바꾸는 `/api/mux/*` 요청과 `/api/mux/stream` WebSocket은 교차 사이트 `Sec-Fetch-Site`/`Origin`을 거부하고, 동일 출처의 일회용 스트림 토큰을 요구
- **내장 무차별 대입 방지** - 속도 제한 (IP당 실패 5회/분, IPv6 /64당 20회/분)
- **Herdr 백엔드** - 호스트의 모든 Herdr 워크스페이스를 노출하므로, `--allow-herdr-no-auth`를 함께 지정하지 않으면 `--mux herdr --no-auth`는 거부됨
- **Zellij 백엔드** - tmux처럼 사용자의 실행 중인 모든 Zellij 세션을 노출함 (`--no-auth`에 대한 추가 보호 없음); 키 입력과 Chat 메시지는 Termote Zellij 클라이언트의 터미널을 통해서만 패널에 전달되며, 다른 로컬 사용자가 읽을 수 있는 프로세스 인자로는 절대 전달되지 않음
- **herdr-core 백엔드** - herdr-core에는 자체 로그인이 없으므로, `--allow-hc-no-auth`를 함께 지정하지 않으면 `--mux hc --no-auth`는 거부되며 `container up --mux hc`도 거부됨
- **서비스 파일에 비밀 정보 없음** - systemd 유닛, launchd 에이전트, 예약된 작업에는 비밀번호가 들어가지 않음
- 프로덕션에는 HTTPS(Tailscale) 사용
- 신뢰할 수 있는 네트워크/VPN으로 제한
- 로그인했거나 페어링된 기기가 할 수 있는 일과 기기를 잃어버렸을 때 할 일: [보안 모델](docs/security-model.md)

## 다른 프로젝트

| 프로젝트                                       | 설명                                                                                                             |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | 프로젝트 팀의 작업을 요구 사항 접수부터 릴리스까지 지원하는 Claude Code, Cursor, Codex용 스킬 모음               |
| [GitHub Flex](https://github-flex.ohnice.app/) | GitHub 인터페이스를 생산성 기능으로 향상시키는 크로스 브라우저 확장 프로그램 (Chrome & Firefox)                  |
| [TabRest](https://tabrest.ohnice.app/)         | 비활성 탭을 자동으로 언로드하여 메모리를 확보하는 Chrome 확장 프로그램                                           |
| [Specpin](https://specpin.ohnice.app/)         | 실행 중인 웹 UI 요소에 Git으로 버전 관리되는 살아있는 비즈니스 명세를 고정 (브라우저 확장 프로그램 + Go sidecar) |

## 라이선스

MIT
