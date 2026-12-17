import React from 'react'
import { RecordExample } from '../record-example'
import { StatementSessionPanelEntry } from './session-panel-entry'
import { StatementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Statement/Session panel entry',
  component: StatementSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="statement" variant={variant}
    View={StatementSessionPanelEntry} Detail={StatementDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
