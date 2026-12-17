import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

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
