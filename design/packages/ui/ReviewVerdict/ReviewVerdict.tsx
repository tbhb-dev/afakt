import React from 'react'

export function ReviewVerdict({ reviewer, verdict }: {
  reviewer: string
  verdict: 'Pending' | 'Approved' | 'Changes requested' | 'Commented' | 'Dismissed'
}) {
  return <span>{reviewer} · <strong>{verdict}</strong></span>
}
