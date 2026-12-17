import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AccountCitation.css'

export function AccountCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-account-citation"
      layout="citation"
      label="handle"
      fields={["last use"]}
    />
  )
}
