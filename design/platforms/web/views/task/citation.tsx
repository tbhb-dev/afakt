import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function TaskCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Task"
    className="rs-task-citation"
    labels={["Parent revision"]}
  />
}
