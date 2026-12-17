import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ComponentListRow.css'

export function ComponentListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-list-row"
      layout="list-row"
      label="name"
      fields={["manifest path", "version", "manifest revision"]}
    />
  )
}
