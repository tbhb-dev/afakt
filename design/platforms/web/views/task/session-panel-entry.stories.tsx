import React from 'react'
import { RecordExample } from '../record-example'
import { TaskSessionPanelEntry } from './session-panel-entry'
import { TaskDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Task/Session panel entry',
  component: TaskSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="task" variant={variant}
    View={TaskSessionPanelEntry} Detail={TaskDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
