import React from 'react'
import { RecordExample } from '../record-example'
import { SessionCitation } from './citation'
import { SessionDetail } from './detail'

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
