import React from 'react'
import { RecordExample } from '../record-example'
import { WorkflowCard } from './card'
import { WorkflowDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Workflow/Card',
  component: WorkflowCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="workflow" variant={variant}
    View={WorkflowCard} Detail={WorkflowDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
