import React from 'react'
import { RecordExample } from '../record-example'
import { TaskCard } from './card'
import { TaskDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Task/Card',
  component: TaskCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="task" variant={variant}
    View={TaskCard} Detail={TaskDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
