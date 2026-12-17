import React from 'react'
import { RecordExample } from '../record-example'
import { StatementListRow } from './list-row'
import { StatementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Statement/List row',
  component: StatementListRow,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="statement" variant={variant}
    View={StatementListRow} Detail={StatementDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Selected = () => example('Selected')
export const Ended = () => example('Ended')
