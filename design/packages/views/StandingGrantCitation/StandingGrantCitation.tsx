import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandingGrantCitation.css'

export function StandingGrantCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Standing grant"
    className="rs-standing-grant-citation"
    labels={["Expiry"]}
  />
}
