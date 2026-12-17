import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
