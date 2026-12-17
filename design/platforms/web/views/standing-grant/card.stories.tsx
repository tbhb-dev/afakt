import React from 'react'
import { RecordExample } from '../record-example'
import { StandingGrantCard } from './card'
import { StandingGrantDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Standing grant/Card',
  component: StandingGrantCard,
  parameters: { layout: 'fullscreen' },
}

function example(variant: string) {
  return <RecordExample object="standing-grant" variant={variant}
    View={StandingGrantCard} Detail={StandingGrantDetail} />
}

export const Typical = () => example('Typical')
export const LongText = () => example('LongText')
export const MissingFields = () => example('MissingFields')
export const Ended = () => example('Ended')
