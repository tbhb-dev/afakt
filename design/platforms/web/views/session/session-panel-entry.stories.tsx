import React from 'react'
import { RecordExample } from '../record-example'
import { SessionSessionPanelEntry } from './session-panel-entry'
import { SessionDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Session/Session panel entry',
  component: SessionSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="session" variant={variant}
    View={SessionSessionPanelEntry} Detail={SessionDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
