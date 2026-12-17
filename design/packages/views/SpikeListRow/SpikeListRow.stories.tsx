import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SpikeListRow } from './SpikeListRow'
import { SpikeDetail } from '../SpikeDetail/SpikeDetail'

export default {
  title: 'Platforms/Web/Views/Spike/List row',
  component: SpikeListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="spike" variant={variant}
    View={SpikeListRow} Detail={SpikeDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
