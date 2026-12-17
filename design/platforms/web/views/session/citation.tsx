import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function SessionCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Session"
    className="rs-session-citation"
    labels={["Last activity"]}
  />
}
