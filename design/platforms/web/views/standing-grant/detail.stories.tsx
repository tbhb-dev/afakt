import React from 'react'
import { RecordExample } from '../record-example'
import { StandingGrantDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standing grant/Detail',
  component: StandingGrantDetail,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standing-grant" variant={variant}
    View={StandingGrantDetail} Detail={StandingGrantDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
