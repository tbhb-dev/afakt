import React from 'react'
import { BriefCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Brief/Card',
  component: BriefCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="card" View={BriefCard} />
)
