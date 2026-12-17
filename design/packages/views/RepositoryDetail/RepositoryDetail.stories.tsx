import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RepositoryDetail } from './RepositoryDetail'

export default {
  title: 'Platforms/Web/Views/Repository/Detail',
  component: RepositoryDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="detail" View={RepositoryDetail} Detail={RepositoryDetail} />
)
