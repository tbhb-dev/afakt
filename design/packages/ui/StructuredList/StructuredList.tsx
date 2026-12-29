import React from 'react'
import './StructuredList.css'

export type StructuredListItem = {
  /** Tells the item apart from the others. */
  id: string
  /** What the value belongs to. */
  label: React.ReactNode
  /** The value beside the label. */
  value: React.ReactNode
  /** More about the value, shown below it. */
  detail?: React.ReactNode
}

export function StructuredList({
  label,
  items,
}: {
  /** The name of the list for a screen reader. */
  label: string
  /** The rows, shown in this order. Each has an `id`, a `label`, a `value` and, if needed, a `detail`. */
  items: StructuredListItem[]
}) {
  return (
    <dl className="structured-list" aria-label={label}>
      {items.map((item) => (
        <div key={item.id}>
          <dt>{item.label}</dt>
          <dd>{item.value}</dd>
          {item.detail != null && item.detail !== false && <dd>{item.detail}</dd>}
        </div>
      ))}
    </dl>
  )
}
