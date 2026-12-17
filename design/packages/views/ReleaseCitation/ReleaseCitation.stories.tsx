import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReleaseCitation } from './ReleaseCitation'
import { ReleaseDetail } from '../ReleaseDetail/ReleaseDetail'

export default {
  title: 'Platforms/Web/Views/Release/Citation',
  component: ReleaseCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="citation" View={ReleaseCitation} Detail={ReleaseDetail} />
)
