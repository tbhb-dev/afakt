// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { createElement } from "react";
import { expect, waitFor } from "storybook/test";

export default { title: "Notice" };

// The preview defines the element, with a package that no story imports.
export const FromPreview = {
  render: () => createElement("smoke-notice"),
  play: ({ canvasElement }: { canvasElement: HTMLElement }) =>
    waitFor(() =>
      expect(canvasElement.querySelector("smoke-notice")?.shadowRoot?.textContent).toContain(
        "Hello from the preview",
      ),
    ),
};
