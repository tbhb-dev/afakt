import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunbookListRow.css'

export function RunbookListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Runbook"
    className="rs-runbook-list-row"
    labels={["Title","Entry condition","Verification","Last rehearsal"]}
  />
}
