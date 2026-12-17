import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StatementCitation.css'

export function StatementCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Statement"
    className="rs-statement-citation"
    labels={["Utterance time"]}
  />
}
