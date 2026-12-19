import React from 'react'

type Check = {
  id: string
  name: string
  status: 'Queued' | 'Running' | 'Passed' | 'Failed' | 'Skipped' | 'Cancelled'
  href: string
}

export function CheckRunList({ checks }: { checks: Check[] }) {
  if (!checks.length) return <p>No checks reported</p>
  return (
    <ul aria-label="Check runs">
      {checks.map(check => (
        <li key={check.id}>
          <a href={check.href}>{check.name} · {check.id}</a> · {check.status}
        </li>
      ))}
    </ul>
  )
}
