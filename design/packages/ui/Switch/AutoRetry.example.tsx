// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A switch turns a setting on or off at once, without a save step.
import { Switch } from './Switch'

export default function AutoRetry() {
  return <Switch defaultChecked>Retry failed checks once</Switch>
}
