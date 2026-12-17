import React from 'react'
import '../../_lib/disabled.css'
import '../../components/designed.css'
import './pair.css'

export function Pair({ rule, good, bad }: {
  rule: string
  good: React.ReactNode
  bad: React.ReactNode
}) {
  return (
    <section className="designed copy-pair">
      <h3>{rule}</h3>
      <div className="copy-columns">
        <div><strong className="tbhbdev-label">Do</strong>{good}</div>
        <div><strong className="tbhbdev-label muted">Don’t</strong>{bad}</div>
      </div>
    </section>
  )
}
