import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { WorkflowCitation } from './WorkflowCitation'
import { WorkflowDetail } from '../WorkflowDetail/WorkflowDetail'

export default {
  title: 'Platforms/Web/Views/Workflow/Citation',
  component: WorkflowCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="workflow" variant={variant}
    View={WorkflowCitation} Detail={WorkflowDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
