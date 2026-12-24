import React, { createContext, useContext, useEffect, useState, useSyncExternalStore } from 'react'

// Times render in the operator's selected zone: the device's local zone by default, or UTC.
// The app shell holds the one global toggle. Every rendered time keeps the exact UTC instant in its title,
// and the label always names the zone, so a screenshot never hides which clock it shows.
type Zone = 'local' | 'UTC'
const ZoneContext = createContext<{ zone: Zone; setZone: (z: Zone) => void }>({ zone: 'local', setZone: () => {} })
const KEY = 'afakt.time-zone'

export function TimeZoneProvider({ children, initial }: {
  /** The content whose times share the zone. */
  children: React.ReactNode
  /** The zone to start in. Without it, the provider uses the zone that this browser saved last, and then local time. */
  initial?: Zone
}) {
  const [zone, setZoneState] = useState<Zone>(() => initial ?? ((typeof localStorage !== 'undefined' && (localStorage.getItem(KEY) as Zone)) || 'local'))
  const setZone = (z: Zone) => { setZoneState(z); try { localStorage.setItem(KEY, z) } catch {} }
  useEffect(() => { if (initial) setZoneState(initial) }, [initial])
  return <ZoneContext.Provider value={{ zone, setZone }}>{children}</ZoneContext.Provider>
}

export const useTimeZone = () => useContext(ZoneContext)

export function formatTime(iso: string, zone: Zone, opts: { date?: boolean } = {}) {
  const d = new Date(iso)
  // One bad record must not take down the page. The title still has the text as it came.
  if (Number.isNaN(d.getTime())) return 'Unknown time'
  const timeZone = zone === 'UTC' ? 'UTC' : undefined
  const parts = new Intl.DateTimeFormat(undefined, {
    timeZone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
    ...(opts.date ? { month: 'short', day: 'numeric', year: 'numeric' } : {}),
    timeZoneName: zone === 'UTC' ? undefined : 'short',
  }).formatToParts(d)
  const text = parts.filter(p => p.type !== 'timeZoneName').map(p => p.value).join('').replace(/[, ]+$/, '')
  const name = zone === 'UTC' ? 'UTC' : parts.find(p => p.type === 'timeZoneName')?.value ?? ''
  return `${text} ${name}`.trim()
}

// A server knows neither the reader's zone nor their locale. It renders the instant itself,
// and the browser formats it after hydration.
const never = () => () => {}

export function Time({ iso, date = false }: {
  /** The time, in ISO 8601 format. */
  iso: string
  /** Shows the date before the time. */
  date?: boolean
}) {
  const { zone } = useTimeZone()
  const inBrowser = useSyncExternalStore(never, () => true, () => false)
  return <time dateTime={iso} title={iso}>{inBrowser ? formatTime(iso, zone, { date }) : iso}</time>
}
