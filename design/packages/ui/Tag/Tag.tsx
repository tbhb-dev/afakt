import React from 'react'
import './Tag.css'

export function Tag({ children }: { children: React.ReactNode }) {
  return <span className="record-tag">{children}</span>
}
