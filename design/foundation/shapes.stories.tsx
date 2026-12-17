import React from 'react'
import { Button } from '../components/button'

export default { title: 'Foundation/Shapes' }

export function FramesAndReticles() {
  const [selected, setSelected] = React.useState(true)
  return (
    <main style={{ background: 'var(--tbhbdev-grid-dots), var(--tbhbdev-canvas)', padding: 'var(--tbhbdev-space-24)' }}>
      <section className="rx-panel">
        <h1>Frames and reticles</h1>
        <p>Tab through the controls. Toggle the report to compare focus with selection.</p>
        <div className="row">
          <Button aria-pressed={selected} onClick={() => setSelected(!selected)}>
            {selected ? '✓ Selected' : 'Select report'}
          </Button>
          <label style={{ minWidth: 0 }}>
            <span className="tbhbdev-text-label-small">Report name</span>
            <span className="reticle" style={{ maxWidth: "100%" }}><input className="rx-input" style={{ minWidth: 0 }} defaultValue="Build" /></span>
          </label>
          <Button primary>Open report</Button>
        </div>
      </section>
    </main>
  )
}
