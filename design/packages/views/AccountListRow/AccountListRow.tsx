import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AccountListRow.css'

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
