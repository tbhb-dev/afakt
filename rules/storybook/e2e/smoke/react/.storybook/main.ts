// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export default {
  stories: ["../src/**/*.mdx", "../src/**/*.stories.tsx"],
  // One add-on from the consumer's node_modules, one of its own.
  addons: ["@storybook/addon-docs", "./addon"],
};
