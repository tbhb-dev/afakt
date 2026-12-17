import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StatementDetail.css'

export function StatementDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Statement"
    className="rs-statement-detail"
    labels={["Intent","Author","Source turn","Utterance time"]}
    action="Propose plan" role="author or delegated agent"
  />
}
