import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
