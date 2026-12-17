import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function SessionListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Session"
    className="rs-session-list-row"
    labels={["Subject","Current goal","Active agent","Last activity"]}
  />
}
