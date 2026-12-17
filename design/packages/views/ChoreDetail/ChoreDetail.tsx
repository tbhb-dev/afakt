import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChoreDetail.css'

export function ChoreDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-chore-detail"
      layout="detail"
      label="title"
      fields={["maintenance scope", "owner", "invariant", "base revision"]}
      action="Record verification"
      role="maintainer or delegated agent"
    />
  )
}
