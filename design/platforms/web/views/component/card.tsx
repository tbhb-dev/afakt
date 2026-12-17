import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
