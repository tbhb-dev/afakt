import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function SpikeCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Spike"
    className="rs-spike-citation"
    labels={["Trial revision"]}
  />
}
