import React from 'react'
import './InlineCode.css'

export function InlineCode({ children }: {
  /** The code, as one string. */
  children: string
}) {
  return <code className="afakt-code">{children}</code>
}
