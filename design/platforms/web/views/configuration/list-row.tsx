import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function ConfigurationListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-list-row"
      layout="list-row"
      label="name"
      fields={["safe diff", "target", "revision digest"]}
    />
  )
}
