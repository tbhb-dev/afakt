import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunbookSessionPanelEntry } from './RunbookSessionPanelEntry'
import { RunbookDetail } from '../RunbookDetail/RunbookDetail'

export default {
  title: 'Platforms/Web/Views/Runbook/Session panel entry',
  component: RunbookSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="runbook" variant={variant}
    View={RunbookSessionPanelEntry} Detail={RunbookDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
