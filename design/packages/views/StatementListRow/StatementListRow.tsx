import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StatementListRow.css'

export function StatementListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Statement"
    className="rs-statement-list-row"
    labels={["Excerpt","Intent","Source turn","Utterance time"]}
  />
}
