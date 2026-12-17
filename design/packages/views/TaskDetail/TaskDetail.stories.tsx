import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { TaskDetail } from './TaskDetail'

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
