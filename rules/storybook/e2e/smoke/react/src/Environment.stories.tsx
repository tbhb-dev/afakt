// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { expect } from "storybook/test";

export default { title: "Environment" };

// Some libraries render differently when NODE_ENV is "test".
export const Development = {
  render: () => <p>Development</p>,
  play: () => expect(process.env.NODE_ENV).toBe("development"),
};
