import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DefectCitation.css'

export function DefectCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-citation"
      layout="citation"
      label="summary"
      fields={["observed version"]}
    />
  )
}
