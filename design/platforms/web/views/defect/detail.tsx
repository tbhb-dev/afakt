import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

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
