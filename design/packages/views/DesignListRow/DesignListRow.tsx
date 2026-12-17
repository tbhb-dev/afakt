import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DesignListRow.css'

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
