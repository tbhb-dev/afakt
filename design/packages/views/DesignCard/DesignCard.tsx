import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DesignCard.css'

export function DesignCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-design-card"
      layout="card"
      label="title"
      fields={["approach", "author"]}
    />
  )
}
