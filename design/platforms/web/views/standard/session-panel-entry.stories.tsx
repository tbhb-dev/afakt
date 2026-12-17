import React from 'react'
import { RecordExample } from '../record-example'
import { StandardSessionPanelEntry } from './session-panel-entry'
import { StandardDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standard/Session panel entry',
  component: StandardSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standard" variant={variant}
    View={StandardSessionPanelEntry} Detail={StandardDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
