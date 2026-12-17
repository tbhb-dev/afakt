import React from 'react'
import { ChoreCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Chore/Card',
  component: ChoreCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="card" View={ChoreCard} />
)
