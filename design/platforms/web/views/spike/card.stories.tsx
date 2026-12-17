import React from 'react'
import { RecordExample } from '../record-example'
import { SpikeCard } from './card'
import { SpikeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Spike/Card',
  component: SpikeCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="spike" variant={variant}
    View={SpikeCard} Detail={SpikeDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
