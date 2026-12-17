import React from 'react'
import { RecordExampleRecordExample as RecordExample } from '@afakt/fixtures'
import { StandingGrantSessionPanelEntry } from './StandingGrantSessionPanelEntry'
import { StandingGrantDetail } from '../StandingGrantDetail/StandingGrantDetail'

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
