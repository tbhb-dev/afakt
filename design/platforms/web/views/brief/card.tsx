import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
