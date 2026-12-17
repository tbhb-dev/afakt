import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function StandardCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Standard"
    className="rs-standard-citation"
    labels={["Effective revision"]}
  />
}
