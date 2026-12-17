import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function RunListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Run"
    className="rs-run-list-row"
    labels={["Job kind","Stage","Output","Run key"]}
  />
}
