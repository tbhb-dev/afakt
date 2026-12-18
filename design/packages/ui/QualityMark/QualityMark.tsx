import React from 'react'

export function QualityMark({ quality }: { quality: 'Stale' | 'Unknown' | 'Partial' | 'Estimated' }) {
  return <strong className="afakt-label">{quality}</strong>
}
