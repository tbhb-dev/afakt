import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunbookCard } from './RunbookCard'
import { RunbookDetail } from '../RunbookDetail/RunbookDetail'

export default {
  title: 'Platforms/Web/Views/Runbook/Card',
  component: RunbookCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="runbook" variant={variant}
    View={RunbookCard} Detail={RunbookDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
