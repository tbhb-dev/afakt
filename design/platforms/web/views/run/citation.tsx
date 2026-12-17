import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function RunCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Run"
    className="rs-run-citation"
    labels={["Run key"]}
  />
}
