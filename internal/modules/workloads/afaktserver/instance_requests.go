// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import "context"

// EnterRequest adds a request of an instance to the open ones. Its context ends
// when the instance ends, with workloads.ErrInstanceEnded as the cause. Call done
// when the request is over.
//
// Enter first, and check the instance's record after that. In the other order, the
// instance can end between the two, and the request stays open. The ID is in the
// form that [Module.GetInstance] returns. A read or a write that watches no
// context doesn't end by itself: unblock it with [context.AfterFunc].
func (m *Module) EnterRequest(
	ctx context.Context, instanceID string,
) (context.Context, func()) {
	return m.requests.Enter(ctx, instanceID)
}
