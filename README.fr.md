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

Contrôlez à distance des outils CLI (Claude Code, Codex, OpenCode, n'importe quel terminal) depuis mobile/desktop via PWA.

> [!NOTE]
> Termote 1.0 ne met pas à niveau une installation 0.x. Désinstallez 0.x comme décrit dans la
> [documentation archivée de 0.x](https://termote.ohnice.app/0.x/), puis installez 1.0 avec les
> commandes du [Démarrage Rapide](#démarrage-rapide).

> **Termote** = Terminal + Remote
>
> 🇬🇧 [English](README.md) | 🇻🇳 [Tiếng Việt](README.vi.md) | 🇨🇳 [简体中文](README.zh-CN.md) | 🇯🇵 [日本語](README.ja.md) | 🇰🇷 [한국어](README.ko.md) | 🇪🇸 [Español](README.es.md) | 🇧🇷 [Português (BR)](README.pt-BR.md) | 🇩🇪 [Deutsch](README.de.md) | 🇷🇺 [Русский](README.ru.md) | 🇮🇩 [Bahasa Indonesia](README.id.md)

<p align="center">
  <a href="https://termote.ohnice.app/#see-it-in-a-minute"><img src="website/public/video/termote-intro.jpg" alt="Découvrez Termote en une minute (vidéo)" width="720" /></a>
</p>

## Fonctionnalités

- **Changement de session** : Plusieurs sessions tmux avec création/modification/suppression
- **Onglets de session** : Barre d'onglets horizontale pour basculer rapidement entre les fenêtres
- **Backend Herdr** (natif ou dans le conteneur) : pilotez les workspaces Herdr à la place de tmux, avec un badge d'état de l'agent de code sur chaque volet — voir [Installation native](https://termote.ohnice.app/installation/native/)
- **Vue Chat** : lisez un volet qui exécute Claude Code, Codex (lancé avec `--no-daemon`) ou OpenCode 2 comme une conversation et répondez-y, avec des suggestions de commandes slash, des réponses aux boîtes de dialogue, du texte du chat cité dans la réponse et les sous-agents en cours, la conversation de chacun à portée d'un toucher — voir [Agent Chat](https://termote.ohnice.app/usage/agent-chat/)
- **Historique des sessions** : listez les sessions Claude Code, Codex et OpenCode qui ont tourné dans le dossier d'un volet, lisez-en une, reprenez-la dans un nouvel onglet ou créez un fork d'une session en cours — voir [Resuming an Old Session](https://termote.ohnice.app/usage/agent-chat/#resuming-an-old-session)
- **Tokens et coût** : les tokens et le coût estimé de chaque session d'agent, avec des totaux par jour — voir [Tokens and cost](https://termote.ohnice.app/usage/overview/#tokens-and-cost)
- **Fichiers modifiés par une session** : les fichiers qu'une session d'agent a modifiés, listés dans Changes et dans l'historique des sessions ; chacun ouvre son diff — voir [Changes](https://termote.ohnice.app/usage/changes/#files-a-session-changed)
- **Vues Files et Changes** : parcourez le répertoire d'un volet et ses modifications git, avec un aperçu Markdown, sur tous les backends, y compris psmux sous Windows — voir [Files and Changes](https://termote.ohnice.app/usage/files/)
- **File d'attente et liens de fichiers dans le Chat** : mettez un message en attente pendant que l'agent travaille ; touchez un chemin de fichier écrit par l'agent pour l'ouvrir dans Files, à sa ligne
- **Revue et staging** : commentez des lignes dans Changes et Files et envoyez la revue à un agent ; indexez, désindexez ou annulez une modification par fichier ou par hunk
- **Aperçus et édition dans Files** : PDF, .xlsx et .docx en lecture seule ; fichiers Shift-JIS, EUC-JP et UTF-16 ouverts et enregistrés ; Markdown édité à côté d'un aperçu en direct
- **Open in Windows** (WSL) : copiez le chemin Windows d'un fichier, ou ouvrez un fichier ou un dossier avec son programme Windows, quand le serveur tourne sous WSL
- **Places** : proposez dans Files un dossier hors du volet avec `termote start --allow-path <dir>` — voir [Places](https://termote.ohnice.app/usage/files/#places)
- **Tasks** : lancez les scripts `package.json` et les cibles Makefile d'un volet, envoyez une exécution échouée à un agent — voir [Tasks](https://termote.ohnice.app/usage/tasks/)
- **Worktrees** : ouvrez un worktree git comme un groupe à part entière, depuis une branche nouvelle ou existante (Herdr, tmux, Zellij, herdr-core, psmux) — voir [Worktrees](https://termote.ohnice.app/usage/sessions/#worktrees)
- **Fenêtres séparées** (bureau) : ouvrez un fichier, un diff, un onglet, un volet ou la vue d'ensemble dans sa propre fenêtre
- **Pièces jointes image** : envoyez une image depuis le téléphone vers le terminal ou dans un message de la vue Chat, pour que l'agent la lise par son chemin ; une image collée dans Claude Code, Codex ou OpenCode se rouvre depuis la vue Chat
- **Backend Zellij** (Linux, macOS ou dans le conteneur) : pilotez vos sessions, onglets et volets Zellij à la place de tmux (Zellij 0.45.0 ou plus récent), choisi avec `--mux zellij` — voir [Installation native](https://termote.ohnice.app/installation/native/)
- **Backend herdr-core** (natif, tout OS) : affichez les espaces, onglets et volets que montre l'app herdr, en tant que client de plus de herdr-core (`hc` 0.1.16 ou plus récent), choisi avec `--mux hc` — voir [Backend herdr-core](https://termote.ohnice.app/installation/native/#herdr-core-backend)
- **Machines** : surveillez et pilotez les agents de vos autres ordinateurs depuis un seul Termote, via SSH avec une clé qui ne peut atteindre que Termote sur ces machines (`termote machine add <alias>`) — voir [Machines](https://termote.ohnice.app/usage/machines/)
- **Orchestrateur** : une session Claude Code ou Codex qui coordonne les agents de vos autres volets : leur état, une tâche pour l'un d'eux, sa réponse, ses boîtes de dialogue, un nouvel agent dans son propre worktree (`termote agents`) — voir [Orchestrator](https://termote.ohnice.app/usage/orchestrator/). Son skill est fourni avec Termote (`termote skills install`) ou en plugin depuis [termote-plugins](https://github.com/lamngockhuong/termote-plugins) (`/plugin marketplace add lamngockhuong/termote-plugins` dans Claude Code, `codex plugin marketplace add lamngockhuong/termote-plugins` dans Codex) ; n'installez que l'un des deux
- **Plan et jobs** : le travail que l'orchestrateur distribue, sous forme de jobs avec une priorité, les jobs qu'ils attendent et un workspace, leurs pull requests et checks CI (ceux en échec renvoyés à l'agent), et une fin qui ferme l'onglet et supprime le worktree après votre accord (`termote agents job ...`) — voir [Orchestrator](https://termote.ohnice.app/usage/orchestrator/)
- **Questions pour vous** : l'orchestrateur enregistre ce qu'il vous demande (`termote agents ask add`) ; répondez à chaque question ou écartez-la depuis l'onglet **Plan** ou le chat de l'orchestrateur qui l'a posée, sur ce Termote ou celui d'une machine ; les jobs dont l'agent attend sur une boîte de dialogue apparaissent sous **Waiting for you** — voir [Orchestrator](https://termote.ohnice.app/usage/orchestrator/#questions-waiting-on-you)
- **Automatisation** : Termote lance lui-même les jobs que vous avez approuvés, un à la fois tant que la machine a de la marge, et crée des jobs à partir de plannings cron et des pull requests ouvertes sur vos dépôts (Settings → Automation, désactivé par défaut) — voir [Start jobs on their own](https://termote.ohnice.app/usage/orchestrator/#start-jobs-on-their-own)
- **Alertes ailleurs** : le serveur envoie aussi ses alertes vers ntfy, Slack, Discord, Telegram ou en JSON vers n'importe quelle URL, même quand l'app est fermée — voir [Also send to](https://termote.ohnice.app/usage/settings/#also-send-to)
- **Plugin Herdr** : ouvrez dans Termote le volet Herdr actif, affichez son lien en QR code pour un téléphone, démarrez ou arrêtez le serveur, sans quitter Herdr — voir [Herdr Plugin](https://termote.ohnice.app/usage/herdr-plugin/)
- **Adapté au mobile** : Barre d'outils clavier virtuel (Tab/Ctrl/Shift/flèches, extensible)
- **Support des gestes** : Balayage pour Ctrl+C, Tab, défilement
- **Historique des commandes** : Rappel des commandes envoyées avec recherche
- **Actions rapides** : La touche ⋯ épinglée au bout de la barre mobile affiche une ligne Actions d'opérations courantes (clear, cancel, exit)
- **Styles d'interface** : Neutral, Terminal ou Native, choisis dans les Réglages, indépendants du thème clair/sombre, avec une couleur d'accent commune à tous
- **Langue de l'interface** : anglais ou vietnamien, choisie dans les Réglages ; Auto suit le navigateur
- **Réglages à emporter** : exportez les réglages de ce navigateur dans un fichier et importez-les dans un autre, ou examinez les réglages qu'un agent de code propose avec `termote settings propose` — voir [Settings](https://termote.ohnice.app/usage/settings/#export-and-import)
- **Terminal GPU** : le terminal est dessiné avec WebGL2 quand l'appareil dispose d'un GPU, ce qui garde fluides les sorties volumineuses
- **Indicateur de connexion** : Statut du serveur en temps réel avec détection automatique de déconnexion
- **Vérification des mises à jour** : Notification automatique de nouvelle version depuis les releases GitHub
- **PWA** : Installable sur l'écran d'accueil, utilisable hors ligne
- **Sessions persistantes** : tmux maintient les sessions actives
- **Barre latérale repliable** : Interface desktop avec barre latérale de sessions activable
- **Application desktop** (Windows, macOS, Linux ; pas encore signée) : Termote dans sa propre fenêtre, sans port web (`termote start --web=false`), avec des notifications natives et, sous Windows, un Termote dans WSL comme cible — voir [Application desktop](https://termote.ohnice.app/installation/desktop/)
- **Mode plein écran** : Expérience terminal immersive
- **Fonctionne comme un service** : `termote start` enregistre un service utilisateur (systemd, launchd, tâche planifiée) qui démarre à l'ouverture de session
- **Persistance de la configuration** : `termote start` enregistre ses options, et ne garde du mot de passe qu'un hash argon2id

## Captures d'Écran

**[Essayer la démo](https://termote.ohnice.app/demo/)** : la vraie app dans votre navigateur, sur un téléphone ou un ordinateur, avec des données fictives et sans installation.

<p align="center">
  <img src="docs/images/screenshots/phones.png" alt="Terminal, Chat et Changes sur un téléphone" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/agents.png" alt="Historique des sessions, OpenCode et Machines sur un téléphone" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop.png" alt="Desktop: Chat and Changes on Herdr" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/desktop-app.png" alt="L'application de bureau sous Windows : le Chat dans sa propre fenêtre" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/plan.png" alt="Le Plan : les questions qui vous attendent, un planning manqué et les jobs par état" width="720" />
</p>

<p align="center">
  <img src="docs/images/screenshots/ui-styles.png" alt="Les styles d'interface Neutral, Terminal et Native, en clair et en sombre" width="720" />
</p>

## Architecture

```mermaid
flowchart TB
    subgraph Client["Client (Mobile/Desktop)"]
        PWA["PWA - React + xterm.js"]
        Gestures["Contrôles Gestuels"]
        Keyboard["Clavier Virtuel"]
    end

    subgraph Server["Termote Server :7680"]
        Static["Static Files"]
        Stream["WebSocket du terminal /api/mux/stream"]
        API["REST API /api/mux/*"]
        Guard["Liste d'hôtes autorisés + garde Origin/CSRF"]
        Auth["Basic Auth"]
    end

    subgraph Backend["Backend Mux (tmux/psmux, Herdr, Zellij ou herdr-core)"]
        Mux["Interface Mux"]
        tmux["tmux/psmux (PTY)"]
        herdr["Herdr"]
        zellij["Zellij"]
        hc["herdr-core (hc)"]
        Shell["Shell"]
        Tools["Outils CLI"]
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

Termote diffuse lui-même le terminal (PTY sous Unix, ConPTY sous Windows) vers xterm.js dans la PWA ; il n'y a plus de processus terminal séparé vers lequel relayer. Le modèle complet de protection des requêtes est décrit dans [`docs/system-architecture.md`](docs/system-architecture.md).

## Démarrage Rapide

> 📖 **Nouveau sur Termote ?** Consultez le [Guide de Démarrage](docs/getting-started.md) pour une présentation complète avec des exemples.

**Linux / macOS :**

```bash
curl -fsSL https://termote.ohnice.app/install.sh | sh
termote start
```

**Homebrew (macOS, Linux):**

```bash
brew install lamngockhuong/tap/termote
termote start
```

Une installation Homebrew se met à jour avec brew, pas avec `termote update` : `brew upgrade termote && termote restart`. Pour la supprimer : `termote uninstall && brew uninstall termote`.

**Windows (PowerShell) :**

```powershell
irm https://termote.ohnice.app/install.ps1 | iex
termote start
```

**Avec un agent de code :** collez le prompt de [Install with an agent](https://termote.ohnice.app/installation/agent/) dans Claude Code, Codex ou un autre agent. Il suit [`agents.md`](https://termote.ohnice.app/agents.md), vérifie que le serveur répond et vous laisse le mot de passe.

L'installateur n'a besoin que de `curl`, `tar` et `sha256sum`/`shasum` (PowerShell sous Windows), sans sudo ni droits administrateur. Il vérifie la somme de contrôle de l'archive, installe la commande `termote` et ne démarre rien. `termote start` enregistre les options, crée un mot de passe la première fois (affiché une seule fois, et seulement dans un terminal ; Termote n'en garde que le hash : oublié ? `termote restart --fresh` en crée un nouveau), enregistre le service et le démarre. Ouvrez `http://127.0.0.1:7680` (Windows : `http://127.0.0.1:7690`).

Un backend de terminal doit être installé au préalable, dans l'ordre que Termote préfère : [herdr-core](https://herdr.dev/core/) (`hc` 0.1.16 ou plus récent, natif uniquement), [Herdr](https://termote.ohnice.app/installation/native/), tmux (`sudo apt install tmux`, `brew install tmux` ; sous Windows psmux, `winget install psmux`) ou [Zellij](https://zellij.dev/documentation/installation) 0.45.0 ou plus récent (Linux, macOS). Sous Windows sur ARM, Herdr passe en premier : herdr-core n'y est pas disponible. Le premier `start` prend un herdr-core ou un Herdr déjà en cours d'exécution, sinon le premier installé, et, dans un terminal, demande lorsqu'il y en a plusieurs ; changez-le ensuite avec `termote restart --mux <backend>`.

### Options courantes

```bash
termote start --lan                  # Listen on the LAN, not only this machine
termote start --tailscale myhost.ts.net  # Publish over Tailscale HTTPS
termote start --mux herdr            # Drive Herdr workspaces instead of tmux
termote start --mux zellij           # Drive Zellij sessions instead of tmux (Linux, macOS)
termote start --mux hc               # Show the herdr app's terminals through herdr-core
termote start --no-auth              # Disable basic auth (local use only)
```

Les options sont enregistrées : un flag non fourni garde sa valeur enregistrée, et un booléen se désactive avec `=false` (`termote start --lan=false`). Les flags sont les mêmes sur tous les systèmes, PowerShell compris.

### Commandes du quotidien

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

`update` passe à la nouvelle version, redémarre le service et revient à l'ancienne si la nouvelle ne démarre pas. `uninstall` conserve la configuration (`~/.config/termote`) et les logs (`~/.local/state/termote`) et affiche les deux chemins ; `uninstall --purge` les supprime aussi.

## Installation

### Fixer une version

```bash
curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=1.0.0 sh
termote update --version 1.0.0
```

```powershell
$env:TERMOTE_VERSION='1.0.0'; irm https://termote.ohnice.app/install.ps1 | iex
```

Sans `TERMOTE_VERSION`, l'installateur prend la release stable la plus récente (1.0 ou ultérieure) et ne touche pas à une installation existante. Avec elle, cette version est installée à côté de la version actuelle et devient la version active, ce qui permet aussi de réparer une installation cassée. Une pré-release (`X.Y.Z-rc.N`) n'est installée que si elle est nommée ainsi (ou avec `termote update --version`), et seulement une fois publiée ; voir le [Deployment Guide](docs/deployment-guide.md#pre-releases).

### Mode conteneur

```bash
termote container up                          # Run the published image (podman or docker)
termote container up --workspace ~/projects   # Mount a directory at /workspace
termote container status
termote container logs -f
termote container down
```

`container up` lance `ghcr.io/lamngockhuong/termote` dans la version du `termote` installé, avec podman (préféré) ou docker, sur le port 7680, avec `~/termote-workspace` monté sur `/workspace`. Il accepte `--port`, `--lan`, `--tailscale`, `--cloudflare`, `--no-auth`, `--mux`, `--allow-host`, `--allow-path`, `--user`, `--fresh`, `--workspace` et `--build` (dans un checkout uniquement), enregistrés séparément des options de `start` ; le nom d'utilisateur et le mot de passe sont partagés avec le serveur natif. Docker relance le conteneur après un redémarrage ; Podman rootless n'a pas de démon pour le faire, lancez-le donc comme unité Quadlet.

> **Note de sécurité** : Évitez de monter `$HOME` directement — les répertoires sensibles comme `.ssh`, `.gnupg` seraient accessibles dans le conteneur. Montez plutôt des répertoires de projet spécifiques.

### Docker sans la CLI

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

| Variable d'Environnement | Description                                                                                                                    |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------ |
| `TERMOTE_USER`           | Nom d'utilisateur de l'auth basique (par défaut : `admin`)                                                                     |
| `TERMOTE_PASS`           | Mot de passe de l'auth basique (par défaut : généré automatiquement, enregistré dans `/home/termote/.config/termote/password`) |
| `NO_AUTH`                | Mettre à `true` pour désactiver l'authentification                                                                             |

### Application desktop

L'application desktop (Windows, macOS, Linux) se télécharge à part depuis la [page de téléchargement](https://termote.ohnice.app/download/) (tous les fichiers et leurs sommes de contrôle sont sur la [page des releases](https://github.com/lamngockhuong/termote/releases)) : les installeurs et `termote update` ne l'installent ni ne la mettent jamais à jour. Elle a besoin du serveur natif sur le même ordinateur et l'atteint via `termote desktop-link` plutôt que par le réseau, donc le port web peut rester fermé :

```bash
termote start --web=false                                # No TCP port: only the CLI and the desktop app reach the server
termote pair --role full --name Desktop --expires never  # A code for the app's sign-in page
```

Elle n'est pas encore signée, donc macOS Gatekeeper et Windows SmartScreen avertissent à la première ouverture : vérifiez d'abord le fichier avec son `.sha256`, puis cliquez sur `Open Anyway` dans Réglages Système → Confidentialité et sécurité, ou sur `More info` → `Run anyway`. Sous Windows, elle atteint aussi un Termote dans une distribution WSL (`Termote → Target → WSL: <distro>`). Détails sur [Application desktop](https://termote.ohnice.app/installation/desktop/).

### Compiler depuis les sources

```bash
git clone https://github.com/lamngockhuong/termote.git
cd termote
make build
./scripts/termote.sh start
```

`make build` compile la PWA et l'intègre dans `server/termote` ; il faut Go, Node.js et pnpm. `scripts/termote.sh` (Windows : `scripts\termote.ps1`) ne sert qu'à un checkout : il recompile le binaire de développement quand une source est plus récente, puis le lance avec les mêmes arguments. `termote update` refuse de s'exécuter dans un checkout ; utilisez `git pull && make build`.

### Mise à niveau depuis 0.x

Il n'y a pas de mise à niveau depuis 0.x : 1.0 s'installe à un autre endroit et ne lit pas la configuration de 0.x. Désinstallez 0.x comme décrit dans la [documentation archivée de 0.x](https://termote.ohnice.app/0.x/), puis installez 1.0 avec les commandes ci-dessus.

## Modes de Déploiement

```mermaid
flowchart LR
    subgraph Container["Mode Conteneur"]
        direction TB
        C1["Docker/Podman"] --> C2["Termote :7680 (diffuse lui-même le terminal)"] --> C3["tmux / Herdr / Zellij"]
    end

    subgraph Native["Mode Natif"]
        direction TB
        N1["Système Hôte"] --> N2["Termote :7680 (diffuse lui-même le terminal)"] --> N3["tmux/psmux, Herdr, Zellij ou herdr-core + Outils Hôte"]
    end

    User["Utilisateur"] --> Container & Native
```

| Mode      | Commande               | Cas d'utilisation                       | Plateforme            |
| --------- | ---------------------- | --------------------------------------- | --------------------- |
| Natif     | `termote start`        | Accès aux outils de l'hôte (claude, gh) | macOS, Linux, Windows |
| Conteneur | `termote container up` | Environnement isolé                     | macOS, Linux, Windows |

Le serveur natif tourne comme service utilisateur : une unité utilisateur systemd sous Linux (un processus détaché là où il n'y a pas de systemd utilisateur, comme WSL2 sans systemd), un agent launchd sous macOS, une tâche planifiée à l'ouverture de session sous Windows.

### Options de `start`

| Flag                              | Description                                                                                                                                                                                                                                                                  |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <port>`                   | Port (par défaut : 7680, Windows : 7690)                                                                                                                                                                                                                                     |
| `--lan[=false]`                   | Écouter sur toutes les interfaces (par défaut : localhost uniquement)                                                                                                                                                                                                        |
| `--tailscale <host[:port]>`       | Publier via Tailscale HTTPS (port par défaut 443)                                                                                                                                                                                                                            |
| `--no-tailscale`                  | Arrêter la publication via Tailscale                                                                                                                                                                                                                                         |
| `--cloudflare <host>`             | Nom d'hôte d'un Cloudflare Tunnel que vous exécutez ; avertit quand Cloudflare Access n'est pas placé devant                                                                                                                                                                 |
| `--no-cloudflare`                 | Oublier le nom d'hôte Cloudflare                                                                                                                                                                                                                                             |
| `--proxy-client-header <name>`    | En-tête dans lequel un proxy indique l'adresse du client (par défaut avec `--cloudflare` : `CF-Connecting-IP`)                                                                                                                                                               |
| `--no-proxy-client-header`        | Ne plus le lire                                                                                                                                                                                                                                                              |
| `--no-auth[=false]`               | Désactiver l'authentification basique                                                                                                                                                                                                                                        |
| `--mux <tmux\|herdr\|zellij\|hc>` | Backend du terminal (par défaut : celui enregistré ; la première fois, un hc ou herdr en cours d'exécution, sinon le premier installé parmi hc, herdr, tmux, zellij ; avec `--no-auth`, hc et herdr seulement avec leur option allow ; zellij: Linux, macOS; hc: herdr-core) |
| `--allow-host <name>`             | Autoriser une valeur supplémentaire d'en-tête Host (répétable ; pas de joker, voir les notes de sécurité)                                                                                                                                                                    |
| `--remove-host <name>`            | Retirer un nom de Host autorisé (répétable)                                                                                                                                                                                                                                  |
| `--allow-local-user <name>`       | Autoriser un autre utilisateur système de cette machine à se connecter, par ex. un reverse proxy (répétable ; Linux, Windows)                                                                                                                                                |
| `--remove-local-user <name>`      | Ne plus autoriser cet utilisateur à se connecter (répétable)                                                                                                                                                                                                                 |
| `--allow-path <dir>`              | Proposer un dossier dans Files, sous Places (répétable)                                                                                                                                                                                                                      |
| `--remove-path <dir>`             | Retirer un dossier autorisé (répétable)                                                                                                                                                                                                                                      |
| `--allow-herdr-no-auth`           | Obligatoire avec `--mux herdr --no-auth`                                                                                                                                                                                                                                     |
| `--allow-hc-no-auth`              | Obligatoire avec `--mux hc --no-auth`                                                                                                                                                                                                                                        |
| `--user <name>`                   | Nom d'utilisateur de connexion (par défaut : `admin` ; partagé avec le conteneur)                                                                                                                                                                                            |
| `--fresh`                         | Définir un nouveau mot de passe                                                                                                                                                                                                                                              |

### Avec Tailscale HTTPS

Utilise `tailscale serve` pour le HTTPS automatique (pas de gestion manuelle des certificats) :

```bash
termote start --tailscale myhost.ts.net                # Default port 443
termote start --tailscale myhost.ts.net:8765           # Custom port
termote container up --tailscale myhost.ts.net         # Container mode
sudo tailscale set --operator=$USER                    # Linux, once: let Termote run tailscale serve
```

Le mappage est appliqué à chaque démarrage du serveur. `stop`, `start --no-tailscale` et `uninstall` ne retirent que le mappage propre à Termote.

## Support des Plateformes

| Plateforme | Conteneur | Natif | Installateur  |
| ---------- | --------- | ----- | ------------- |
| Linux      | ✓         | ✓     | `install.sh`  |
| macOS      | ✓         | ✓     | `install.sh`  |
| Windows    | ✓         | ✓     | `install.ps1` |

> **Support Windows** : Le mode conteneur nécessite Docker Desktop ou Podman Desktop ; le mode natif nécessite un backend de terminal : [herdr-core](https://herdr.dev/core/) (pas sur ARM), [Herdr](https://herdr.dev/#install) ou [psmux](https://github.com/psmux/psmux) (multiplexeur de terminal compatible tmux pour Windows), installé avec `winget install psmux`.

## Utilisation Mobile

| Action               | Geste                    |
| -------------------- | ------------------------ |
| Annuler/interrompre  | Balayage gauche (Ctrl+C) |
| Complétion Tab       | Balayage droit           |
| Défiler vers le bas  | Balayage haut            |
| Défiler vers le haut | Balayage bas             |
| Coller               | Appui long               |
| Taille de police     | Pincement entrée/sortie  |

La barre d'outils virtuelle fournit : Tab, Esc, Ctrl, Shift, touches fléchées et combinaisons de touches courantes. Supporte les combinaisons Ctrl+Shift (coller, copier). Basculez entre le mode minimal et le mode étendu pour des touches supplémentaires (Home, End, Delete, etc.).

## Structure du Projet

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

## Développement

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

**Tests Manuels :** Voir [Liste de Vérification](docs/self-test-checklist.md)

## Dépannage

### La session ne persiste pas

- Vérifier tmux : `tmux ls`
- Termote s'attache avec `tmux new-session -A` (attach-or-create)

### Erreurs WebSocket

- Vérifier les logs de Termote : `termote container logs` (conteneur) ou `termote logs server` (natif)
- Le WebSocket du terminal est `/api/mux/stream`, servi par Termote lui-même : il n'y a pas de processus terminal séparé à vérifier

### Problèmes de clavier mobile

- S'assurer que la balise meta viewport est présente
- Tester sur un appareil réel, pas un émulateur

### Mode natif : le serveur ne démarre pas

```bash
termote status             # What the running server reports
termote logs server        # Or: termote logs follow
lsof -i :7680              # Check what holds the port
termote start --fresh      # If the saved password can no longer be read
```

## Notes de Sécurité

- **Par défaut : localhost uniquement** - non exposé au LAN sauf si le flag `--lan` est utilisé
- **Authentification basique activée par défaut** - utilisez `--no-auth` pour désactiver en dev local ; le mot de passe est créé par le premier `termote start` et seul son hash argon2id est enregistré
- **Liste d'hôtes autorisés** - les requêtes dont l'en-tête `Host` n'est pas reconnu sont rejetées (protection contre le DNS rebinding) ; ajoutez les noms de confiance avec `--allow-host`, aucun joker ne permet de désactiver la vérification
- **Gardes Origin/CSRF** - les requêtes `/api/mux/*` qui modifient l'état et le WebSocket `/api/mux/stream` rejettent les `Sec-Fetch-Site`/`Origin` intersites et exigent un jeton de flux à usage unique de même origine
- **Protection anti-brute-force intégrée** - limitation de débit (5 tentatives échouées/min par IP, 20/min par IPv6 /64)
- **Backend Herdr** - expose tous les workspaces Herdr de l'hôte, donc `--mux herdr --no-auth` est refusé sauf si `--allow-herdr-no-auth` est aussi fourni
- **Backend Zellij** - expose toutes les sessions Zellij en cours de l'utilisateur, comme tmux (pas de garde `--no-auth` supplémentaire) ; les touches et les messages du Chat n'atteignent un volet que par le terminal d'un client Zellij de Termote, jamais par des arguments de processus que d'autres utilisateurs locaux pourraient lire
- **Backend herdr-core** - herdr-core n'a pas de connexion propre, donc `--mux hc --no-auth` est refusé sauf si `--allow-hc-no-auth` est aussi fourni, et `container up --mux hc` est refusé
- **Aucun secret dans les fichiers de service** - l'unité systemd, l'agent launchd et la tâche planifiée ne contiennent jamais le mot de passe
- Utilisez HTTPS (Tailscale) pour la production
- Restreignez aux réseaux de confiance/VPN
- Ce qu'un appareil connecté ou appairé peut faire, et que faire si l'un d'eux est perdu : [Modèle de sécurité](docs/security-model.md)

## Autres Projets

| Projet                                         | Description                                                                                                                                                            |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [AI Team Kit](https://atk.khuong.dev/)         | Skills pour Claude Code, Cursor et Codex qui accompagnent le travail d'une équipe projet, de la demande à la mise en production                                        |
| [GitHub Flex](https://github-flex.ohnice.app/) | Extension multi-navigateur (Chrome et Firefox) qui améliore l'interface GitHub avec des fonctionnalités de productivité                                                |
| [TabRest](https://tabrest.ohnice.app/)         | Extension Chrome qui décharge automatiquement les onglets inactifs pour libérer la mémoire                                                                             |
| [Specpin](https://specpin.ohnice.app/)         | Épingle des spécifications métier vivantes et versionnées avec Git sur les éléments de votre interface web en cours d'exécution (extension de navigateur + sidecar Go) |

## Licence

MIT
