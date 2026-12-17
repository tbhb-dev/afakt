import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SessionDetail } from './SessionDetail'

export default {
  title: 'Platforms/Web/Views/Session/Detail',
  component: SessionDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionDetail} Detail={SessionDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
