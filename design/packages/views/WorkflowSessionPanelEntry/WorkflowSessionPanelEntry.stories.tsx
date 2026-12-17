import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { WorkflowSessionPanelEntry } from './WorkflowSessionPanelEntry'
import { WorkflowDetail } from '../WorkflowDetail/WorkflowDetail'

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
