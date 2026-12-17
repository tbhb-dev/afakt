import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ComponentCard.css'

export function ComponentCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-card"
      layout="card"
      label="name"
      fields={["manifest path", "maintainer"]}
    />
  )
}
