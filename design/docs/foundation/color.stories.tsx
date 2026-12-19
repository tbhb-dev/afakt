import React from 'react'
import { tokens } from '@afakt/tokens'
import { contrast } from './contrast'
import './color.css'

export default {
  tags: ['draft'],
  title: 'Foundation/Color/2 Semantic roles',
  id: 'foundation-color',
}

export function Palette() {
  const styles = getComputedStyle(document.documentElement)
  const color = (key: string) => styles.getPropertyValue('--afakt-color-' + key).trim()
  const highlight = color('highlight-bg')
  const ink = color('highlight-fg')
  return (
    <section className="color-demo">
      <h1>Semantic colors</h1>
      {highlight && ink && <p><mark>Search match</mark> · {contrast(ink, highlight).toFixed(2)}:1</p>}
      {Object.entries(tokens.semantic.color).map(([group, entries]) => (
        <section key={group}>
          <h2>{group}</h2>
          <div className="color-grid">
            {Object.entries(entries).map(([name, token]) => '$value' in token && (
              <article key={name}>
                <span style={{ background: `var(--afakt-color-${group}-${name})` }} />
                {name} · {token.$value}
              </article>
            ))}
          </div>
        </section>
      ))}
    </section>
  )
}
