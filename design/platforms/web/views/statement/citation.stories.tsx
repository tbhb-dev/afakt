import React from 'react'
import { RecordExample } from '../record-example'
import { StatementCitation } from './citation'
import { StatementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Statement/Citation',
  component: StatementCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="statement" variant={variant}
    View={StatementCitation} Detail={StatementDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
