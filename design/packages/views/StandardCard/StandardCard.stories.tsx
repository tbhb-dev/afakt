import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StandardCard } from './StandardCard'
import { StandardDetail } from '../StandardDetail/StandardDetail'

export default {
  title: 'Platforms/Web/Views/Standard/Card',
  component: StandardCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standard" variant={variant}
    View={StandardCard} Detail={StandardDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
