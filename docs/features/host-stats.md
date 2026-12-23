---
title: "Host stats"
status: IN REVIEW
owner: Hoang Nguyen Tan Vinh
approver: Lam Ngoc Khuong
created: 2026-12-16
updated: 2026-12-23
---

# Host stats

The Host chip shows how busy the machine running Termote is: one value behind an icon (the higher of
CPU and RAM, or the battery when it is the bigger worry), coloured by its level. A click opens the Host
sheet with every value and a 15-minute history of CPU and memory. The server samples the machine every
5 seconds in one place and every client reads that sample; `termote status` prints the same numbers on
one line. The figures name no pane, path or person, so a view-only device reads them too.

Related: [settings.md](settings.md), [server-lifecycle.md](server-lifecycle.md),
[container-mode.md](container-mode.md), [machines.md](machines.md),
[plan-limits.md](plan-limits.md), [tokens-and-cost.md](tokens-and-cost.md),
[command-gate.md](command-gate.md).

## Where it is reached

| Entry point                                                         | Who                   | Source                                                                                            |
| ------------------------------------------------------------------- | --------------------- | ------------------------------------------------------------------------------------------------- |
| Host chip in the header (wide screens)                              | Any signed-in client  | `pwa/src/App.tsx#HeaderHostChip`, `pwa/src/components/host-chip.tsx#HeaderHostChip`               |
| Host row of the header status menu (phones)                         | Any signed-in client  | `pwa/src/App.tsx#HeaderStatusMenu`, `pwa/src/components/header-status-menu.tsx#HeaderPopover`     |
| Host sheet, opened from either                                      | Any signed-in client  | `pwa/src/components/host-sheet.tsx#HostSheet`                                                     |
| Settings → Layout → Host stats in the header                        | Any client            | `pwa/src/components/settings-modal.tsx#SettingsModal`                                             |
| `GET /api/mux/system`                                               | PWA, `termote status` | `server/system_sampler.go#registerSystemRoute`                                                    |
| `termote status` (`Host:` line), `termote status --json` (`system`) | The machine's owner   | `server/cli_start.go#cli.cmdStatus`, `server/cli_url.go#cli.statusReport`, `#cli.printStatusJSON` |

## Behaviour

### Sampling on the server

1. `runServer` makes one sampler for the scope it detects and starts it with the server
   (`server/serve.go#buildServerWith`, `#runServer`). It reads a sample at once and then every 5 s
   (`server/system_sampler.go#systemInterval`, `#systemHistory`, `#systemSampler.run`).
2. The scope is `container` when `/.dockerenv` or `/run/.containerenv` exists, else `wsl` under WSL,
   else `host` (`server/system.go#systemScope`, `server/install_layout.go#containerMarkers`).
3. Each sample is stored with its time, truncated to the second; the CPU and memory percentages go
   into a ring of 180 points, oldest dropped (`server/system_sampler.go#systemSampler.tickLocked`).
4. A request answers from what is stored. Before the first sample it reads one itself, once, however
   many requests wait (`server/system_sampler.go#systemSampler.report`).
5. A reading that fails is left `null` and its error logged once until it works again; the error is
   never sent (`server/system_sampler.go#systemSampler.tickLocked`, `server/system.go#sysErrors`,
   `#sysErrors.add`).

### What each OS reads

| OS            | CPU                                                                                                                                                                                                                                                            | Memory and swap                                                                                                                                               | Battery                                                                                                                                              |
| ------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Linux, WSL    | `/proc/stat`, share between two samples (`server/system_linux.go#collectLoad`); in a container under a CPU limit, its share of that limit (`server/system_linux.go#collectLoad`, `server/system_parse.go#readCgroupCPU`, `#cgroupCPUPercent`, `#cgroupMemory`) | `/proc/meminfo`; a container's cgroup limit when lower (`server/system_linux.go#collectLoad`, `server/system_parse.go#containerMemory`, `#cgroupMemory`)      | `/sys/class/power_supply`, batteries added up; never in a container (`server/system_linux.go#collectLoad`, `server/system_parse.go#readPowerSupply`) |
| macOS         | `ps -A -o %cpu=` summed over the cores (`server/system_darwin.go#collectLoad`)                                                                                                                                                                                 | `hw.memsize` and `kern.memorystatus_level`, marked approximate; `vm.swapusage` (`server/system_darwin.go#collectLoad`, `server/system_parse.go#darwinMemory`) | `pmset -g batt` (`server/system_darwin.go#collectLoad`)                                                                                              |
| Windows       | `GetSystemTimes`, share between two samples (`server/system_windows.go#collectLoad`)                                                                                                                                                                           | `GlobalMemoryStatusEx`; swap from the page file, approximate (`server/system_windows.go#collectLoad`, `server/system_parse.go#windowsSwap`)                   | `GetSystemPowerStatus` (`server/system_windows.go#collectLoad`)                                                                                      |
| Other systems | -                                                                                                                                                                                                                                                              | -                                                                                                                                                             | - (home disk only, `server/system.go#collectSystem`)                                                                                                 |

