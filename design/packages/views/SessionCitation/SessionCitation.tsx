import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SessionCitation.css'

export function SessionCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Session"
    className="rs-session-citation"
    labels={["Last activity"]}
  />
}
