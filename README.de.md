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

CLI-Tools (Claude Code, Codex, OpenCode, jedes Terminal) per PWA von Mobilgeräten/Desktop fernsteuern.

> [!NOTE]
> Termote 1.0 aktualisiert keine 0.x-Installation. 0.x wie in der
> [archivierten 0.x-Dokumentation](https://termote.ohnice.app/0.x/) beschrieben
> deinstallieren und dann 1.0 mit den Befehlen aus dem [Schnellstart](#schnellstart) installieren.

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Termote in einer Minute (Video)" width="720" /></a>
</p>

## Funktionen

- **Session-Wechsel**: Mehrere tmux-Sessions mit Erstellen/Bearbeiten/Löschen
- **Session-Tabs**: Horizontale Tab-Leiste zum schnellen Fensterwechsel
- **Herdr-Backend** (nativ oder im Container): Herdr-Workspaces statt tmux steuern, mit Statusabzeichen des Coding-Agents in jedem Pane — siehe [Native Installation](https://termote.ohnice.app/installation/native/)
- **Chat-Ansicht**: Ein Pane, in dem Claude Code, Codex (mit `--no-daemon` gestartet) oder OpenCode 2 läuft, als Chat lesen und beantworten, mit Vorschlägen für Slash-Befehle, Antworten auf Dialoge, im Chat markiertem Text als Zitat in der Antwort und laufenden Subagents, deren eigenes Gespräch ein Tippen entfernt ist — siehe [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **Session-Verlauf**: Die Sessions von Claude Code, Codex und OpenCode auflisten, die im Ordner eines Panes liefen, eine davon lesen, sie in einem neuen Tab fortsetzen oder eine laufende forken — siehe [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Tokens und Kosten**: Die Tokens und die geschätzten Kosten jeder Agent-Session, mit Tagessummen — siehe [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **Von einer Session geänderte Dateien**: Die Dateien, die eine Agent-Session bearbeitet hat, aufgelistet in Changes und im Session-Verlauf; jede öffnet ihren Diff — siehe [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Files- und Changes-Ansicht**: Das Verzeichnis eines Panes und seine Git-Änderungen durchsuchen, mit Markdown-Vorschau, auf jedem Backend einschließlich psmux unter Windows — siehe [Files and Changes](https://termote.ohnice.app/usage/files/)
- **Warteschlange und Dateilinks im Chat**: eine Nachricht vormerken, während der Agent arbeitet; einen Dateipfad des Agenten antippen, um die Datei in Files an ihrer Zeile zu öffnen
- **Review und Staging**: Zeilen in Changes und Files kommentieren und das Review an einen Agenten senden; eine Änderung pro Datei oder pro Hunk stagen, unstagen oder verwerfen
- **Vorschau und Bearbeitung in Files**: PDF, .xlsx und .docx schreibgeschützt ansehen; Dateien in Shift-JIS, EUC-JP und UTF-16 öffnen und speichern; Markdown neben einer Live-Vorschau bearbeiten
- **Open in Windows** (WSL): Den Windows-Pfad einer Datei kopieren oder eine Datei bzw. einen Ordner mit dem zugehörigen Windows-Programm öffnen, wenn der Server unter WSL läuft
- **Places**: einen Ordner außerhalb des Panes mit `termote start --allow-path <dir>` in Files anbieten — siehe [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks**: die `package.json`-Skripte und Makefile-Targets eines Panes ausführen, einen fehlgeschlagenen Lauf an einen Agenten senden — siehe [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktrees**: Einen Git-Worktree als eigene Gruppe öffnen, aus einem neuen oder vorhandenen Branch (Herdr, tmux, Zellij, herdr-core, psmux) — siehe [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Eigene Fenster** (Desktop): eine Datei, einen Diff, einen Tab, ein Pane oder die Übersicht in einem eigenen Fenster öffnen
- **Bildanhänge**: Ein Bild vom Handy an das Terminal oder an eine Nachricht in der Chat-Ansicht senden, damit der Agent es über seinen Pfad lesen kann; ein in Claude Code, Codex oder OpenCode eingefügtes Bild lässt sich aus der Chat-Ansicht wieder öffnen
- **Zellij-Backend** (Linux, macOS oder im Container): Zellij-Sitzungen, -Tabs und -Panes statt tmux steuern (Zellij 0.45.0 oder neuer), gewählt mit `--mux zellij` — siehe [Native Installation](https://termote.ohnice.app/installation/native/)
- **herdr-core-Backend** (nativ, jedes Betriebssystem): die Spaces, Tabs und Panes anzeigen, die die herdr-App zeigt, als weiterer Client von herdr-core (`hc` 0.1.16 oder neuer), gewählt mit `--mux hc` — siehe [herdr-core-Backend](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines**: Die Agents der anderen Rechner von einem einzigen Termote aus beobachten und steuern, über SSH mit einem Schlüssel, der dort nur Termote erreichen kann (`termote machine add <alias>`) — siehe [Machines](https://termote.ohnice.app/usage/machines/)
- **Orchestrator**: Eine Claude-Code- oder Codex-Sitzung koordiniert die Agents in den anderen Panes: ihren Status, eine Aufgabe für einen von ihnen, seine Antwort, seine Dialoge, einen neuen Agent in einem eigenen Worktree (`termote agents`) — siehe [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Der Skill liegt Termote bei (`termote skills install`) oder kommt als Plugin aus [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` in Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` in Codex); nur einen der beiden Wege installieren
- **Plan und Jobs**: Die Arbeit, die der Orchestrator verteilt, als Jobs mit Priorität, den Jobs, auf die sie warten, und einem Workspace, dazu ihre Pull Requests und CI-Checks (fehlgeschlagene gehen an den Agent zurück) und ein Abschluss, der nach Ihrem Ja den Tab schließt und den Worktree entfernt (`termote agents job ...`) — siehe [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Fragen an Sie**: Der Orchestrator hält fest, was er Sie fragt (`termote agents ask add`); jede Frage im Tab **Plan** oder im Chat des fragenden Orchestrators beantworten oder verwerfen, auf diesem Termote oder dem einer Machine; Jobs, deren Agent an einem Dialog wartet, stehen unter **Waiting for you** — siehe [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Automatisierung**: Termote startet von Ihnen freigegebene Jobs selbst, einen nach dem anderen, solange der Rechner genug Ressourcen frei hat, und legt Jobs nach Cron-Zeitplänen und für neue Pull Requests in Ihren Repositories an (Settings → Automation, standardmäßig aus) — siehe [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Benachrichtigungen anderswo**: Der Server schickt seine Benachrichtigungen auch an ntfy, Slack, Discord, Telegram oder als JSON an eine beliebige URL, auch bei geschlossener App — siehe [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Herdr-Plugin**: Das fokussierte Herdr-Pane in Termote öffnen, seinen Link als QR-Code fürs Handy anzeigen, den Server starten oder stoppen, ohne Herdr zu verlassen — siehe [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Mobilfreundlich**: Virtuelle Tastatur-Toolbar (Tab/Ctrl/Shift/Pfeiltasten, erweiterbar)
- **Gestenunterstützung**: Wischen für Ctrl+C, Tab, Scrollen
- **Befehlsverlauf**: Zuvor gesendete Befehle mit Suche abrufen
- **Schnellaktionen**: Die am Ende der mobilen Leiste fixierte ⋯-Taste zeigt eine Actions-Zeile mit häufigen Operationen (clear, cancel, exit)
- **Oberflächenstile**: Neutral, Terminal oder Native, in den Einstellungen gewählt, unabhängig vom hellen/dunklen Theme, mit einer Akzentfarbe für alle Stile
- **Sprache der Oberfläche**: Englisch oder Vietnamesisch, in den Einstellungen gewählt; Auto folgt dem Browser
- **Einstellungen zum Mitnehmen**: Die Einstellungen dieses Browsers in eine Datei exportieren und in einem anderen importieren oder die Einstellungen prüfen, die ein Coding-Agent mit `termote settings propose` vorschlägt — siehe [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **GPU-Terminal**: Das Terminal wird mit WebGL2 gezeichnet, wenn das Gerät eine GPU hat; so bleiben auch große Ausgaben flüssig
- **Verbindungsanzeige**: Echtzeit-Serverstatus mit automatischer Trennungserkennung
- **Update-Prüfung**: Automatische Benachrichtigung über neue Versionen von GitHub Releases
- **PWA**: Auf dem Homescreen installierbar, offline-fähig
- **Persistente Sessions**: tmux hält Sessions am Leben
- **Einklappbare Seitenleiste**: Desktop-Oberfläche mit ein-/ausschaltbarer Session-Seitenleiste
- **Desktop-App** (Windows, macOS, Linux; noch nicht codesigniert): Termote in einem eigenen Fenster, das keinen Web-Port braucht (`termote start --web=false`), mit nativen Benachrichtigungen und unter Windows einem Termote in WSL als Ziel — siehe [Desktop-App](https://termote.ohnice.app/installation/desktop/)
- **Vollbildmodus**: Immersives Terminal-Erlebnis
- **Läuft als Dienst**: `termote start` registriert einen Benutzerdienst (systemd, launchd, geplante Aufgabe), der bei der Anmeldung startet
- **Konfigurationsspeicherung**: `termote start` speichert seine Optionen, vom Passwort wird nur ein argon2id-Hash gespeichert

## Screenshots

**[Demo ausprobieren](https://termote.ohnice.app/demo/)**: die echte App im Browser, auf dem Handy oder am Desktop, mit erfundenen Daten und ohne Installation.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat und Changes auf dem Handy" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Sitzungsverlauf, OpenCode und Machines auf dem Handy" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="Die Desktop-App unter Windows: Chat in einem eigenen Fenster" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Der Plan: Fragen, die auf Sie warten, ein verpasster Zeitplan und die Jobs nach Status" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Die Oberflächenstile Neutral, Terminal und Native, hell und dunkel" width="720" />
</p>

## Architektur

```mermaid
flowchart TB
    subgraph Client["Client (Mobil/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Gestensteuerung"]
        Keyboard["Virtuelle Tastatur"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Statische Dateien"]
        Stream["Terminal-WebSocket /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Host-Allowlist + Origin/CSRF-Schutz"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Mux-Backend (tmux/psmux, Herdr, Zellij oder herdr-core)"]
        Mux["Mux-Schnittstelle"]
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

Termote streamt das Terminal selbst (PTY unter Unix, ConPTY unter Windows) an xterm.js in der PWA; einen separaten Terminalprozess, an den weitergeleitet werden müsste, gibt es nicht mehr. Das vollständige Schutzmodell für Anfragen beschreibt [`docs/system-architecture.md`](docs/system-architecture.md).

## Schnellstart

> 📖 **Neu bei Termote?** Schau dir die [Erste-Schritte-Anleitung](docs/getting-started.md) für eine vollständige Anleitung mit Beispielen an.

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

Eine Homebrew-Installation wird mit brew aktualisiert, nicht mit `termote update`: `brew upgrade termote && termote restart`. Entfernen mit `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Mit einem Coding-Agent:** Füge den Prompt aus [Install with an agent](https://termote.ohnice.app/installation/agent/) in Claude Code, Codex oder einen anderen Agent ein. Er folgt [`agents.md`](https://termote.ohnice.app/agents.md), prüft, ob der Server antwortet, und überlässt dir das Passwort.

Der Installer braucht nur `curl`, `tar` und `sha256sum`/`shasum` (unter Windows PowerShell), weder sudo noch Administratorrechte. Er prüft die Prüfsumme des Archivs, installiert den Befehl `termote` und startet nichts. `termote start` speichert die Optionen, erzeugt beim ersten Mal ein Passwort (einmal ausgegeben, nur in einem Terminal; Termote speichert nur seinen Hash, vergessen? `termote restart --fresh` setzt ein neues), registriert den Dienst und startet ihn. Danach `http://127.0.0.1:7680` öffnen (Windows: `http://127.0.0.1:7690`).

Vorher muss ein Terminal-Backend installiert sein, in der Reihenfolge, die Termote bevorzugt: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 oder neuer, nur nativ), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; unter Windows psmux, `winget install psmux`) oder [Zellij](https://zellij.dev/documentation/installation) 0.45.0 oder neuer (Linux, macOS). Unter Windows auf ARM steht Herdr an erster Stelle, da es herdr-core dort nicht gibt. Der erste `start` nimmt ein bereits laufendes herdr-core oder Herdr, sonst das erste installierte, und fragt in einem Terminal, wenn es mehrere gibt; später ändern Sie es mit `termote restart --mux <backend>`.

### Häufige Optionen

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Die Optionen werden gespeichert: Ein nicht angegebenes Flag behält seinen gespeicherten Wert, und ein boolesches Flag wird mit `=false` ausgeschaltet (`termote start --lan=false`). Die Flags sind auf jedem Betriebssystem gleich, auch in PowerShell.

### Befehle für den Alltag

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

`update` wechselt zur neuen Version, startet den Dienst neu und wechselt zurück, falls die neue Version nicht hochkommt. `uninstall` behält die Konfiguration (`~/.config/termote`) und die Logs (`~/.local/state/termote`) und gibt beide Pfade aus; `uninstall --purge` entfernt sie ebenfalls.

## Installation

### Version festlegen

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Ohne `TERMOTE_VERSION` nimmt der Installer das neueste stabile Release (1.0 oder neuer) und lässt eine vorhandene Installation unverändert. Mit der Variable wird diese Version neben der aktuellen installiert und zur aktiven Version; so lässt sich auch eine defekte Installation reparieren. Eine Vorabversion (`X.Y.Z-rc.N`) wird nur installiert, wenn sie so genannt wird (oder mit `termote update --version`), und erst, wenn sie veröffentlicht ist; siehe den [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Container-Modus

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` startet `ghcr.io/lamngockhuong/termote` in der Version des installierten `termote`, mit podman (bevorzugt) oder docker, auf Port 7680, wobei `~/termote-workspace` unter `/workspace` eingebunden wird. Es akzeptiert `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` und `--build` (nur in einem Checkout); diese werden getrennt von den Optionen von `start` gespeichert, Benutzername und Passwort teilt es mit dem nativen Server. Docker startet den Container nach einem Neustart wieder; rootless Podman hat dafür keinen Daemon, deshalb dort als Quadlet-Unit ausführen.

> **Sicherheitshinweis**: `$HOME` nicht direkt einbinden — sensible Verzeichnisse wie `.ssh`, `.gnupg` wären im Container zugänglich. Stattdessen gezielt Projektverzeichnisse einbinden.

### Docker ohne die CLI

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

| Umgebungsvariable | Beschreibung                                                                                                     |
| ----------------- | ---------------------------------------------------------------------------------------------------------------- |
| `TERMOTE_USER`    | Benutzername für Basic Auth (Standard: `admin`)                                                                  |
| `TERMOTE_PASS`    | Passwort für Basic Auth (Standard: automatisch erzeugt, gespeichert in `/home/termote/.config/termote/password`) |
| `NO_AUTH`         | Auf `true` setzen, um die Authentifizierung abzuschalten                                                         |

### Desktop-App

Die Desktop-App (Windows, macOS, Linux) wird separat von der [Download-Seite](https://termote.ohnice.app/download/) heruntergeladen (alle Dateien und ihre Prüfsummen stehen auf der [Release-Seite](https://github.com/lamngockhuong/termote/releases)): Die Installer und `termote update` installieren oder aktualisieren sie nie. Sie braucht den nativen Server auf demselben Rechner und erreicht ihn über `termote desktop-link` statt über das Netzwerk, sodass der Web-Port aus bleiben kann:

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Sie ist noch nicht codesigniert, daher warnen macOS Gatekeeper und Windows SmartScreen beim ersten Öffnen: Prüfen Sie die Datei zuerst mit ihrer `.sha256`, dann klicken Sie in Systemeinstellungen → Datenschutz & Sicherheit auf `Open Anyway` bzw. auf `More info` → `Run anyway`. Unter Windows erreicht sie auch ein Termote in einer WSL-Distribution (`Termote → Target → WSL: <distro>`). Details unter [Desktop-App](https://termote.ohnice.app/installation/desktop/).

### Aus dem Quellcode bauen

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` baut die PWA und bettet sie in `server/termote` ein; dafür werden Go, Node.js und pnpm benötigt. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) führt nur einen Checkout aus: Es baut das Entwicklungs-Binary neu, wenn eine Quelle neuer ist, und startet es mit denselben Argumenten. `termote update` verweigert die Ausführung in einem Checkout; dort `git pull && make build` verwenden.

### Upgrade von 0.x

Ein Upgrade von 0.x gibt es nicht: 1.0 wird an einem neuen Ort installiert und liest die 0.x-Konfiguration nicht. 0.x wie in der [archivierten 0.x-Dokumentation](https://termote.ohnice.app/0.x/) beschrieben deinstallieren und dann 1.0 mit den obigen Befehlen installieren.

## Bereitstellungsmodi

```mermaid
flowchart LR
    subgraph Container["Container-Modus"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (streamt das Terminal selbst)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Native-Modus"]
        direction TB
        N1["Hostsystem"] --> N2["Termote :7680 (streamt das Terminal selbst)"] --> N3["tmux/psmux, Herdr, Zellij oder herdr-core + Host-Tools"]
    end

    User["Benutzer"] --> Container & Native
```

| Modus     | Befehl                 | Anwendungsfall                      | Plattform             |
| --------- | ---------------------- | ----------------------------------- | --------------------- |
| Nativ     | `termote start`        | Zugriff auf Host-Tools (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Isolierte Umgebung                  | macOS, Linux, Windows |

Der native Server läuft als Benutzerdienst: unter Linux als systemd-User-Unit (als abgelöster Prozess, wo es kein systemd für Benutzer gibt, etwa WSL2 ohne systemd), unter macOS als launchd-Agent, unter Windows als geplante Aufgabe bei der Anmeldung.

### Optionen von `start`

| Flag                              | Beschreibung                                                                                                                                                                                                                                      |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (Standard: 7680, Windows: 7690)                                                                                                                                                                                                              |
| `--lan[=false]`                   | Auf allen Schnittstellen lauschen (Standard: nur localhost)                                                                                                                                                                                       |
| `--tailscale <host[:port]>`       | Über Tailscale HTTPS veröffentlichen (Standardport 443)                                                                                                                                                                                           |
| `--no-tailscale`                  | Veröffentlichung über Tailscale beenden                                                                                                                                                                                                           |
| `--cloudflare <host>`             | Hostname eines Cloudflare Tunnels, den Sie selbst betreiben; warnt, wenn Cloudflare Access nicht davorgeschaltet ist                                                                                                                              |
| `--no-cloudflare`                 | Den Cloudflare-Hostnamen vergessen                                                                                                                                                                                                                |
| `--proxy-client-header <name>`    | Header, in den ein Proxy die Adresse des Clients schreibt (Standard mit `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                       |
| `--no-proxy-client-header`        | Diesen Header nicht mehr auswerten                                                                                                                                                                                                                |
| `--no-auth[=false]`               | Basis-Authentifizierung deaktivieren                                                                                                                                                                                                              |
| `--mux <tmux\|herdr\|zellij\|hc>` | Terminal-Backend (Standard: das gespeicherte; beim ersten Mal ein laufendes hc oder herdr, sonst das erste installierte von hc, herdr, tmux, zellij; mit `--no-auth` hc und herdr nur mit ihrem Allow-Flag; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Zusätzlichen Wert für den Host-Header erlauben (mehrfach angebbar; keine Wildcards, siehe Sicherheitshinweise)                                                                                                                                    |
| `--remove-host <name>`            | Einen erlaubten Host-Namen entfernen (mehrfach angebbar)                                                                                                                                                                                          |
| `--allow-local-user <name>`       | Einem anderen Betriebssystem-Benutzer dieses Rechners die Verbindung erlauben, z. B. einem Reverse Proxy (mehrfach angebbar; Linux, Windows)                                                                                                      |
| `--remove-local-user <name>`      | Diesem Benutzer die Verbindung nicht mehr erlauben (mehrfach angebbar)                                                                                                                                                                            |
| `--allow-path <dir>`              | Einen Ordner in Files unter Places anbieten (mehrfach angebbar)                                                                                                                                                                                   |
| `--remove-path <dir>`             | Einen erlaubten Ordner entfernen (mehrfach angebbar)                                                                                                                                                                                              |
| `--allow-herdr-no-auth`           | Zusammen mit `--mux herdr --no-auth` erforderlich                                                                                                                                                                                                 |
| `--allow-hc-no-auth`              | Zusammen mit `--mux hc --no-auth` erforderlich                                                                                                                                                                                                    |
| `--user <name>`                   | Login-Benutzername (Standard: `admin`; mit dem Container geteilt)                                                                                                                                                                                 |
| `--fresh`                         | Neues Passwort setzen                                                                                                                                                                                                                             |

### Mit Tailscale HTTPS

Nutzt `tailscale serve` für automatisches HTTPS (keine manuelle Zertifikatsverwaltung):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

Die Zuordnung wird bei jedem Start des Servers angewendet. `stop`, `start --no-tailscale` und `uninstall` entfernen nur die eigene Zuordnung von Termote.

## Plattformunterstützung

| Plattform | Container | Native | Installer     |
| --------- | --------- | ------ | ------------- |
| Linux     | ✓         | ✓      | `install.sh`  |
| macOS     | ✓         | ✓      | `install.sh`  |
| Windows   | ✓         | ✓      | `install.ps1` |

> **Windows-Unterstützung**: Der Container-Modus erfordert Docker Desktop oder Podman Desktop, der Native-Modus erfordert ein Terminal-Backend: [herdr-core](https://herdr.dev/core/) (nicht auf ARM), [Herdr](https://herdr.dev/#install) oder [psmux](https://github.com/psmux/psmux) (tmux-kompatibler Terminal-Multiplexer für Windows), installiert mit `winget install psmux`.

## Mobile Nutzung

| Aktion                 | Geste                       |
| ---------------------- | --------------------------- |
| Abbrechen/Unterbrechen | Nach links wischen (Ctrl+C) |
| Tab-Vervollständigung  | Nach rechts wischen         |
| Nach unten scrollen    | Nach oben wischen           |
| Nach oben scrollen     | Nach unten wischen          |
| Einfügen               | Lange drücken               |
| Schriftgröße           | Zusammen-/Auseinanderziehen |

Die virtuelle Toolbar bietet: Tab, Esc, Ctrl, Shift, Pfeiltasten und gängige Tastenkombinationen. Unterstützt Ctrl+Shift-Kombinationen (Einfügen, Kopieren). Wechsel zwischen minimal und erweitert für zusätzliche Tasten (Home, End, Delete, usw.).

## Projektstruktur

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

## Entwicklung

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

**Manuelles Testen:** Siehe [Selbsttest-Checkliste](docs/self-test-checklist.md)

## Fehlerbehebung

### Session bleibt nicht erhalten

- tmux prüfen: `tmux ls`
- Termote verbindet sich über `tmux new-session -A` (attach-or-create)

### WebSocket-Fehler

- termote-Logs prüfen: `termote container logs` (Container) oder `termote logs server` (nativ)
- Der Terminal-WebSocket ist `/api/mux/stream` und wird von Termote selbst bereitgestellt – einen separaten Terminalprozess zum Prüfen gibt es nicht

### Probleme mit der mobilen Tastatur

- Sicherstellen, dass das Viewport-Meta-Tag vorhanden ist
- Auf einem echten Gerät testen, nicht im Emulator

### Native-Modus: Server startet nicht

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Sicherheitshinweise

- **Standard: nur localhost** - nicht im LAN erreichbar, es sei denn das Flag `--lan` wird verwendet
- **Basic Auth standardmäßig aktiviert** - `--no-auth` verwenden, um für lokale Entwicklung zu deaktivieren; das Passwort erzeugt der erste `termote start` und speichert nur seinen argon2id-Hash
- **Host-Allowlist** - Anfragen mit unbekanntem `Host`-Header werden abgelehnt (Schutz vor DNS-Rebinding); vertrauenswürdige Namen mit `--allow-host` hinzufügen, eine Wildcard zum Abschalten der Prüfung gibt es nicht
- **Origin/CSRF-Schutz** - zustandsändernde `/api/mux/*`-Anfragen und der WebSocket `/api/mux/stream` lehnen Cross-Site-Werte in `Sec-Fetch-Site`/`Origin` ab und verlangen ein einmal verwendbares Stream-Token vom selben Ursprung
- **Integrierter Brute-Force-Schutz** - Rate-Limiting (5 Fehlversuche/Min. pro IP, 20/Min. pro IPv6-/64)
- **Herdr-Backend** - legt alle Herdr-Workspaces des Hosts offen, daher wird `--mux herdr --no-auth` abgelehnt, sofern nicht zusätzlich `--allow-herdr-no-auth` angegeben ist
- **Zellij-Backend** - legt jede laufende Zellij-Sitzung des Benutzers offen, wie tmux (kein zusätzlicher `--no-auth`-Schutz); Tasten und Chat-Nachrichten erreichen ein Pane nur über das Terminal eines Termote-Zellij-Clients, nie über Prozessargumente, die andere lokale Benutzer lesen könnten
- **herdr-core-Backend** - herdr-core hat keine eigene Anmeldung, daher wird `--mux hc --no-auth` abgelehnt, sofern nicht zusätzlich `--allow-hc-no-auth` angegeben ist, und `container up --mux hc` wird abgelehnt
- **Keine Geheimnisse in Dienstdateien** - die systemd-Unit, der launchd-Agent und die geplante Aufgabe enthalten nie das Passwort
- HTTPS (Tailscale) für Produktion verwenden
- Auf vertrauenswürdige Netzwerke/VPN beschränken
- Was ein angemeldetes oder gekoppeltes Gerät tun kann und was zu tun ist, wenn eines verloren geht: [Sicherheitsmodell](docs/security-model.md)

## Andere Projekte

| Projekt                                        | Beschreibung                                                                                                                         |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| [AI Team Kit](https://atk.khuong.dev/)         | Skills für Claude Code, Cursor und Codex, die die Arbeit eines Projektteams von der Anforderung bis zum Release begleiten            |
| [GitHub Flex](https://github-flex.ohnice.app/) | Cross-Browser-Erweiterung (Chrome & Firefox), die die GitHub-Oberfläche mit Produktivitätsfunktionen erweitert                       |
| [TabRest](https://tabrest.ohnice.app/)         | Chrome-Erweiterung, die inaktive Tabs automatisch entlädt, um Speicher freizugeben                                                   |
| [Specpin](https://specpin.ohnice.app/)         | Heftet lebende, Git-versionierte Business-Spezifikationen an die Elemente deiner laufenden Web-UI (Browser-Erweiterung + Go-Sidecar) |

## Lizenz

MIT
