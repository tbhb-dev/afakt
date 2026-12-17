import React from 'react'
import { BuildDetail } from './BuildDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Build/Detail',
  component: BuildDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="detail" View={BuildDetail} />
)
