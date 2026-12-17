import React from 'react'
import { RecordExample } from '../record-example'
import { RunbookCitation } from './citation'
import { RunbookDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Runbook/Citation',
  component: RunbookCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="runbook" variant={variant}
    View={RunbookCitation} Detail={RunbookDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
