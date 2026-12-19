import React from 'react'

export default { tags: ['draft'], title: 'Foundation/Shapes' }

export function FramesAndReticles() {
  const [selected, setSelected] = React.useState(true)
  return (
    <main style={{ background: 'var(--afakt-surface-grid-pattern), var(--afakt-color-surface-canvas)', padding: 'var(--afakt-space-24)' }}>
      <section className="rx-panel">
        <h1>Frames and reticles</h1>
        <p>Tab through the controls. Toggle the report to compare focus with selection.</p>
        <div className="row">
          <button aria-pressed={selected} onClick={() => setSelected(!selected)}>
            {selected ? '✓ Selected' : 'Select report'}
          </button>
          <label style={{ minWidth: 0 }}>
            <span className="afakt-text-label-small">Report name</span>
            <span className="reticle" style={{ maxWidth: "100%" }}><input className="rx-input" style={{ minWidth: 0 }} defaultValue="Build" /></span>
          </label>
          <button className="afakt-label">Open report</button>
        </div>
      </section>
    </main>
  )
}
