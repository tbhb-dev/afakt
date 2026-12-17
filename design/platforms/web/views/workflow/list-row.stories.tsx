import React from 'react'
import { RecordExample } from '../record-example'
import { WorkflowListRow } from './list-row'
import { WorkflowDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Workflow/List row',
  component: WorkflowListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="workflow" variant={variant}
    View={WorkflowListRow} Detail={WorkflowDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
