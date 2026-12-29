// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Short facts need no detail.
import { StructuredList } from './StructuredList'

export default function ServerFacts() {
  return (
    <StructuredList
      label="Server"
      items={[
        { id: 'address', label: 'Address', value: 'https://afakt.example.com' },
        { id: 'version', label: 'Version', value: '0.1.0' },
      ]}
    />
  )
}
