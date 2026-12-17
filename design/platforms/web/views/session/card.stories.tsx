import React from 'react'
import { RecordExample } from '../record-example'
import { SessionCard } from './card'
import { SessionDetail } from './detail'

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
