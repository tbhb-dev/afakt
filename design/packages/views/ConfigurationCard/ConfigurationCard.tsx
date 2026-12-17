import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ConfigurationCard.css'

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
