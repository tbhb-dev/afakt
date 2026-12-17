import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function DefectCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-citation"
      layout="citation"
      label="summary"
      fields={["observed version"]}
    />
  )
}
