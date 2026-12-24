import React from 'react'

export function QualityMark({ quality }: {
  /** What limits the value beside the mark. */
  quality: 'Stale' | 'Unknown' | 'Partial' | 'Estimated'
}) {
  return <strong className="afakt-label">{quality}</strong>
}
