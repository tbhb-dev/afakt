import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function CommitDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-commit-detail"
      layout="detail"
      label="subject"
      fields={["hash", "author", "tree", "commit time"]}
      action="Compare parent"
      role="reader"
    />
  )
}
