import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunbookCitation } from './RunbookCitation'
import { RunbookDetail } from '../RunbookDetail/RunbookDetail'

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
