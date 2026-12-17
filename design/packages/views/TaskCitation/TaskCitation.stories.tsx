import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { TaskCitation } from './TaskCitation'
import { TaskDetail } from '../TaskDetail/TaskDetail'

export default {
  title: 'Platforms/Web/Views/Task/Citation',
  component: TaskCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="task" variant={variant}
    View={TaskCitation} Detail={TaskDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
