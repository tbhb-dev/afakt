import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CommitCitation.css'

export function CommitCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-commit-citation"
      layout="citation"
      label="subject"
      fields={["commit time"]}
    />
  )
}
