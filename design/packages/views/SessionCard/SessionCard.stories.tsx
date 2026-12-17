import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SessionCard } from './SessionCard'
import { SessionDetail } from '../SessionDetail/SessionDetail'

export default {
  title: 'Platforms/Web/Views/Session/Card',
  component: SessionCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionCard} Detail={SessionDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
