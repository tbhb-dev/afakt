import React from 'react'

export function InlineMessage({ children }: { children: React.ReactNode }) {
  return <span role="status">{children}</span>
}
