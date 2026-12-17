import React from 'react'
import { CheckRunDetail } from './CheckRunDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Check run/Detail',
  component: CheckRunDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="detail" View={CheckRunDetail} />
)
