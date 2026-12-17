import React from 'react'
import { ChoreDetail } from './ChoreDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Chore/Detail',
  component: ChoreDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="detail" View={ChoreDetail} />
)
