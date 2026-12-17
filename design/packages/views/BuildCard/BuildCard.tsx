import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BuildCard.css'

export function BuildCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-build-card"
      layout="card"
      label="branch"
      fields={["build key", "author agent"]}
    />
  )
}
