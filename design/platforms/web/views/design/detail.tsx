import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function DesignDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-design-detail"
      layout="detail"
      label="title"
      fields={["approach", "author", "constraints", "revision"]}
      action="Submit revision"
      role="author or delegated agent"
    />
  )
}
