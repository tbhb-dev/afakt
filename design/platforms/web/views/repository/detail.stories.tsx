import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RepositoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Repository/Detail',
  component: RepositoryDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="detail" View={RepositoryDetail} Detail={RepositoryDetail} />
)
