import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function DesignListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-design-list-row"
      layout="list-row"
      label="title"
      fields={["approach", "constraints", "revision"]}
    />
  )
}
