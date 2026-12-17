import React from 'react'
import { RecordExample } from '../record-example'
import { StandardListRow } from './list-row'
import { StandardDetail } from './detail'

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
