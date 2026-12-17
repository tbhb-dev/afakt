import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function RunbookCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Runbook"
    className="rs-runbook-citation"
    labels={["Last rehearsal"]}
  />
}
