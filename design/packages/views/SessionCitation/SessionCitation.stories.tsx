import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SessionCitation } from './SessionCitation'
import { SessionDetail } from '../SessionDetail/SessionDetail'

export default {
  title: 'Platforms/Web/Views/Session/Citation',
  component: SessionCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionCitation} Detail={SessionDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
