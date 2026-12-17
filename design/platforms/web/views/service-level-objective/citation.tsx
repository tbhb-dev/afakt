import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function ServiceLevelObjectiveCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Service level objective"
    className="rs-service-level-objective-citation"
    labels={["Evaluation time"]}
  />
}
