import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StandardListRow } from './StandardListRow'
import { StandardDetail } from '../StandardDetail/StandardDetail'

export default {
  title: 'Platforms/Web/Views/Standard/List row',
  component: StandardListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standard" variant={variant}
    View={StandardListRow} Detail={StandardDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
