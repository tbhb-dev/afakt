import React from 'react'
import { ChangeDetail } from './ChangeDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Change/Detail',
  component: ChangeDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="detail" View={ChangeDetail} />
)
