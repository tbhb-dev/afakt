import React from 'react'
import { RecordExample } from '../record-example'
import { StatementCard } from './card'
import { StatementDetail } from './detail'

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
