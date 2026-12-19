import React from 'react'

export function QueuePosition({ position }: { position: number | null }) {
  return (
    <span>
      Merge queue · {position === null ? 'Not queued' : <span className="record-id">{position}</span>}
    </span>
  )
}
