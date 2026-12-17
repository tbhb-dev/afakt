import React from 'react'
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
        <div><strong className="afakt-label">Do</strong>{good}</div>
        <div><strong className="afakt-label muted">Don’t</strong>{bad}</div>
      </div>
    </section>
  )
}
