import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