The load average comes from `/proc/loadavg` or `vm.loadavg` (`server/system_linux.go#collectLoad`,
`server/system_darwin.go#collectLoad`); Windows has none, so `load` stays null
(`server/system_windows.go#collectLoad`). The disk is the filesystem holding the home directory,
labelled `home`; under WSL drive C: is added, labelled `windows` (`server/system.go#homeDisk`,
`server/system.go#collectSystem`). Free disk is what this user may still write, and the
percentage is df's (`server/system.go#newDiskStats`). The macOS commands run by argv in the C locale
and give up after 2 s (`server/system_darwin.go#runSysCommand`). On Linux, a battery estimate over
48 hours is dropped (`server/system_parse.go#maxBatteryMinutes`, `#readPowerSupply`); the macOS and
Windows readers have no such cap.

### Reading in the PWA

The PWA reads the route at once and every 10 s while the chip setting is on or the sheet is open,
and only while the page is visible; a hidden page reads nothing until shown again
(`pwa/src/hooks/use-host-stats.ts#HOST_POLL`, `#useHostStats`,
`pwa/src/components/host-chip.tsx#stats`). A failed read clears the numbers, so the chip shows
nothing rather than old values (`pwa/src/hooks/use-host-stats.ts#useHostStats`). With another
machine open the read goes to that machine (`pwa/src/utils/api-base.ts#apiBase`,
`pwa/src/hooks/use-mux-api.ts#fetchHostStats`).

### The chip

1. Its parts are CPU and RAM, each left out when `null`
   (`pwa/src/components/host-chip.tsx#hostParts`). Nothing shows when there is neither part nor a
   battery (`pwa/src/components/host-chip.tsx#hostSummary`, `#HostChip`).
2. It shows the higher of CPU and RAM behind a gauge icon, or the battery behind a battery icon when
   there are no parts or the battery's level is worse
   (`pwa/src/components/host-chip.tsx#hostSummary`, `#HostChip`). The battery icon is charging, low
   (20% or less) or plain (`pwa/src/components/host-chip.tsx#BatteryIcon`).
3. Its colour is the worst level of the shown part and the battery
   (`pwa/src/components/host-chip.tsx#LEVEL_CHIP`, `#hostSummary`). Every value is in its tooltip
   and accessible name (`pwa/src/components/host-chip.tsx#hostSummary`, `#HostChip`).
4. On phones the chip is not in the header: its values are a row of the status menu, which opens the
   same sheet (`pwa/src/App.tsx#App`, `pwa/src/components/header-status-menu.tsx#stats`, `#host`,
   `#HeaderPopover`).

| Value                        | Normal    | Warning             | Danger      | Source                                      |
| ---------------------------- | --------- | ------------------- | ----------- | ------------------------------------------- |
| CPU, RAM, swap, disk         | below 80% | 80% up to below 95% | 95% and up  | `pwa/src/utils/host-format.ts#hostLevel`    |
| Battery, unplugged           | above 20% | 11% to 20%          | 10% or less | `pwa/src/utils/host-format.ts#batteryLevel` |
| Battery, plugged or charging | always    | -                   | -           | `pwa/src/utils/host-format.ts#batteryLevel` |

Percentages are rounded to whole numbers, `~` before an approximate one
(`pwa/src/utils/host-format.ts#hostPercent`).

### The sheet

The sheet shows whose numbers they are (This machine, WSL virtual machine, Container) with a note
for WSL and containers; CPU and memory trends for the last 15 minutes with their current value and
peak; the load averages; meters for memory, swap, each disk and the battery
(`pwa/src/components/host-sheet.tsx#SCOPE_KEY`, `#HostDetails`). Each history point is placed by its
time on 180 slots of 5 s ending at the sample's time, so a gap (a server just started, a machine
asleep) stays empty (`pwa/src/utils/host-format.ts#historySlots`). Memory is marked "container
limit" or "approximate" (`pwa/src/components/host-sheet.tsx#MemoryMeter`). The battery reads
Charging, Plugged in or On battery, with the time until full or left when the OS gives one
(`pwa/src/components/host-sheet.tsx#BatteryMeter`). Without stats the sheet says "Host stats are not
available" (`pwa/src/components/host-sheet.tsx#HostSheet`).

