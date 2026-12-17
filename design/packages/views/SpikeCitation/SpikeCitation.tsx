import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SpikeCitation.css'

export function SpikeCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Spike"
    className="rs-spike-citation"
    labels={["Trial revision"]}
  />
}
