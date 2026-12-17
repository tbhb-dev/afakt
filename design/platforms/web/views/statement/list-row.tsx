import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function StatementListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Statement"
    className="rs-statement-list-row"
    labels={["Excerpt","Intent","Source turn","Utterance time"]}
  />
}
