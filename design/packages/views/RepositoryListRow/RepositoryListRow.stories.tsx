import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RepositoryListRow } from './RepositoryListRow'
import { RepositoryDetail } from '../RepositoryDetail/RepositoryDetail'

export default {
  title: 'Platforms/Web/Views/Repository/List row',
  component: RepositoryListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="list-row" View={RepositoryListRow} Detail={RepositoryDetail} />
)
