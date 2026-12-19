// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A long log stays collapsed under a summary, with the reason it matters in view.
import { Disclosure } from './Disclosure'

export default function BuildLog() {
  return (
    <div className="designed">
      <Disclosure reason="Unit tests failed in run-4183." summary="Show the test log · 3 lines">
        <pre>{[
          'FAIL design/packages/ui/DataTable/DataTable.test.tsx',
          '  sorts numeric columns in order',
          '  expected run-4184 before run-4183',
        ].join('\n')}</pre>
      </Disclosure>
    </div>
  )
}
