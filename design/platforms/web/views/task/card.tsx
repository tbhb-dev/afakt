import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function TaskCard(props: ViewProps) {
  return <Card {...props}
    kind="Task"
    className="rs-task-card"
    labels={["Work slice","Assignee"]}
  />
}
