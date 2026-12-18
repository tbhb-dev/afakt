import React from 'react'
import './InlineCode.css'

export function InlineCode({ children }: { children: string }) {
  return <code className="afakt-code">{children}</code>
}
