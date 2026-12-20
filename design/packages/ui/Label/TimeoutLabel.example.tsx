// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The label names the field and marks it optional.
import { Label } from './Label'

export default function TimeoutLabel() {
  return (
    <div className="rx-stack">
      <Label htmlFor="feed-timeout">Feed timeout <span className="muted">Optional</span></Label>
      <input id="feed-timeout" className="rx-input" defaultValue="5s" />
    </div>
  )
}
