import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function StandingGrantListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Standing grant"
    className="rs-standing-grant-list-row"
    labels={["Name","Permitted act","Bounds","Expiry"]}
  />
}
