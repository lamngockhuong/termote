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

Controla remotamente herramientas CLI (Claude Code, Codex, OpenCode, cualquier terminal) desde móvil/escritorio vía PWA.

> [!NOTE]
> Termote 1.0 no actualiza una instalación 0.x. Desinstala 0.x como se describe en la
> [documentación archivada de 0.x](https://termote.ohnice.app/0.x/) y luego instala 1.0
> con los comandos de [Inicio Rápido](#inicio-rápido).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇫🇷 [Français](README.fr.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Mira Termote en un minuto (vídeo)" width="720" /></a>
</p>

## Características

- **Cambio de sesiones**: Múltiples sesiones tmux con crear/editar/eliminar
- **Pestañas de sesiones**: Barra de pestañas horizontal para cambiar rápidamente entre ventanas
- **Backend Herdr** (nativo o en el contenedor): controla workspaces de Herdr en lugar de tmux, con insignias de estado del agente de código en cada panel — ver [Instalación nativa](https://termote.ohnice.app/installation/native/)
- **Vista Chat**: lee y responde como un chat a un panel que ejecuta Claude Code, Codex (iniciado con `--no-daemon`) u OpenCode 2, con sugerencias de comandos slash, respuestas a diálogos, texto del chat citado en la respuesta y los subagentes en ejecución, con la conversación de cada subagente a un toque — ver [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **Historial de sesiones**: lista las sesiones de Claude Code, Codex y OpenCode que se ejecutaron en la carpeta de un panel, lee una, reanúdala en una pestaña nueva o bifurca una que esté en ejecución — ver [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Tokens y coste**: los tokens y el coste estimado de cada sesión de agente, con totales diarios — ver [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **Archivos que cambió una sesión**: los archivos que editó una sesión de agente, listados en Changes y en el historial de sesiones; cada uno abre su diff — ver [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Vistas Files y Changes**: explora el directorio de un panel y sus cambios de git, con vista previa de Markdown, en todos los backends, incluido psmux en Windows — ver [Files and Changes](https://termote.ohnice.app/usage/files/)
- **Cola de mensajes y enlaces a archivos en Chat**: deja un mensaje en cola mientras el agente trabaja; toca una ruta de archivo que escribió el agente para abrirlo en Files, en su línea
- **Revisión y staging**: comenta líneas en Changes y Files y envía la revisión a un agente; haz stage, unstage o descarta un cambio por archivo o por hunk
- **Vista previa y edición en Files**: PDF, .xlsx y .docx en solo lectura; abre y guarda archivos Shift-JIS, EUC-JP y UTF-16; edita Markdown junto a una vista previa en vivo
- **Open in Windows** (WSL): copia la ruta de Windows de un archivo, o abre un archivo o una carpeta con su programa de Windows, cuando el servidor se ejecuta en WSL
- **Places**: ofrece en Files una carpeta fuera del panel con `termote start --allow-path <dir>` — ver [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks**: ejecuta los scripts de `package.json` y los targets del Makefile de un panel, y envía una ejecución fallida a un agente — ver [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktrees**: abre un worktree de git como un grupo propio, desde una rama nueva o existente (Herdr, tmux, Zellij, herdr-core, psmux) — ver [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Ventanas propias** (escritorio): abre un archivo, un diff, una pestaña, un panel o la vista general en su propia ventana
- **Imágenes adjuntas**: envía una imagen desde el móvil a la terminal o a un mensaje de la vista Chat, para que el agente la lea por su ruta; una imagen pegada en Claude Code, Codex u OpenCode se vuelve a abrir desde la vista Chat
- **Backend Zellij** (Linux, macOS o en el contenedor): controla tus sesiones, pestañas y paneles de Zellij en lugar de tmux (Zellij 0.45.0 o posterior), elegido con `--mux zellij` — ver [Instalación nativa](https://termote.ohnice.app/installation/native/)
- **Backend herdr-core** (nativo, cualquier SO): muestra los espacios, pestañas y paneles que muestra la app herdr, como un cliente más de herdr-core (`hc` 0.1.16 o posterior), elegido con `--mux hc` — ver [Backend herdr-core](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines**: observa y controla los agentes de tus otros equipos desde un solo Termote, por SSH con una clave que allí solo puede llegar a Termote (`termote machine add <alias>`) — ver [Machines](https://termote.ohnice.app/usage/machines/)
- **Orquestador**: una sesión de Claude Code o Codex que coordina los agentes de tus otros paneles: su estado, una tarea para uno de ellos, su respuesta, sus diálogos, un agente nuevo en su propio worktree (`termote agents`) — ver [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Su skill viene con Termote (`termote skills install`) o como plugin desde [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` en Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` en Codex); instala solo una de las dos
- **Plan y trabajos**: lo que el orquestador reparte, como trabajos con prioridad, los trabajos a los que esperan y un workspace, sus pull requests y checks de CI (los fallidos se reenvían al agente), y un cierre que cierra la pestaña y borra el worktree cuando das el visto bueno (`termote agents job ...`) — ver [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Preguntas para ti**: el orquestador registra lo que te pregunta (`termote agents ask add`); responde o descarta cada una desde la pestaña **Plan** o desde el chat del orquestador que preguntó, en este Termote o en el de una máquina; los trabajos cuyo agente espera en un diálogo aparecen en **Waiting for you** — ver [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Automatización**: Termote inicia por sí mismo los trabajos que aprobaste, uno a la vez mientras la máquina tenga margen, y crea trabajos a partir de programaciones cron y de pull requests abiertos en tus repositorios (Settings → Automation, desactivado por defecto) — ver [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Alertas en otros servicios**: el servidor también envía sus alertas a ntfy, Slack, Discord, Telegram o como JSON a cualquier URL, aun con la app cerrada — ver [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Plugin de Herdr**: abre en Termote el panel de Herdr enfocado, muestra su enlace como código QR para el móvil e inicia o detiene el servidor, sin salir de Herdr — ver [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Optimizado para móvil**: Teclado virtual (Tab/Ctrl/Shift/flechas, expandible)
- **Soporte de gestos**: Deslizar para Ctrl+C, Tab, desplazamiento
- **Historial de comandos**: Recuperar comandos enviados previamente con búsqueda
- **Acciones rápidas**: La tecla ⋯ fijada al final de la barra móvil muestra una fila Actions con operaciones comunes (clear, cancel, exit)
- **Estilos de interfaz**: Neutral, Terminal o Native, elegidos en Ajustes, independientes del tema claro/oscuro, con un color de acento común a todos
- **Idioma de la interfaz**: inglés o vietnamita, elegido en Ajustes; Auto sigue al navegador
- **Ajustes para llevar**: exporta los ajustes de este navegador a un archivo e impórtalos en otro, o revisa los ajustes que propone un agente de programación con `termote settings propose` — ver [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **Terminal con GPU**: el terminal se dibuja con WebGL2 cuando el dispositivo tiene GPU, lo que mantiene fluidas las salidas grandes
- **Indicador de conexión**: Estado del servidor en tiempo real con detección automática de desconexión
- **Verificador de actualizaciones**: Notificación automática de nuevas versiones desde GitHub releases
- **PWA**: Instalable en la pantalla de inicio, funciona sin conexión
- **Sesiones persistentes**: tmux mantiene las sesiones activas
- **Barra lateral plegable**: Interfaz de escritorio con barra lateral de sesiones activable
- **App de escritorio** (Windows, macOS, Linux; aún sin firma de código): Termote en una ventana propia que no necesita puerto web (`termote start --web=false`), con notificaciones nativas y, en Windows, un Termote dentro de WSL como destino — ver [App de escritorio](https://termote.ohnice.app/installation/desktop/)
- **Modo pantalla completa**: Experiencia de terminal inmersiva
- **Se ejecuta como servicio**: `termote start` registra un servicio de usuario (systemd, launchd, tarea programada) que arranca al iniciar sesión
- **Persistencia de configuración**: `termote start` guarda sus opciones, y de la contraseña solo guarda un hash argon2id

## Capturas de Pantalla

**[Prueba la demo](https://termote.ohnice.app/demo/)**: la app real en tu navegador, en un móvil o en un escritorio, con datos ficticios y sin instalar nada.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat y Changes en el móvil" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Historial de sesiones, OpenCode y Machines en el móvil" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="La app de escritorio en Windows: el Chat en su propia ventana" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="El Plan: preguntas que te esperan, una programación perdida y los trabajos por estado" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Los estilos de interfaz Neutral, Terminal y Native, en claro y oscuro" width="720" />
</p>

## Arquitectura

```mermaid
flowchart TB
    subgraph Client["Cliente (Móvil/Escritorio)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Controles por Gestos"]
        Keyboard["Teclado Virtual"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Static Files"]
        Stream["WebSocket de terminal /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Lista de hosts permitidos + protección Origin/CSRF"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Backend Mux (tmux/psmux, Herdr, Zellij o herdr-core)"]
        Mux["Interfaz Mux"]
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

Termote transmite el terminal por sí mismo (PTY en Unix, ConPTY en Windows) a xterm.js dentro de la PWA; ya no hay un proceso de terminal aparte al que hacer proxy. El modelo completo de protección de peticiones está en [`docs/system-architecture.md`](docs/system-architecture.md).

## Inicio Rápido

> 📖 **¿Nuevo en Termote?** Consulta la [Guía de Inicio](docs/getting-started.md) para un recorrido completo con ejemplos.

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

Una instalación con Homebrew se actualiza con brew, no con `termote update`: `brew upgrade termote && termote restart`. Se elimina con `termote uninstall && brew uninstall termote`.

**Windows (PowerShell):**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Con un agente de programación:** pega el prompt de [Install with an agent](https://termote.ohnice.app/installation/agent/) en Claude Code, Codex u otro agente. Sigue [`agents.md`](https://termote.ohnice.app/agents.md), comprueba que el servidor responde y te deja a ti la contraseña.

El instalador solo necesita `curl`, `tar` y `sha256sum`/`shasum` (PowerShell en Windows), sin sudo ni permisos de administrador. Verifica el checksum del archivo, instala el comando `termote` y no inicia nada. `termote start` guarda las opciones, crea una contraseña la primera vez (se muestra una sola vez, y solo en una terminal; Termote guarda solo su hash, así que si la olvidas, `termote restart --fresh` crea una nueva), registra el servicio y lo inicia. Abre `http://127.0.0.1:7680` (Windows: `http://127.0.0.1:7690`).

Antes hay que instalar un backend de terminal, en el orden que prefiere Termote: [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 o posterior, solo nativo), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux`; en Windows psmux, `winget install psmux`) o [Zellij](https://zellij.dev/documentation/installation) 0.45.0 o posterior (Linux, macOS). En Windows sobre ARM, Herdr va primero: allí no hay versión de herdr-core. El primer `start` usa un herdr-core o Herdr que ya esté en ejecución o, si no, el primero instalado, y, en una terminal, pregunta cuando hay varios; cámbialo después con `termote restart --mux <backend>`.

### Opciones comunes

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Las opciones se guardan: un flag que no se indica conserva su valor guardado, y un booleano se desactiva con `=false` (`termote start --lan=false`). Los flags son los mismos en todos los sistemas, PowerShell incluido.

### Comandos habituales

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

`update` cambia a la nueva versión, reinicia el servicio y vuelve a la anterior si la nueva no arranca. `uninstall` conserva la configuración (`~/.config/termote`) y los logs (`~/.local/state/termote`) y muestra ambas rutas; `uninstall --purge` también los elimina.

## Instalación

### Fijar una versión

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Sin `TERMOTE_VERSION`, el instalador toma la release estable más reciente (1.0 o posterior) y no toca una instalación existente. Con ella, esa versión se instala junto a la actual y pasa a ser la versión activa, lo que también repara una instalación rota. Una pre-release (`X.Y.Z-rc.N`) solo se instala cuando se nombra así (o con `termote update --version`), y solo una vez publicada; ver la [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Modo container

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` ejecuta `ghcr.io/lamngockhuong/termote` en la versión del `termote` instalado, con podman (preferido) o docker, en el puerto 7680 y con `~/termote-workspace` montado en `/workspace`. Acepta `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` y `--build` (solo en un checkout), que se guardan aparte de las opciones de `start`; el usuario y la contraseña se comparten con el servidor nativo. Docker reinicia el container tras un reinicio del sistema; Podman sin root no tiene un daemon que lo haga, así que ejecútalo como unidad Quadlet.

> **Nota de seguridad**: Evita montar `$HOME` directamente — directorios sensibles como `.ssh`, `.gnupg` serían accesibles en el container. Monta directorios de proyecto específicos.

### Docker sin la CLI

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

| Variable de Entorno | Descripción                                                                                                           |
| ------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `TERMOTE_USER`      | Usuario de autenticación básica (por defecto: `admin`)                                                                |
| `TERMOTE_PASS`      | Contraseña de autenticación básica (por defecto: auto-generada, guardada en `/home/termote/.config/termote/password`) |
| `NO_AUTH`           | Establecer a `true` para deshabilitar la autenticación                                                                |

### App de escritorio

La app de escritorio (Windows, macOS, Linux) se descarga aparte desde la [página de descarga](https://termote.ohnice.app/download/) (todos los archivos y sus checksums están en la [página de releases](https://github.com/lamngockhuong/termote/releases)): los instaladores y `termote update` nunca la instalan ni la actualizan. Necesita el servidor nativo en el mismo equipo y llega a él mediante `termote desktop-link` en lugar de la red, así que el puerto web puede quedar apagado:

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Aún no tiene firma de código, así que macOS Gatekeeper y Windows SmartScreen avisan la primera vez que se abre: comprueba primero el archivo con su `.sha256` y luego pulsa `Open Anyway` en Ajustes del Sistema → Privacidad y seguridad, o `More info` → `Run anyway`. En Windows también llega a un Termote dentro de una distribución de WSL (`Termote → Target → WSL: <distro>`). Más detalles en [App de escritorio](https://termote.ohnice.app/installation/desktop/).

### Compilar desde el código fuente

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` compila la PWA y la incrusta en `server/termote`; necesita Go, Node.js y pnpm. `scripts/termote.sh` (Windows: `scripts\termote.ps1`) solo ejecuta un checkout: recompila el binario de desarrollo cuando alguna fuente es más reciente y luego lo ejecuta con los mismos argumentos. `termote update` se niega a ejecutarse en un checkout; usa `git pull && make build`.

### Actualizar desde 0.x

No hay actualización desde 0.x: 1.0 se instala en otro lugar y no lee la configuración de 0.x. Desinstala 0.x como se describe en la [documentación archivada de 0.x](https://termote.ohnice.app/0.x/) y luego instala 1.0 con los comandos anteriores.

## Modos de Despliegue

```mermaid
flowchart LR
    subgraph Container["Modo Container"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (transmite el terminal por sí mismo)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Modo Nativo"]
        direction TB
        N1["Sistema Host"] --> N2["Termote :7680 (transmite el terminal por sí mismo)"] --> N3["tmux/psmux, Herdr, Zellij o herdr-core + Herramientas Host"]
    end

    User["Usuario"] --> Container & Native
```

| Modo      | Comando                | Caso de Uso                             | Plataforma            |
| --------- | ---------------------- | --------------------------------------- | --------------------- |
| Nativo    | `termote start`        | Acceso a herramientas host (claude, gh) | macOS, Linux, Windows |
| Container | `termote container up` | Entorno aislado                         | macOS, Linux, Windows |

El servidor nativo se ejecuta como servicio de usuario: una unidad de usuario de systemd en Linux (un proceso separado donde no hay systemd de usuario, como WSL2 sin systemd), un agente de launchd en macOS y una tarea programada al iniciar sesión en Windows.

### Opciones de `start`

| Flag                              | Descripción                                                                                                                                                                                                                                      |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--port <port>`                   | Puerto (por defecto: 7680, Windows: 7690)                                                                                                                                                                                                        |
| `--lan[=false]`                   | Escuchar en todas las interfaces (por defecto: solo localhost)                                                                                                                                                                                   |
| `--tailscale <host[:port]>`       | Publicar por Tailscale HTTPS (puerto por defecto 443)                                                                                                                                                                                            |
| `--no-tailscale`                  | Dejar de publicar por Tailscale                                                                                                                                                                                                                  |
| `--cloudflare <host>`             | Nombre de host de un Cloudflare Tunnel que ejecutas tú; avisa cuando Cloudflare Access no está delante                                                                                                                                           |
| `--no-cloudflare`                 | Olvidar el nombre de host de Cloudflare                                                                                                                                                                                                          |
| `--proxy-client-header <name>`    | Cabecera en la que un proxy pone la dirección del cliente (por defecto con `--cloudflare`: `CF-Connecting-IP`)                                                                                                                                   |
| `--no-proxy-client-header`        | Dejar de leerla                                                                                                                                                                                                                                  |
| `--no-auth[=false]`               | Deshabilitar autenticación básica                                                                                                                                                                                                                |
| `--mux <tmux\|herdr\|zellij\|hc>` | Backend de terminal (por defecto: el guardado; la primera vez, un hc o herdr en ejecución o, si no, el primero instalado de hc, herdr, tmux, zellij; con `--no-auth`, hc y herdr solo con su opción allow; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Permitir un valor adicional de la cabecera Host (repetible; sin comodines, ver notas de seguridad)                                                                                                                                               |
| `--remove-host <name>`            | Quitar un nombre de Host permitido (repetible)                                                                                                                                                                                                   |
| `--allow-local-user <name>`       | Permitir conectarse a otro usuario del sistema de esta máquina, p. ej. un proxy inverso (repetible; Linux, Windows)                                                                                                                              |
| `--remove-local-user <name>`      | Dejar de permitir que ese usuario se conecte (repetible)                                                                                                                                                                                         |
| `--allow-path <dir>`              | Ofrecer una carpeta en Files, en Places (repetible)                                                                                                                                                                                              |
| `--remove-path <dir>`             | Quitar una carpeta permitida (repetible)                                                                                                                                                                                                         |
| `--allow-herdr-no-auth`           | Obligatorio junto con `--mux herdr --no-auth`                                                                                                                                                                                                    |
| `--allow-hc-no-auth`              | Obligatorio junto con `--mux hc --no-auth`                                                                                                                                                                                                       |
| `--user <name>`                   | Nombre de usuario de acceso (por defecto: `admin`; compartido con el container)                                                                                                                                                                  |
| `--fresh`                         | Establecer una nueva contraseña                                                                                                                                                                                                                  |

### Con Tailscale HTTPS

Usa `tailscale serve` para HTTPS automático (sin gestión manual de certificados):

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

La asignación se aplica cada vez que arranca el servidor. `stop`, `start --no-tailscale` y `uninstall` solo eliminan la asignación propia de Termote.

## Soporte de Plataformas

| Plataforma | Container | Nativo | Instalador    |
| ---------- | --------- | ------ | ------------- |
| Linux      | ✓         | ✓      | `install.sh`  |
| macOS      | ✓         | ✓      | `install.sh`  |
| Windows    | ✓         | ✓      | `install.ps1` |

> **Soporte de Windows**: El modo container requiere Docker Desktop o Podman Desktop; el modo nativo requiere un backend de terminal: [herdr-core](https://herdr.dev/core/) (no en ARM), [Herdr](https://herdr.dev/#install) o [psmux](https://github.com/psmux/psmux) (multiplexor de terminal compatible con tmux para Windows), que se instala con `winget install psmux`.

## Uso en Móvil

| Acción               | Gesto                       |
| -------------------- | --------------------------- |
| Cancelar/interrumpir | Deslizar izquierda (Ctrl+C) |
| Tab completion       | Deslizar derecha            |
| Desplazar abajo      | Deslizar arriba             |
| Desplazar arriba     | Deslizar abajo              |
| Pegar                | Mantener presionado         |
| Tamaño de fuente     | Pellizcar                   |

La barra de herramientas virtual proporciona: Tab, Esc, Ctrl, Shift, teclas de flechas y combinaciones de teclas comunes. Soporta combinaciones Ctrl+Shift (pegar, copiar). Alterna entre modo minimal y expandido para teclas adicionales (Home, End, Delete, etc.).

## Estructura del Proyecto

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

## Desarrollo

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

**Pruebas Manuales:** Ver [Lista de Verificación](docs/self-test-checklist.md)

## Solución de Problemas

### La sesión no persiste

- Verificar tmux: `tmux ls`
- Termote se conecta con `tmux new-session -A` (attach-or-create)

### Errores de WebSocket

- Verificar logs de Termote: `termote container logs` (container) o `termote logs server` (nativo)
- El WebSocket del terminal es `/api/mux/stream` y lo sirve el propio Termote; no hay un proceso de terminal aparte que revisar

### Problemas con el teclado en móvil

- Asegurar que la meta tag de viewport está presente
- Probar en un dispositivo real, no en un emulador

### Modo nativo: el servidor no inicia

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Notas de Seguridad

- **Por defecto: solo localhost** - no se expone a LAN a menos que se use el flag `--lan`
- **Autenticación básica habilitada por defecto** - usa `--no-auth` para deshabilitar en desarrollo local; la contraseña la crea el primer `termote start` y solo se guarda su hash argon2id
- **Lista de hosts permitidos** - se rechazan las peticiones con una cabecera `Host` desconocida (protección contra DNS rebinding); agrega nombres de confianza con `--allow-host`, no existe comodín para desactivar la comprobación
- **Protecciones Origin/CSRF** - las peticiones `/api/mux/*` que cambian estado y el WebSocket `/api/mux/stream` rechazan `Sec-Fetch-Site`/`Origin` de otros sitios y exigen un token de stream de un solo uso y del mismo origen
- **Protección contra fuerza bruta integrada** - limitación de tasa (5 intentos fallidos/min por IP, 20/min por IPv6 /64)
- **Backend Herdr** - expone todos los workspaces de Herdr del host, por eso `--mux herdr --no-auth` se rechaza salvo que también se pase `--allow-herdr-no-auth`
- **Backend Zellij** - expone todas las sesiones de Zellij en ejecución del usuario, como tmux (sin protección `--no-auth` adicional); las teclas y los mensajes del Chat llegan a un panel solo a través del terminal de un cliente Zellij de Termote, nunca por argumentos de proceso que otros usuarios locales podrían leer
- **Backend herdr-core** - herdr-core no tiene login propio, por eso `--mux hc --no-auth` se rechaza salvo que también se pase `--allow-hc-no-auth`, y `container up --mux hc` se rechaza
- **Sin secretos en los archivos de servicio** - la unidad de systemd, el agente de launchd y la tarea programada nunca contienen la contraseña
- Usar HTTPS (Tailscale) para producción
- Restringir a redes de confianza/VPN
- Qué puede hacer un dispositivo con sesión iniciada o emparejado, y qué hacer si se pierde uno: [Modelo de seguridad](docs/security-model.md)

## Otros Proyectos

| Proyecto                                       | Descripción                                                                                                                                         |
| ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | Skills para Claude Code, Cursor y Codex que acompañan el trabajo de un equipo de proyecto desde la solicitud hasta el lanzamiento                   |
| [GitHub Flex](https://github-flex.ohnice.app/) | Extensión multi-navegador (Chrome y Firefox) que mejora la interfaz de GitHub con funciones de productividad                                        |
| [TabRest](https://tabrest.ohnice.app/)         | Extensión de Chrome que descarga automáticamente las pestañas inactivas para liberar memoria                                                        |
| [Specpin](https://specpin.ohnice.app/)         | Fija especificaciones de negocio vivas y versionadas con Git en los elementos de tu interfaz web en ejecución (extensión de navegador + sidecar Go) |

## Licencia

MIT
