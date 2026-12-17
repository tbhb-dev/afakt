import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandardListRow.css'

export function StandardListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Standard"
    className="rs-standard-list-row"
    labels={["Title","Rule","Scope","Effective revision"]}
  />
}
