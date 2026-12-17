import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function RunbookListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Runbook"
    className="rs-runbook-list-row"
    labels={["Title","Entry condition","Verification","Last rehearsal"]}
  />
}
