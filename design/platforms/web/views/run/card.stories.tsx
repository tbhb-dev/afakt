import React from 'react'
import { RecordExample } from '../record-example'
import { RunCard } from './card'
import { RunDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Run/Card',
  component: RunCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="run" variant={variant}
    View={RunCard} Detail={RunDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
