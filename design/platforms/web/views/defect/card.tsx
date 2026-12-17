import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function DefectCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-card"
      layout="card"
      label="summary"
      fields={["broken contract", "owner"]}
    />
  )
}
