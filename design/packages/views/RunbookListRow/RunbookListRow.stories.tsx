import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunbookListRow } from './RunbookListRow'
import { RunbookDetail } from '../RunbookDetail/RunbookDetail'

export default {
  title: 'Platforms/Web/Views/Runbook/List row',
  component: RunbookListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="runbook" variant={variant}
    View={RunbookListRow} Detail={RunbookDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
