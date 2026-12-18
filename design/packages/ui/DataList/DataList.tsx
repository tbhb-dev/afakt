import React from 'react'

export function DataList({ items }: { items: { label: string; value: React.ReactNode }[] }) {
  return (
    <dl className="rx-stack">
      {items.map(({ label, value }) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  )
}
