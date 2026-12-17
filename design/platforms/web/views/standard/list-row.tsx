import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function StandardListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Standard"
    className="rs-standard-list-row"
    labels={["Title","Rule","Scope","Effective revision"]}
  />
}
