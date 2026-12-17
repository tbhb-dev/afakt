import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BriefCard.css'

export function BriefCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-card"
      layout="card"
      label="goal"
      fields={["required output", "issuer"]}
    />
  )
}
