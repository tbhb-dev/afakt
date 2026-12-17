import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ComponentCitation.css'

export function ComponentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-citation"
      layout="citation"
      label="name"
      fields={["manifest revision"]}
    />
  )
}
