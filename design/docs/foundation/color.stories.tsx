import React from 'react'
import { tokens } from '@afakt/tokens'
import './color.css'
import { useTheme } from '@afakt/ui'
import { contrast } from './contrast'

type Pair = { against: string; scale?: string; step?: number; ratio?: string; lc?: number }
const roles: { name: string; label: string; pair: Pair }[] = []
for (const [name, group] of Object.entries(tokens.afakt)) {
  const token = '$root' in group ? group.$root : group
  if ('$extensions' in token) {
    roles.push({ name, label: token.$description, pair: token.$extensions['dev.tbhb.radix'] })
  }
}
const overrides = tokens.$extensions['dev.tbhb.themes'].cockpit.afakt
const cockpitRoles: typeof roles = roles.map(role => {
  if (role.name === 'selection-mark') return { ...role, label: 'Selection outline and check' }
  const token = overrides[role.name as keyof typeof overrides]
  if (!token || !('$extensions' in token)) return role
  const source = token.$extensions
  const pair = 'dev.tbhb.surface' in source ? source['dev.tbhb.surface'] : {}
  return { name: role.name, label: token.$description, pair: { ...pair, against: role.pair.against } }
})
for (const name of ['go', 'advisory', 'no-go'] as const) {
  const token = overrides[name]
  cockpitRoles.push({ name, label: name === 'advisory' ? 'Information' : token.$description, pair: token.$extensions['dev.tbhb.radix'] })
}

export default {
  title: 'Foundation/Color/2 Semantic roles',
  id: 'foundation-color',
}

export function Palette() {
  const cockpit = useTheme() === 'cockpit'
  const styles = getComputedStyle(document.documentElement)
  const hex = (role: string) => styles.getPropertyValue('--afakt-' + role).trim()
  const palette: typeof roles = cockpit ? cockpitRoles : roles
  return (
    <section className="color-demo">
      <h1>Semantic roles</h1>
      <p>Opaque sRGB · WCAG ratio{!cockpit && ' and APCA lightness contrast'} for each pair.
        The divider is decorative. The high badge outline is a stroke only.</p>
      <div className="color-grid">
        {palette.map(({ name, label, pair }) => {
          const foreground = hex(name)
          const background = hex(pair.against)
          return (
            <article key={name}>
              <div style={{ background }}>
                <span style={{ background: foreground }} />
              </div>
              <strong>{label}</strong>
              <code>afakt.{name}</code>
              <small>{pair.scale && pair.scale + ' ' + pair.step + ' · '}{foreground}</small>
              <small>Paired with afakt.{pair.against}</small>
              <b>{cockpit ? contrast(foreground, background).toFixed(2) + '∶1' : pair.ratio + '∶1 · Lc ' + pair.lc}</b>
            </article>
          )
        })}
      </div>
    </section>
  )
}
