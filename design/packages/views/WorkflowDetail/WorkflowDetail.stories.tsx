import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { WorkflowDetail } from './WorkflowDetail'

export default {
  title: 'Platforms/Web/Views/Workflow/Detail',
  component: WorkflowDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="workflow" variant={variant}
    View={WorkflowDetail} Detail={WorkflowDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
