import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunCitation.css'

export function RunCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Run"
    className="rs-run-citation"
    labels={["Run key"]}
  />
}
