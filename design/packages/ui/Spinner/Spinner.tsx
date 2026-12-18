import React from 'react'
import './Spinner.css'

export function Spinner({ children }: { children: React.ReactNode }) {
  return <span className="rx-row" role="status"><span className="busy-ring" aria-hidden="true" />{children}</span>
}
