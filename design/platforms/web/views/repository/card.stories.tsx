import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RepositoryCard } from './card'
import { RepositoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Repository/Card',
  component: RepositoryCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="card" View={RepositoryCard} Detail={RepositoryDetail} />
)
