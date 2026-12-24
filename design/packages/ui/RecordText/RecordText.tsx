import React from 'react'

export function RecordText({ children }: {
  /** The text. IDs and numbers in it get the record style, and other elements stay as they are. */
  children: React.ReactNode
}) {
  return formatText(children)
}

function formatText(children: React.ReactNode): React.ReactNode {
  if (Array.isArray(children)) {
    // Adjacent strings form one anonymous item in flex and grid layouts.
    const items: React.ReactNode[] = []
    for (const child of React.Children.toArray(children)) {
      if (typeof child === 'string' || typeof child === 'number') {
        const last = items.at(-1)
        if (typeof last === 'string') items[items.length - 1] = last + child
        else items.push(String(child))
      } else items.push(child)
    }
    return React.Children.map(items, formatText)
  }
  if (React.isValidElement<{ children?: React.ReactNode }>(children) &&
      (children.type === React.Fragment || children.type === 'span')) {
    return React.cloneElement(children, {}, formatText(children.props.children))
  }
  if (typeof children === 'number') return <span className="record-id">{children}</span>
  if (typeof children !== 'string') return children
  const parts = children.split(/(\b[A-Za-z]+(?:-[A-Za-z]+)*-\d+(?:-[a-zA-Z0-9]+)*\b|#\d+\b|\bsha256:[0-9a-f]+(?:…[0-9a-f]+)?|\b[0-9a-f]{7,40}\b|\b[Rr]un \d+\b|\b[A-Za-z]*\d+(?:[.,–]\d+)*(?:%| ?(?:ms|s|min|minutes?|seconds?|h|hours?|days?|slots)\b)?)/)
  if (parts.length === 1) return children
  return <span>{parts.map((part, index) =>
    index % 2 ? <span key={index} className="record-id">{part}</span> : part
  )}</span>
}
