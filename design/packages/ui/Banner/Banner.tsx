import React from 'react'

export function Banner({ children }: { children: React.ReactNode }) {
  return <div className="rx-panel" role="status">{children}</div>
}
