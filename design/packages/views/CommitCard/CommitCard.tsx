import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CommitCard.css'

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
