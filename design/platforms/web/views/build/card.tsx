import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