Under them, with or without stats, are the heavy commands of the open machine and a row for each other machine,
from another route (`pwa/src/components/gate-section.tsx#GateSection`, `#OtherMachines`):
[command-gate.md](command-gate.md#from-a-phone-and-on-other-machines).

### `termote status`

`termote status` asks the route after a healthy health check and prints one `Host:` line of the
parsed numbers, leaving out what is `null` (`server/cli_start.go#cli.cmdStatus`, formatted by
`hostSummary`, `server/cli_url.go#hostSummary`); `termote status --json` carries the parsed `system`
object (`server/cli_url.go#cli.statusReport`). An older server, or any error, prints no line
(`server/cli_url.go#cli.fetchSystem`).

## States

| Chip state         | When                                                                                                                          |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| Hidden             | Setting off, no stats yet, a failed read, or nothing to show (`pwa/src/components/host-chip.tsx#HeaderHostChip`, `#HostChip`) |
| Gauge, a percent   | CPU or RAM is the worst part                                                                                                  |
| Battery, a percent | No CPU and RAM, or the battery's level is worse                                                                               |

## Permissions

| Role                | May                                                                                    | May not                                                                        |
| ------------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| Full-access client  | Read the chip, the sheet and the route                                                 | -                                                                              |
| View-only device    | The same: the route has no role check (`server/system_sampler.go#registerSystemRoute`) | -                                                                              |
| Another site's page | -                                                                                      | Read it: `crossSiteRejection` (`server/system_sampler.go#registerSystemRoute`) |

## Validation and messages

The route takes `GET` only and no parameters (`server/system_sampler.go#registerSystemRoute`). A
cross-site request gets 403 with the guard's message
(`server/system_sampler.go#registerSystemRoute`). There are no other errors: a failed reading is
`null` in a 200 answer. Message identifiers: `settings.hostChip`, `settings.hostChipDesc`
(`pwa/src/i18n/messages/en/settings.ts#settings.hostChip`, `#settings.hostChipDesc`), `shell.host.*`
(`pwa/src/i18n/messages/en/shell.ts#shell.host.h`).

## Data touched

Nothing is written. The sampler keeps the latest sample and 180 points in memory only, lost at
restart (`server/system_sampler.go#systemSampler`). The answer holds `scope`, `cpu`, `load`,
`memory`, `swap`, `disks` (a fixed label, never a path), `battery`, `sampledAt` and `history`
(`server/system.go#systemStats`, `server/system_sampler.go#sysPoint`, `#systemReport`). The PWA
setting `showHostChip` (on by default) is saved in this browser
(`pwa/src/hooks/use-settings.ts#Settings.showHostChip`, `#showHostChip`).

## Known limits

- Until the second sample, CPU is `null` on Linux and Windows, which need two counters
  (`server/system.go#cpuPercent`).
- macOS memory is approximate: no sysctl gives Activity Monitor's figure
  (`server/system_parse.go#darwinMemory`).
- A container shows the kernel's CPU, load and disk, and no battery
  (`pwa/src/i18n/messages/en/shell.ts#shell.host.containerNote`).
- The history is 15 minutes and lives in memory only.
- The chip's rule that hides it below 360 px when `isMobile && crowded`
  (`pwa/src/components/host-chip.tsx#HostChip`) never applies in the app: the header renders the
  chip only when not on a phone (`pwa/src/App.tsx#HeaderHostChip`), so only the tests reach it.
- A share from 94.5% up to below 95% is a warning but reads "95%", because the label is rounded
  (`pwa/src/utils/host-format.ts#hostLevel`, `#hostPercent`).

## Open questions

1. The sampler reads the machine every 5 s for as long as the server runs, whether or not a client
   watches (`server/system_sampler.go#systemSampler.run`, `server/serve.go#runServer`); on macOS
   that runs `ps` and `pmset` every 5 s. Is that cost accepted, or should it sample only while read?
   (Lam Ngoc Khuong)
2. macOS CPU is a sum of `ps` per-process shares (`server/system_darwin.go#collectLoad`), yet the
   chip never marks CPU approximate (`pwa/src/components/host-chip.tsx#hostParts`). Should it carry
   `~` as macOS memory does? (Lam Ngoc Khuong)
3. The settings guide names "the host chip" in its index
   (`website/src/content/docs/usage/settings.mdx#this-browser`) but has no section on it, its levels
   or the sheet. Should the guide describe it? (Lam Ngoc Khuong)
