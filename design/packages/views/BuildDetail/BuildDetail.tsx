import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BuildDetail.css'

export function BuildDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-build-detail"
      layout="detail"
      label="branch"
      fields={["build key", "author agent", "part count", "attempt number"]}
      action="Inspect parts"
      role="reader"
    />
  )
}
