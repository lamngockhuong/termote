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

Удалённое управление CLI-инструментами (Claude Code, Codex, OpenCode, любой терминал) с мобильных устройств и десктопа через PWA.

> [!NOTE]
> Termote 1.0 не обновляет установку 0.x. Удалите 0.x, как описано в
> [архивной документации 0.x](https://termote.ohnice.app/0.x/), затем установите 1.0
> командами из раздела [Быстрый старт](#быстрый-старт).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Termote за минуту (видео)" width="720" /></a>
</p>

## Возможности

- **Переключение сессий**: Множество tmux-сессий с созданием/редактированием/удалением
- **Вкладки сессий**: Горизонтальная панель вкладок для быстрого переключения окон
- **Бэкенд Herdr** (нативно или в контейнере): управление рабочими пространствами Herdr вместо tmux, со значками состояния ИИ-агента в каждой панели — см. [Нативная установка](https://termote.ohnice.app/installation/native/)
- **Вид Chat**: читайте панель с Claude Code, Codex (запущенным с `--no-daemon`) или OpenCode 2 как чат и отвечайте в ней, с подсказками slash-команд, ответами на диалоги, цитированием выделенного в чате текста в ответе и запущенными субагентами, переписку каждого из которых можно открыть одним касанием — см. [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **История сессий**: список сессий Claude Code, Codex и OpenCode, которые работали в папке панели; любую из них можно прочитать, продолжить в новой вкладке, а работающую — форкнуть — см. [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Токены и стоимость**: токены и примерная стоимость каждой сессии агента, с итогами по дням — см. [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **Файлы, изменённые сессией**: файлы, которые отредактировала сессия агента, перечислены в Changes и в истории сессий, и каждый открывает свой diff — см. [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Виды Files и Changes**: просмотр каталога панели и её изменений в git с предпросмотром Markdown на любом бэкенде, включая psmux в Windows — см. [Files and Changes](https://termote.ohnice.app/usage/files/)
- **Очередь сообщений и ссылки на файлы в Chat**: ставьте сообщение в очередь, пока агент работает; нажмите на путь к файлу, написанный агентом, чтобы открыть файл в Files на нужной строке
- **Ревью и staging**: комментируйте строки в Changes и Files и отправляйте ревью агенту; добавляйте в индекс, убирайте из индекса или отменяйте изменение по файлу или по hunk
- **Предпросмотр и редактирование в Files**: PDF, .xlsx и .docx только для чтения; открытие и сохранение файлов в Shift-JIS, EUC-JP и UTF-16; редактирование Markdown рядом с живым предпросмотром
- **Открыть в Windows** (WSL): скопировать Windows-путь файла или открыть файл либо папку программой Windows, когда сервер работает в WSL
- **Places**: папка вне панели в Files через `termote start --allow-path <dir>` — см. [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks**: запуск скриптов `package.json` и целей Makefile панели, отправка неудачного запуска агенту — см. [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktrees**: открыть git worktree отдельной группой из новой или существующей ветки (Herdr, tmux, Zellij, herdr-core, psmux) — см. [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Отдельные окна** (десктоп): файл, diff, вкладка, панель или обзор в собственном окне
- **Вложения изображений**: отправка изображения с телефона в терминал или в сообщение вида Chat, чтобы агент прочитал его по пути; изображение, вставленное в Claude Code, Codex или OpenCode, снова открывается из вида Chat
- **Бэкенд Zellij** (Linux, macOS или в контейнере): управление сессиями, вкладками и панелями Zellij вместо tmux (Zellij 0.45.0 или новее), выбирается через `--mux zellij` — см. [Нативная установка](https://termote.ohnice.app/installation/native/)
- **Бэкенд herdr-core** (нативно, любая ОС): показывает пространства, вкладки и панели, которые показывает приложение herdr, как ещё один клиент herdr-core (`hc` 0.1.16 или новее), выбирается через `--mux hc` — см. [Бэкенд herdr-core](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines**: следите за агентами других ваших компьютеров и управляйте ими из одного Termote по SSH с ключом, который даёт доступ только к Termote на той машине (`termote machine add <alias>`) — см. [Machines](https://termote.ohnice.app/usage/machines/)
- **Оркестратор**: одна сессия Claude Code или Codex координирует агентов в других панелях: их состояние, задача для одного из них, его ответ, его диалоги, новый агент в собственном worktree (`termote agents`) — см. [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Его skill входит в Termote (`termote skills install`) или ставится как плагин из [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` в Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` в Codex); устанавливайте только одним способом
- **Plan и задачи**: работа, которую раздаёт оркестратор, в виде задач с приоритетом, задачами, которых они ждут, и workspace, их pull request и проверки CI (упавшие отправляются обратно агенту), а также завершение, которое после вашего согласия закрывает вкладку и удаляет worktree (`termote agents job ...`) — см. [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Вопросы к вам**: оркестратор записывает, о чём вас спрашивает (`termote agents ask add`); отвечайте на каждый вопрос или отклоняйте его на вкладке **Plan** или в чате спросившего оркестратора, в этом Termote или в Termote другой машины; задачи, чей агент стоит на диалоге, показаны в **Waiting for you** — см. [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Автоматизация**: Termote сам запускает одобренные вами задания, по одному, пока у машины есть запас ресурсов, и создаёт задания по расписаниям cron и для новых pull request'ов в ваших репозиториях (Settings → Automation, по умолчанию выключено) — см. [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Оповещения в другие сервисы**: сервер также отправляет оповещения в ntfy, Slack, Discord, Telegram или как JSON на любой URL, даже при закрытом приложении — см. [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Плагин Herdr**: открыть активную панель Herdr в Termote, показать её ссылку QR-кодом для телефона, запустить или остановить сервер, не выходя из Herdr — см. [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Мобильная адаптация**: Виртуальная клавиатура (Tab/Ctrl/Shift/стрелки, расширяемая)
- **Поддержка жестов**: Свайп для Ctrl+C, Tab, прокрутки
- **История команд**: Вызов ранее отправленных команд с поиском
- **Быстрые действия**: Клавиша ⋯, закреплённая в конце мобильной панели, показывает строку Actions с частыми операциями (clear, cancel, exit)
- **Стили интерфейса**: Neutral, Terminal или Native, выбираются в настройках независимо от светлой/тёмной темы, с общим для всех стилей акцентным цветом
- **Язык интерфейса**: английский или вьетнамский, выбирается в настройках; Auto следует языку браузера
- **Настройки с собой**: экспорт настроек этого браузера в файл и импорт в другом браузере, а также просмотр настроек, которые предлагает ИИ-агент через `termote settings propose` — см. [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **Терминал на GPU**: терминал отрисовывается через WebGL2, если у устройства есть GPU, поэтому большой вывод остаётся плавным
- **Индикатор соединения**: Статус сервера в реальном времени с автоопределением разрыва
- **Проверка обновлений**: Автоматическое уведомление о новой версии из GitHub releases
- **PWA**: Устанавливается на домашний экран, работает офлайн
- **Постоянные сессии**: tmux сохраняет сессии активными
- **Сворачиваемая боковая панель**: Десктопный интерфейс с переключаемой боковой панелью сессий
- **Десктопное приложение** (Windows, macOS, Linux; пока без подписи кода): Termote в отдельном окне без веб-порта (`termote start --web=false`), с системными уведомлениями, а в Windows ещё и Termote внутри WSL как цель — см. [Десктопное приложение](https://termote.ohnice.app/installation/desktop/)
- **Полноэкранный режим**: Погружение в терминал на весь экран
- **Работа как служба**: `termote start` регистрирует пользовательскую службу (systemd, launchd, Scheduled Task), которая запускается при входе в систему
- **Сохранение конфигурации**: `termote start` сохраняет свои параметры, от пароля хранится только хеш argon2id

## Скриншоты

**[Попробуйте демо](https://termote.ohnice.app/demo/)**: настоящее приложение в браузере, на телефоне или десктопе, с вымышленными данными и без установки.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Терминал, Chat и Changes на телефоне" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="История сеансов, OpenCode и Machines на телефоне" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="Десктопное приложение в Windows: Chat в отдельном окне" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Plan: вопросы, которые ждут вас, пропущенный запуск по расписанию и задания по статусам" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Стили интерфейса Neutral, Terminal и Native в светлой и тёмной теме" width="720" />
</p>

## Архитектура

```mermaid
flowchart TB
    subgraph Client["Клиент (Мобильный/Десктоп)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Управление жестами"]
        Keyboard["Виртуальная клавиатура"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Static Files"]
        Stream["Терминальный WebSocket /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Список разрешённых Host + защита Origin/CSRF"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Mux-бэкенд (tmux/psmux, Herdr, Zellij или herdr-core)"]
        Mux["Интерфейс Mux"]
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

Termote сам передаёт поток терминала (PTY в Unix, ConPTY в Windows) в xterm.js внутри PWA, поэтому отдельного терминального процесса, к которому нужно проксировать, больше нет. Полная модель защиты запросов описана в [`docs/system-architecture.md`](docs/system-architecture.md).

## Быстрый старт

> 📖 **Впервые с Termote?** Посмотрите [Руководство по началу работы](docs/getting-started.md) — полное пошаговое описание с примерами.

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

Установка через Homebrew обновляется через brew, а не `termote update`: `brew upgrade termote && termote restart`. Удаление: `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**С помощью агента для кода:** вставьте промпт со страницы [Install with an agent](https://termote.ohnice.app/installation/agent/) в Claude Code, Codex или другой агент. Агент следует [`agents.md`](https://termote.ohnice.app/agents.md), проверяет, что сервер отвечает, и оставляет пароль вам.

Установщику нужны только `curl`, `tar` и `sha256sum`/`shasum` (в Windows — PowerShell), без sudo и прав администратора. Он проверяет контрольную сумму архива, устанавливает команду `termote` и ничего не запускает. `termote start` сохраняет параметры, при первом запуске создаёт пароль (выводится один раз и только в терминале; Termote хранит только его хеш, поэтому если забыли, `termote restart --fresh` задаст новый), регистрирует службу и запускает её. Откройте `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

Сначала должен быть установлен терминальный бэкенд. В порядке предпочтения Termote: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 или новее, только нативно), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; в Windows psmux, `winget install psmux`) или [Zellij](https://zellij.dev/documentation/installation) 0.45.0 или новее (Linux, macOS). В Windows на ARM первым идёт Herdr: сборки herdr-core для неё нет. Первый `start` берёт уже запущенный herdr-core или Herdr, иначе первый из установленных, а если их несколько и команда запущена в терминале, спрашивает; позже бэкенд можно сменить командой `termote restart --mux <backend>`.

### Основные параметры

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Параметры сохраняются: не указанный флаг сохраняет прежнее значение, а логический параметр выключается через `=false` (`termote start --lan=false`). Флаги одинаковы во всех ОС, включая PowerShell.

### Повседневные команды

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

`update` переключается на новую версию, перезапускает службу и возвращается к прежней, если новая версия не поднялась. `uninstall` оставляет конфигурацию (`~/.config/termote`) и логи (`~/.local/state/termote`) и выводит оба пути; `uninstall --purge` удаляет и их.

## Установка

### Фиксация версии

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Без `TERMOTE_VERSION` установщик берёт самый новый стабильный релиз (1.0 или новее) и не трогает существующую установку. С этой переменной указанная версия ставится рядом с текущей и становится активной — так же можно восстановить сломанную установку. Предварительный релиз (`X.Y.Z-rc.N`) ставится, только если указать его так (или через `termote update --version`), и только после публикации; см. [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Контейнерный режим

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` запускает `ghcr.io/lamngockhuong/termote` той же версии, что и установленный `termote`, через podman (предпочтительно) или docker, на порту 7680 с `~/termote-workspace`, смонтированным в `/workspace`. Команда принимает `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` и `--build` (только в рабочей копии); они сохраняются отдельно от параметров `start`, а имя пользователя и пароль общие с нативным сервером. Docker перезапускает контейнер после перезагрузки; у rootless Podman нет демона для этого, поэтому запускайте его как юнит Quadlet.

> **Примечание по безопасности**: Не монтируйте `$HOME` напрямую — чувствительные каталоги, такие как `.ssh`, `.gnupg`, станут доступны в контейнере. Монтируйте только конкретные каталоги проектов.

### Docker без CLI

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

| Переменная окружения | Описание                                                                                                                              |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `TERMOTE_USER`       | Имя пользователя для базовой аутентификации (по умолчанию: `admin`)                                                                   |
| `TERMOTE_PASS`       | Пароль для базовой аутентификации (по умолчанию: генерируется автоматически и сохраняется в `/home/termote/.config/termote/password`) |
| `NO_AUTH`            | Установите `true`, чтобы отключить аутентификацию                                                                                     |

### Десктопное приложение

Десктопное приложение (Windows, macOS, Linux) скачивается отдельно со [страницы загрузки](https://termote.ohnice.app/download/) (все файлы и их контрольные суммы — на [странице релизов](https://github.com/lamngockhuong/termote/releases)): установщики и `termote update` никогда его не устанавливают и не обновляют. Ему нужен нативный сервер на том же компьютере, и оно связывается с ним через `termote desktop-link`, а не по сети, поэтому веб-порт можно держать выключенным:

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Подписи кода пока нет, поэтому при первом запуске macOS Gatekeeper и Windows SmartScreen показывают предупреждение: сначала сверьте файл с его `.sha256`, затем нажмите `Open Anyway` в «Системных настройках» → «Конфиденциальность и безопасность» или `More info` → `Run anyway`. В Windows приложение также подключается к Termote внутри дистрибутива WSL (`Termote → Target → WSL: <distro>`). Подробности — на странице [Десктопное приложение](https://termote.ohnice.app/installation/desktop/).

### Сборка из исходного кода

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` собирает PWA и встраивает его в `server/termote`; нужны Go, Node.js и pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) работает только с рабочей копией репозитория: пересобирает бинарник для разработки, если какой-либо исходник новее, и запускает его с теми же аргументами. `termote update` отказывается работать в рабочей копии; используйте `git pull && make build`.

### Обновление с 0.x

Обновления с 0.x нет: 1.0 устанавливается в другое место и не читает конфигурацию 0.x. Удалите 0.x, как описано в [архивной документации 0.x](https://termote.ohnice.app/0.x/), затем установите 1.0 командами выше.

## Режимы развёртывания

```mermaid
flowchart LR
    subgraph Container["Контейнерный режим"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (сам передаёт терминал)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Нативный режим"]
        direction TB
        N1["Хост-система"] --> N2["Termote :7680 (сам передаёт терминал)"] --> N3["tmux/psmux, Herdr, Zellij или herdr-core + Инструменты хоста"]
    end

    User["Пользователь"] --> Container & Native
```

| Режим        | Команда                | Сценарий использования                   | Платформа             |
| ------------ | ---------------------- | ---------------------------------------- | --------------------- |
| Нативный     | `termote start`        | Доступ к инструментам хоста (claude, gh) | macOS, Linux, Windows |
| Контейнерный | `termote container up` | Изолированная среда                      | macOS, Linux, Windows |

Нативный сервер работает как пользовательская служба: пользовательский юнит systemd в Linux (отсоединённый процесс, если пользовательского systemd нет, например в WSL2 без systemd), агент launchd в macOS и задача планировщика (Scheduled Task) при входе в систему в Windows.

### Параметры `start`

| Флаг                              | Описание                                                                                                                                                                                                                                    |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Порт (по умолчанию: 7680, Windows: 7690)                                                                                                                                                                                                    |
| `--lan[=false]`                   | Слушать на всех интерфейсах (по умолчанию: только localhost)                                                                                                                                                                                |
| `--tailscale <host[:port]>`       | Публиковать через Tailscale HTTPS (порт по умолчанию 443)                                                                                                                                                                                   |
| `--no-tailscale`                  | Прекратить публикацию через Tailscale                                                                                                                                                                                                       |
| `--cloudflare <host>`             | Имя хоста Cloudflare Tunnel, который вы запускаете; предупреждает, если перед ним нет Cloudflare Access                                                                                                                                     |
| `--no-cloudflare`                 | Забыть имя хоста Cloudflare                                                                                                                                                                                                                 |
| `--proxy-client-header <name>`    | Заголовок, в который прокси записывает адрес клиента (по умолчанию с `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                    |
| `--no-proxy-client-header`        | Перестать его читать                                                                                                                                                                                                                        |
| `--no-auth[=false]`               | Отключить базовую аутентификацию                                                                                                                                                                                                            |
| `--mux <tmux\|herdr\|zellij\|hc>` | Терминальный бэкенд (по умолчанию: сохранённый; в первый раз запущенный hc или herdr, иначе первый установленный из hc, herdr, tmux, zellij; с `--no-auth` hc и herdr только с их разрешающим флагом; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Разрешить дополнительное значение заголовка Host (можно повторять; без подстановочных знаков, см. примечания по безопасности)                                                                                                               |
| `--remove-host <name>`            | Удалить разрешённое имя Host (можно повторять)                                                                                                                                                                                              |
| `--allow-local-user <name>`       | Разрешить подключаться другому пользователю ОС этой машины, например обратному прокси (можно повторять; Linux, Windows)                                                                                                                     |
| `--remove-local-user <name>`      | Запретить этому пользователю подключаться (можно повторять)                                                                                                                                                                                 |
| `--allow-path <dir>`              | Показать папку в Files, в разделе Places (можно повторять)                                                                                                                                                                                  |
| `--remove-path <dir>`             | Удалить разрешённую папку (можно повторять)                                                                                                                                                                                                 |
| `--allow-herdr-no-auth`           | Обязателен вместе с `--mux herdr --no-auth`                                                                                                                                                                                                 |
| `--allow-hc-no-auth`              | Обязателен вместе с `--mux hc --no-auth`                                                                                                                                                                                                    |
| `--user <name>`                   | Имя пользователя для входа (по умолчанию `admin`; общее с контейнером)                                                                                                                                                                      |
| `--fresh`                         | Задать новый пароль                                                                                                                                                                                                                         |

### С Tailscale HTTPS

Использует `tailscale serve` для автоматического HTTPS (без ручного управления сертификатами):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

Сопоставление применяется при каждом запуске сервера. `stop`, `start --no-tailscale` и `uninstall` удаляют только собственное сопоставление Termote.

## Поддержка платформ

| Платформа | Контейнер | Нативный | Установщик    |
| --------- | --------- | -------- | ------------- |
| Linux     | ✓         | ✓        | `install.sh`  |
| macOS     | ✓         | ✓        | `install.sh`  |
| Windows   | ✓         | ✓        | `install.ps1` |

> **Поддержка Windows**: Контейнерному режиму нужен Docker Desktop или Podman Desktop; нативному режиму нужен терминальный бэкенд: [herdr-core](https://herdr.dev/core/) (кроме ARM), [Herdr](https://herdr.dev/#install) или [psmux](https://github.com/psmux/psmux) (tmux-совместимый терминальный мультиплексор для Windows), который устанавливается командой `winget install psmux`.

## Мобильное использование

| Действие           | Жест                          |
| ------------------ | ----------------------------- |
| Отмена/прерывание  | Свайп влево (Ctrl+C)          |
| Автодополнение Tab | Свайп вправо                  |
| Прокрутка вниз     | Свайп вверх                   |
| Прокрутка вверх    | Свайп вниз                    |
| Вставка            | Долгое нажатие                |
| Размер шрифта      | Щипок (увеличение/уменьшение) |

Виртуальная панель инструментов предоставляет: Tab, Esc, Ctrl, Shift, клавиши-стрелки и часто используемые комбинации клавиш. Поддерживает комбинации Ctrl+Shift (вставка, копирование). Переключение между минимальным и расширенным режимом для дополнительных клавиш (Home, End, Delete и т.д.).

## Структура проекта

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

## Разработка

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

**Ручное тестирование:** См. [Self-Test Checklist](docs/self-test-checklist.md)

## Устранение неполадок

### Сессия не сохраняется

- Проверьте tmux: `tmux ls`
- Termote подключается через `tmux new-session -A` (attach-or-create)

### Ошибки WebSocket

- Проверьте логи Termote: `termote container logs` (контейнер) или `termote logs server` (нативный режим)
- Терминальный WebSocket — это `/api/mux/stream`, его обслуживает сам Termote; отдельного терминального процесса, который нужно проверять, нет

### Проблемы с мобильной клавиатурой

- Убедитесь, что мета-тег viewport присутствует
- Тестируйте на реальном устройстве, а не в эмуляторе

### Нативный режим: сервер не запускается

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Примечания по безопасности

- **По умолчанию: только localhost** - не доступен из LAN, если не указан флаг `--lan`
- **Базовая аутентификация включена по умолчанию** - используйте `--no-auth`, чтобы отключить её для локальной разработки; пароль создаётся при первом `termote start` и сохраняется только его хеш argon2id
- **Список разрешённых Host**: запросы с неизвестным заголовком `Host` отклоняются (защита от DNS rebinding); добавляйте доверенные имена через `--allow-host`, подстановочного знака для отключения проверки нет
- **Защита Origin/CSRF**: изменяющие состояние запросы `/api/mux/*` и WebSocket `/api/mux/stream` отклоняют межсайтовые `Sec-Fetch-Site`/`Origin` и требуют одноразовый токен потока с того же источника
- **Встроенная защита от перебора** - ограничение частоты (5 неудачных попыток/мин с одного IP, 20/мин на подсеть IPv6 /64)
- **Бэкенд Herdr**: открывает доступ ко всем рабочим пространствам Herdr на хосте, поэтому `--mux herdr --no-auth` отклоняется, если не указан также `--allow-herdr-no-auth`
- **Бэкенд Zellij**: открывает доступ ко всем запущенным сессиям Zellij пользователя, как и tmux (без дополнительной защиты для `--no-auth`); нажатия клавиш и сообщения Chat попадают в панель только через терминал Zellij-клиента Termote и никогда — через аргументы процесса, которые могут прочитать другие локальные пользователи
- **Бэкенд herdr-core**: у herdr-core нет собственного входа, поэтому `--mux hc --no-auth` отклоняется, если не указан также `--allow-hc-no-auth`, а `container up --mux hc` отклоняется всегда
- **Файлы службы не содержат секретов**: юнит systemd, агент launchd и задача планировщика никогда не содержат пароль
- Используйте HTTPS (Tailscale) в продакшене
- Ограничьте доступ доверенными сетями/VPN
- Что может вошедшее или сопряжённое устройство и что делать, если его потеряли: [Модель безопасности](docs/security-model.md)

## Другие проекты

| Проект                                         | Описание                                                                                                                              |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | Навыки для Claude Code, Cursor и Codex, которые сопровождают работу проектной команды от запроса до релиза                            |
| [GitHub Flex](https://github-flex.ohnice.app/) | Кроссбраузерное расширение (Chrome и Firefox), улучшающее интерфейс GitHub функциями для повышения продуктивности                     |
| [TabRest](https://tabrest.ohnice.app/)         | Расширение Chrome, которое автоматически выгружает неактивные вкладки для освобождения памяти                                         |
| [Specpin](https://specpin.ohnice.app/)         | Закрепляет живые, версионируемые в Git бизнес-спецификации на элементах работающего веб-интерфейса (расширение браузера + Go sidecar) |

## Лицензия

MIT
