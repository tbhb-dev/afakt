import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function CheckRunDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-detail"
      layout="detail"
      label="check name"
      fields={["conclusion", "provider", "head revision", "attempt number"]}
      action="Request rerun"
      role="maintainer or delegated agent"
    />
  )
}
