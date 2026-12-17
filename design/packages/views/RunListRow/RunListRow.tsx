import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunListRow.css'

export function RunListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Run"
    className="rs-run-list-row"
    labels={["Job kind","Stage","Output","Run key"]}
  />
}
