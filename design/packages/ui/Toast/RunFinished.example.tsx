// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A toast reports a result the operator did not wait on, and closes itself after five seconds.
import { Toast } from './Toast'

export default function RunFinished() {
  return <Toast title="Run 42 finished">The release feed check passed on attempt 3.</Toast>
}
