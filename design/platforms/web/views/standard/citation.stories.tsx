import React from 'react'
import { RecordExample } from '../record-example'
import { StandardCitation } from './citation'
import { StandardDetail } from './detail'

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
