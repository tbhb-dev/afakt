import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { RunSessionPanelEntry } from './RunSessionPanelEntry'
import { RunDetail } from '../RunDetail/RunDetail'

export default {
  title: 'Platforms/Web/Views/Run/Session panel entry',
  component: RunSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="run" variant={variant}
    View={RunSessionPanelEntry} Detail={RunDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
export const Initial = () => example('Initial')
export const Fault = () => example('Fault')
