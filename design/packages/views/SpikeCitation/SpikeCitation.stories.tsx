import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SpikeCitation } from './SpikeCitation'
import { SpikeDetail } from '../SpikeDetail/SpikeDetail'

export default {
  title: 'Platforms/Web/Views/Spike/Citation',
  component: SpikeCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="spike" variant={variant}
    View={SpikeCitation} Detail={SpikeDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
