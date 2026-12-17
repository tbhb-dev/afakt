import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function CommitCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-commit-card"
      layout="card"
      label="subject"
      fields={["hash", "author"]}
    />
  )
}
