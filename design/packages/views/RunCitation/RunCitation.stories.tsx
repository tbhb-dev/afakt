import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunCitation } from './RunCitation'
import { RunDetail } from '../RunDetail/RunDetail'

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
