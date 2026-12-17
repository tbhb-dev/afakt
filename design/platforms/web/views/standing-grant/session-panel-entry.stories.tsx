import React from 'react'
import { RecordExample } from '../record-example'
import { StandingGrantSessionPanelEntry } from './session-panel-entry'
import { StandingGrantDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standing grant/Session panel entry',
  component: StandingGrantSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standing-grant" variant={variant}
    View={StandingGrantSessionPanelEntry} Detail={StandingGrantDetail} panel />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
