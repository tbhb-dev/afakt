import React from 'react'
import { tokens } from '@afakt/tokens'
import './spacing.css'

export default { title: 'Foundation/Spacing' }

const { space, density } = tokens.afakt
const columns: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 20rem), 1fr))',
  gap: 'var(--afakt-space-16)',
}
const scales = {
  'Standard spacing': Object.values(space).map(token => token.$value.value * 4),
  'Reduced spacing': Object.values({ ...space, ...tokens.$extensions['dev.tbhb.themes'].cockpit.afakt.space }).map(token => token.$value.value * 4),
  Carbon: [0.5, 1, 2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 40],
  Radix: [1, 2, 3, 4, 6, 8, 10, 12, 16],
  Atlassian: [0, 0.5, 1, 1.5, 2, 3, 4, 5, 6, 8, 10, 12, 16, 20],
}

export const Scale = () => (
  <main className="spec">
    <h1>Space in base units</h1>
    <p>Each bar uses the same width per unit. One unit represents 4 pixels for every system.</p>
    <div style={columns}>
      {Object.entries(scales).map(([system, values]) => (
        <section key={system}>
          <h2>{system}</h2>
          {values.map(value => (
            <div className="space-bar afakt-text-data-small" key={value}>
              {value}× <span style={{ width: `calc(var(--afakt-space-4) * ${value})` }} />
            </div>
          ))}
        </section>
      ))}
    </div>
  </main>
)

export const Density = () => (
  <main className="spec">
    <h1>Compare densities</h1>
    <div style={columns}>
      {['sci-fi', 'cockpit'].map(theme => <div key={theme} className={'scale-' + theme}>
        <h2>{theme === 'cockpit' ? 'Reduced spacing' : 'Standard spacing'}</h2>
        {Object.keys(density).map(mode => (
          <section className="density-example" key={mode} style={{
            ...Object.fromEntries(Object.keys(density.compact).map(key =>
              ['--' + key, `var(--afakt-density-${mode}-${key})`])),
            font: mode === 'compact' ? 'var(--afakt-text-label-small)' : 'var(--afakt-text-body-medium)',
          }}>
            <h3>{mode}</h3>
            <table aria-label={mode + ' delivery'}>
              <thead><tr><th>Region</th><th>State</th></tr></thead>
              <tbody>{['North', 'East', 'West'].map(region =>
                <tr key={region}><td>{region}</td><td>Ready</td></tr>)}</tbody>
            </table>
            <form>
              <label>Region <span className="reticle"><select defaultValue="East"><option>North</option><option>East</option><option>West</option></select></span></label>
              <label>Owner <span className="reticle"><input defaultValue="Sam" required /></span></label>
              <span className="reticle"><button type="reset">Reset</button></span>
            </form>
          </section>
        ))}
      </div>)}
    </div>
  </main>
)
