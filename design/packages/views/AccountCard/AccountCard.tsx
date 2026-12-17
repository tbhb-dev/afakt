import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AccountCard.css'

export function AccountCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-account-card"
      layout="card"
      label="handle"
      fields={["quota", "custodian"]}
    />
  )
}
