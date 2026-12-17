import React from 'react'
import { BriefDetail } from './BriefDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Brief/Detail',
  component: BriefDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="detail" View={BriefDetail} />
)
