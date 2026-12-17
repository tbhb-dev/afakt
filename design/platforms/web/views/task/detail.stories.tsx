import React from 'react'
import { RecordExample } from '../record-example'
import { TaskDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Task/Detail',
  component: TaskDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="task" variant={variant}
    View={TaskDetail} Detail={TaskDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
