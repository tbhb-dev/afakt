import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function AccountDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-account-detail"
      layout="detail"
      label="handle"
      fields={["quota", "custodian", "provider", "last use"]}
      action="Suspend access"
      role="identity administrator"
    />
  )
}
