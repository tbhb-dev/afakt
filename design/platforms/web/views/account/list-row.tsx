import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function AccountListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-account-list-row"
      layout="list-row"
      label="handle"
      fields={["quota", "provider", "last use"]}
    />
  )
}
