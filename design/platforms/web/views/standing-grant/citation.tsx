import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function StandingGrantCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Standing grant"
    className="rs-standing-grant-citation"
    labels={["Expiry"]}
  />
}
