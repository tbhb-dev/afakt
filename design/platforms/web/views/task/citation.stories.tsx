import React from 'react'
import { RecordExample } from '../record-example'
import { TaskCitation } from './citation'
import { TaskDetail } from './detail'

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
