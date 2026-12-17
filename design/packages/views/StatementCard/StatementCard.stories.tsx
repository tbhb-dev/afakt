import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StatementCard } from './StatementCard'
import { StatementDetail } from '../StatementDetail/StatementDetail'

export default {
  title: 'Platforms/Web/Views/Statement/Card',
  component: StatementCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="statement" variant={variant}
    View={StatementCard} Detail={StatementDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
