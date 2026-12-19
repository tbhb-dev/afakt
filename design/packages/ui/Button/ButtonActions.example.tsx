// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One primary action beside its alternatives, with a disabled duplicate.
import { Button } from './Button'

export default function ButtonActions() {
  return (
    <div className="row">
      <Button primary>Submit for refinement</Button>
      <Button>Cancel</Button>
      <Button disabled>Submit</Button>
    </div>
  )
}
