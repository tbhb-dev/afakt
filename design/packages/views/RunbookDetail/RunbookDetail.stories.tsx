import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunbookDetail } from './RunbookDetail'

export default {
  title: 'Platforms/Web/Views/Runbook/Detail',
  component: RunbookDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="runbook" variant={variant}
    View={RunbookDetail} Detail={RunbookDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
