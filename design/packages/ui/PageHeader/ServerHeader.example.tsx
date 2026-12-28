// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The top of a page, before the server's first answer and after it.
import React, { useState } from 'react'
import { Button } from '../Button/Button'
import { PageHeader } from './PageHeader'

export default function ServerHeader() {
  const [asOf, setAsOf] = useState<string>()
  return (
    <PageHeader title="Server" asOf={asOf}
      action={<Button onClick={() => setAsOf(new Date().toISOString())}>Refresh</Button>}>
      {asOf ? 'The server is running' : 'Asking the server'}
    </PageHeader>
  )
}
