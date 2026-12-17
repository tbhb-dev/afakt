import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunbookCitation.css'

export function RunbookCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Runbook"
    className="rs-runbook-citation"
    labels={["Last rehearsal"]}
  />
}
