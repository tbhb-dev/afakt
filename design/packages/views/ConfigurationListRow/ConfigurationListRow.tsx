import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ConfigurationListRow.css'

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
