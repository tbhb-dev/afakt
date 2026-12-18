import React from 'react'

type Condition = {
  name: string
  met: boolean
  bypass?: { actor: string; reason: string }
}

export function Permissives({ conditions }: { conditions: Condition[] }) {
  return (
    <ul aria-label="Start conditions">
      {conditions.map(({ name, met, bypass }) => (
        <li key={name}>
          {name} · <strong>{met ? 'Met' : 'Unmet'}</strong>
          {bypass && <span> · Bypassed by {bypass.actor} · {bypass.reason}</span>}
        </li>
      ))}
    </ul>
  )
}
