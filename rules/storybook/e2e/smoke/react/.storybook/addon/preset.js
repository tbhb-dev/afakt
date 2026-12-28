// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An add-on of the consumer's own, named by a relative path in the main
// config. dev_test looks for its tag in the preview's head.
export const previewHead = (head = "") => `${head}<meta name="smoke-addon">`;
