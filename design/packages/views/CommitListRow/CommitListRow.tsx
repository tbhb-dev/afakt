import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CommitListRow.css'

export function CommitListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-commit-list-row"
      layout="list-row"
      label="subject"
      fields={["hash", "tree", "commit time"]}
    />
  )
}
