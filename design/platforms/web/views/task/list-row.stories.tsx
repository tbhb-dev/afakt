import React from 'react'
import { RecordExample } from '../record-example'
import { TaskListRow } from './list-row'
import { TaskDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Task/List row',
  component: TaskListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="task" variant={variant}
    View={TaskListRow} Detail={TaskDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
