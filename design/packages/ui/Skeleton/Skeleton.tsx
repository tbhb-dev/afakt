import React from 'react'
import './Skeleton.css'

export function Skeleton({ lines = 1 }: { lines?: number }) {
  return (
    <div aria-hidden="true" className="rx-stack">
      {Array.from({ length: lines }, (_, index) => <div key={index} className="skeleton-line" />)}
    </div>
  )
}
