// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The page puts failed checks first, and the list keeps that order.
import { StateChip } from '../StateChip/StateChip'
import { StructuredList } from './StructuredList'

export default function ServerChecks() {
  return (
    <StructuredList
      label="Checks"
      items={[
        {
          id: 'nats',
          label: 'NATS',
          value: <StateChip state="Watch">Failed</StateChip>,
          detail: <>The server has lost its message bus. <a href="#nats">What to do</a></>,
        },
        { id: 'temporal', label: 'Temporal', value: <StateChip state="Ended">Passed</StateChip> },
      ]}
    />
  )
}
