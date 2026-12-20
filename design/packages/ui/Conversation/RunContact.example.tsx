// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A contact card cites one record and opens its evidence.
import { ContactCard } from './Conversation'

export default function RunContact() {
  return (
    <div className="designed">
      <ContactCard kind="Run" id="Run 42" title="Release feed check" inspect={source => console.log('inspect', source)}>
        <span>Failed · 2 attempts</span>
      </ContactCard>
    </div>
  )
}
