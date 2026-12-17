import React from 'react'
import { RecordExample } from '../record-example'
import { WorkflowCitation } from './citation'
import { WorkflowDetail } from './detail'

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
