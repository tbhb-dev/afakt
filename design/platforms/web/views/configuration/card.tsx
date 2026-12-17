import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function ConfigurationCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-card"
      layout="card"
      label="name"
      fields={["safe diff", "maintainer"]}
    />
  )
}
