import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AccountDetail.css'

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
