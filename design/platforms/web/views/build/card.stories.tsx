import React from 'react'
import { BuildCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Build/Card',
  component: BuildCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="card" View={BuildCard} />
)
