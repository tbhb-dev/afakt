// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { addons } from "storybook/manager-api";
import { create } from "storybook/theming";

// dist_test looks for this title in the built Storybook's sidebar.
addons.setConfig({
  theme: create({ base: "light", brandTitle: "Smoke design system", brandImage: null }),
});
