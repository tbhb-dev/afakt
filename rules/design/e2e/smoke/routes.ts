// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

const stops: Record<string, string> = { Open: 'opened', Reviewed: 'reviewed' }

export const routes = {
  review: { stops, edges: [['Open', 'Reviewed', 'Review']] },
}
