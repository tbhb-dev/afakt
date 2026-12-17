import React from 'react'
import { ChangeCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Change/Card',
  component: ChangeCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="card" View={ChangeCard} />
)
