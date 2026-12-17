import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StandardCitation } from './StandardCitation'
import { StandardDetail } from '../StandardDetail/StandardDetail'

export default {
  title: 'Platforms/Web/Views/Standard/Citation',
  component: StandardCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standard" variant={variant}
    View={StandardCitation} Detail={StandardDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
