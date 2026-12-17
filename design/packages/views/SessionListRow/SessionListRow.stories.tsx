import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SessionListRow } from './SessionListRow'
import { SessionDetail } from '../SessionDetail/SessionDetail'

export default {
  title: 'Platforms/Web/Views/Session/List row',
  component: SessionListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionListRow} Detail={SessionDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
