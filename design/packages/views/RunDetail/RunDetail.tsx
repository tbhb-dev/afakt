import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunDetail.css'

export function RunDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Run"
    className="rs-run-detail"
    labels={["Stage","Agent","Output","Run key"]}
    action="Inspect output" role="reader"
  />
}
