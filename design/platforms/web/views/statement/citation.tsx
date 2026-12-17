import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function StatementCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Statement"
    className="rs-statement-citation"
    labels={["Utterance time"]}
  />
}
