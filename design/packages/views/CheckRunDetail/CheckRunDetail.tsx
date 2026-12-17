import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CheckRunDetail.css'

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
