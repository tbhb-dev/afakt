import React from 'react'
import { RecordExample } from '../record-example'
import { WorkflowSessionPanelEntry } from './session-panel-entry'
import { WorkflowDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Workflow/Session panel entry',
  component: WorkflowSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="workflow" variant={variant}
    View={WorkflowSessionPanelEntry} Detail={WorkflowDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
