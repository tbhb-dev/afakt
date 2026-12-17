import React from 'react'
import { tokens } from '@afakt/tokens'
import './spacing.css'

export default { title: 'Foundation/Spacing' }

const { space, density } = tokens.tbhbdev
const columns: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 20rem), 1fr))',
  gap: 'var(--tbhbdev-space-16)',
}
const scales = {
  'sci-fi': Object.values(space).map(token => token.$value.value * 4),
  cockpit: Object.values({ ...space, ...tokens.$extensions['dev.tbhb.themes'].cockpit.tbhbdev.space }).map(token => token.$value.value * 4),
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
            <div className="space-bar tbhbdev-text-data-small" key={value}>
              {value}× <span style={{ width: `calc(var(--tbhbdev-space-4) * ${value})` }} />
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
        <h2>{theme}</h2>
        {Object.keys(density).map(mode => (
          <section className="density-example" key={mode} style={{
            ...Object.fromEntries(Object.keys(density.compact).map(key =>
              ['--' + key, `var(--tbhbdev-density-${mode}-${key})`])),
            font: mode === 'compact' ? 'var(--tbhbdev-text-label-small)' : 'var(--tbhbdev-text-body-medium)',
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
