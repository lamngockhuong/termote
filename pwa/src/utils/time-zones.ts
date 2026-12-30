// This device's time zone, the default of a new schedule
export function localTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

export interface TimeZoneChoices {
  device: string
  // The zones of no region: UTC, unless it is the device's
  plain: string[]
  // The others by region (the part before the first slash), each once
  regions: { region: string; zones: string[] }[]
}

// The IANA zones to pick from: those this browser lists, the device's own,
// UTC (which browsers leave out) and held, the one a schedule has now. A
// browser may list a zone under its older name only (Asia/Saigon), so the
// one held is offered as it is written.
export function timeZoneChoices(held: string): TimeZoneChoices {
  const device = localTimezone()
  let known: string[] = []
  try {
    known = Intl.supportedValuesOf('timeZone')
  } catch {
    // A browser without the list offers the few above
  }
  const plain: string[] = []
  const byRegion = new Map<string, string[]>()
  for (const zone of [...new Set(['UTC', held, ...known])].sort()) {
    if (!zone || zone === device) continue
    const slash = zone.indexOf('/')
    if (slash < 0) {
      plain.push(zone)
      continue
    }
    const region = zone.slice(0, slash)
    const zones = byRegion.get(region)
    if (zones) zones.push(zone)
    else byRegion.set(region, [zone])
  }
  return {
    device,
    plain,
    regions: [...byRegion].map(([region, zones]) => ({ region, zones })),
  }
}
