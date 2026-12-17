import React from 'react'
import { tokens } from '@afakt/tokens'
import './color.css'

const colors = tokens.afakt
export default { title: 'Foundation/Color/3 In use' }

const states = [
  ['→', 'Routine', colors.routine],
  ['!', 'Watch', colors.watch],
  ['⇄', 'Decision', colors.decision],
  ['?', 'Unknown', colors.unknown],
  ['✓', 'Ended', colors.ended],
] as const

const alarms = [
  ['▲', 'P1 High', colors.alarm, 'Checkout unavailable. Review rollback within 6 minutes.'],
  ['◆', 'P2 Medium', colors['alarm-medium'], 'Queue nearing capacity. Add capacity within 20 minutes.'],
  ['●', 'P3 Low', colors['alarm-low'], 'Archive space running low. Free space within 2 hours.'],
] as const

export const Examples = () => (
  <section className="color-demo" style={{ background: 'var(--afakt-canvas)', color: 'var(--afakt-text)' }}>
    <h1>Release review</h1>
    <article style={{ background: 'var(--afakt-panel)' }}>
      <h2>Evidence</h2>
      <p aria-current="step">Current stage · Review</p>
      <button className="afakt-label">Approve release</button>
      <p>All 18 checks passed on the latest build.</p>
      <p style={{ color: 'var(--afakt-muted)' }}>Updated 2 minutes ago · Production</p>
      <div className="color-row">
        <span style={{ background: 'var(--afakt-fill)' }}>Build log</span>
        <span className="reticle selected"><span style={{ background: 'var(--afakt-selected)', borderLeft: 'var(--afakt-border-width-selection) solid var(--afakt-selection-mark)' }}>
          <b style={{ color: 'var(--afakt-selection-mark)' }}>✓ Selected</b> · Test report
        </span></span>
      </div>
      <h2>Status</h2>
      <div className="color-row">
        {states.map(([mark, label, token]) => (
          <span key={label} style={{ color: token.$value.hex, background: 'var(--afakt-fill)' }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
        ))}
      </div>
      <h2>Alarms</h2>
      {alarms.map(([mark, label, token, cause]) => (
        <div className="color-row" key={label}>
          <span style={{
            color: token.$value.hex,
            background: token === colors.alarm ? 'var(--afakt-alarm-fill)' : undefined,
            border: token === colors.alarm ? 'var(--afakt-border-width-selection) solid var(--afakt-alarm-edge)' : undefined,
          }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
          {cause}
        </div>
      ))}
    </article>
  </section>
)
