import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DefectDetail.css'

export function DefectDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-detail"
      layout="detail"
      label="summary"
      fields={["broken contract", "owner", "reproduction steps", "observed version"]}
      action="Attach reproduction"
      role="reporter or delegated agent"
    />
  )
}
