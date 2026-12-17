import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReleaseCitation } from './citation'
import { ReleaseDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Release/Citation',
  component: ReleaseCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="citation" View={ReleaseCitation} Detail={ReleaseDetail} />
)
