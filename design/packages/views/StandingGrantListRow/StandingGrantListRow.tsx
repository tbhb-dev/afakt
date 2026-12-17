import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandingGrantListRow.css'

export function StandingGrantListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Standing grant"
    className="rs-standing-grant-list-row"
    labels={["Name","Permitted act","Bounds","Expiry"]}
  />
}
