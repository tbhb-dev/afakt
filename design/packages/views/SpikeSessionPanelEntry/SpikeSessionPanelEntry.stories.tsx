import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { SpikeSessionPanelEntry } from './SpikeSessionPanelEntry'
import { SpikeDetail } from '../SpikeDetail/SpikeDetail'

export default {
  title: 'Platforms/Web/Views/Spike/Session panel entry',
  component: SpikeSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="spike" variant={variant}
    View={SpikeSessionPanelEntry} Detail={SpikeDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
