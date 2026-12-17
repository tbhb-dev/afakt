import React from 'react'
import { RecordExample } from '../record-example'
import { RunCitation } from './citation'
import { RunDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Run/Citation',
  component: RunCitation,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="run" variant={variant}
    View={RunCitation} Detail={RunDetail} cited />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingRevision = () => example('MissingRevision')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
