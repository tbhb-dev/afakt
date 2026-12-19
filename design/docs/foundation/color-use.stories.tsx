import React from 'react'
import './color.css'

export default { tags: ['draft'], title: 'Foundation/Color/3 In use' }

const states = [
  ['→', 'Routine', 'var(--afakt-color-state-routine-fg)'],
  ['!', 'Watch', 'var(--afakt-color-state-watch-fg)'],
  ['⇄', 'Decision', 'var(--afakt-color-state-decision-fg)'],
  ['?', 'Unknown', 'var(--afakt-color-state-unknown-fg)'],
  ['✓', 'Ended', 'var(--afakt-color-state-ended-fg)'],
] as const

const alarms = [
  ['▲', 'P1 High', 'var(--afakt-color-alarm-high-fg)', 'Checkout unavailable. Review rollback within 6 minutes.'],
  ['◆', 'P2 Medium', 'var(--afakt-color-alarm-medium-fg)', 'Queue nearing capacity. Add capacity within 20 minutes.'],
  ['●', 'P3 Low', 'var(--afakt-color-alarm-low-fg)', 'Archive space running low. Free space within 2 hours.'],
] as const

export const Examples = () => (
  <section className="color-demo" style={{ background: 'var(--afakt-color-surface-canvas)', color: 'var(--afakt-color-fg-default)' }}>
    <h1>Release review</h1>
    <article style={{ background: 'var(--afakt-color-surface-level-1)' }}>
      <h2>Evidence</h2>
      <p aria-current="step">Current stage · Review</p>
      <button className="btn afakt-label" data-primary="true">Approve release</button>
      <p>All 18 checks passed on the latest build.</p>
      <p style={{ color: 'var(--afakt-color-fg-muted)' }}>Updated 2 minutes ago · Production</p>
      <div className="color-row">
        <span style={{ background: 'var(--afakt-color-surface-control)' }}>Build log</span>
        <span className="reticle selected"><span style={{ background: 'var(--afakt-color-surface-selected)', borderLeft: 'var(--afakt-stroke-selection-width) solid var(--afakt-color-border-selection-mark)' }}>
          <b style={{ color: 'var(--afakt-color-border-selection-mark)' }}>✓ Selected</b> · Test report
        </span></span>
      </div>
      <h2>Status</h2>
      <div className="color-row">
        {states.map(([mark, label, token]) => (
          <span key={label} style={{ color: token, background: label === 'Decision' ? 'var(--afakt-color-state-decision-subtle)' : 'var(--afakt-color-surface-control)' }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
        ))}
      </div>
      <h2>Alarms</h2>
      {alarms.map(([mark, label, token, cause]) => (
        <div className="color-row" key={label}>
          <span style={{
            color: token,
            background: token === 'var(--afakt-color-alarm-high-fg)' ? 'var(--afakt-color-alarm-high-subtle)' : undefined,
            border: token === 'var(--afakt-color-alarm-high-fg)' ? 'var(--afakt-stroke-selection-width) solid var(--afakt-color-alarm-high-border)' : undefined,
          }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
          {cause}
        </div>
      ))}
    </article>
  </section>
)
