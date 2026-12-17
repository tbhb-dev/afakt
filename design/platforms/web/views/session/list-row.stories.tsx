import React from 'react'
import { RecordExample } from '../record-example'
import { SessionListRow } from './list-row'
import { SessionDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Session/List row',
  component: SessionListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionListRow} Detail={SessionDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
