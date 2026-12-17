import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DefectCard.css'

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
