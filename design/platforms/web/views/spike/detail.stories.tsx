import React from 'react'
import { RecordExample } from '../record-example'
import { SpikeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Spike/Detail',
  component: SpikeDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="spike" variant={variant}
    View={SpikeDetail} Detail={SpikeDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
