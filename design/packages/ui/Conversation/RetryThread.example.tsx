// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Messages name their speaker, and the composer sends the next one.
import { Composer, Message } from './Conversation'

export default function RetryThread() {
  return (
    <div className="designed stack">
      <Message speaker="Ada Chen">Run 42 timed out on the release feed. Can we retry once?</Message>
      <Message speaker="coord">Retrying SG-179 with a 5s timeout.</Message>
      <Composer label="Reply" send={text => console.log('send', text)} />
    </div>
  )
}
