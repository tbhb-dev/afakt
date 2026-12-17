import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
