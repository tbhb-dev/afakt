import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
