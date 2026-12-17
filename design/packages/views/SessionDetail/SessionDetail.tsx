import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SessionDetail.css'

export function SessionDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Session"
    className="rs-session-detail"
    labels={["Current goal","Delegating person","Active agent","Last activity"]}
    action="Pause delegation" role="delegating person"
  />
}
