import React from 'react'
import { tokens } from '@afakt/tokens'
import './color.css'
import { Button } from '@afakt/ui'

const colors = tokens.tbhbdev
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
  <section className="color-demo" style={{ background: 'var(--tbhbdev-canvas)', color: 'var(--tbhbdev-text)' }}>
    <h1>Release review</h1>
    <article style={{ background: 'var(--tbhbdev-panel)' }}>
      <h2>Evidence</h2>
      <p aria-current="step">Current stage · Review</p>
      <Button primary>Approve release</Button>
      <p>All 18 checks passed on the latest build.</p>
      <p style={{ color: 'var(--tbhbdev-muted)' }}>Updated 2 minutes ago · Production</p>
      <div className="color-row">
        <span style={{ background: 'var(--tbhbdev-fill)' }}>Build log</span>
        <span className="reticle selected"><span style={{ background: 'var(--tbhbdev-selected)', borderLeft: 'var(--tbhbdev-border-width-selection) solid var(--tbhbdev-selection-mark)' }}>
          <b style={{ color: 'var(--tbhbdev-selection-mark)' }}>✓ Selected</b> · Test report
        </span></span>
      </div>
      <h2>Status</h2>
      <div className="color-row">
        {states.map(([mark, label, token]) => (
          <span key={label} style={{ color: token.$value.hex, background: 'var(--tbhbdev-fill)' }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
        ))}
      </div>
      <h2>Alarms</h2>
      {alarms.map(([mark, label, token, cause]) => (
        <div className="color-row" key={label}>
          <span style={{
            color: token.$value.hex,
            background: token === colors.alarm ? 'var(--tbhbdev-alarm-fill)' : undefined,
            border: token === colors.alarm ? 'var(--tbhbdev-border-width-selection) solid var(--tbhbdev-alarm-edge)' : undefined,
          }}>
            <b aria-hidden="true">{mark}</b> {label}
          </span>
          {cause}
        </div>
      ))}
    </article>
  </section>
)
