import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SessionListRow.css'

export function SessionListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Session"
    className="rs-session-list-row"
    labels={["Subject","Current goal","Active agent","Last activity"]}
  />
}
