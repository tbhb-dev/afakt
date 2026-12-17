import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StatementCitation } from './StatementCitation'
import { StatementDetail } from '../StatementDetail/StatementDetail'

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
