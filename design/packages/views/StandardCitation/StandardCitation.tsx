import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandardCitation.css'

export function StandardCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Standard"
    className="rs-standard-citation"
    labels={["Effective revision"]}
  />
}
