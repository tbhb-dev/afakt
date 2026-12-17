import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StatementSessionPanelEntry } from './StatementSessionPanelEntry'
import { StatementDetail } from '../StatementDetail/StatementDetail'

export default {
  title: 'Platforms/Web/Views/Statement/Session panel entry',
  component: StatementSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="statement" variant={variant}
    View={StatementSessionPanelEntry} Detail={StatementDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
