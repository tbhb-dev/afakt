<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Apple clients

The Mac shell opens an empty document in a private WebKit view. The iPhone and iPad share one SwiftUI app. Both run offline without local services.

## Building and testing

Use the Xcode version in `.bazelrc`. Specify the targets because wildcard builds skip them. The mobile target runs in the simulator.

```sh
bazelisk build //apple/macOS:AfaktMac //apple/iOS:AfaktMobile
bazelisk test //apple:factory_views_test //apple/macOS:AfaktMacTests
```

## Module boundaries

Follow [RFC-0018's client layout](../docs/src/content/docs/knowledge/rfcs/0018-module-layout/web.md). Each app sets up its windows, navigation, and connections between features. Keep WebKit in the Mac target. Put a view in `FactoryViews` when both apps need it.

Give each new product area a Swift library under `apple/modules/` with its own BUILD file and tests. For example, Inbox would track the selected request and how it displays a newer answer. The server decides who may answer. Keep the types inside the library by default. Expose the entry view and only the values its caller supplies.

Enable the Swift layering checks in each package to catch imports through indirect dependencies and unused dependencies. Use Bazel visibility to name the packages that may depend on the library. If two areas need each other, have the app compose them. Keep generated API types at the edge where the feature reads the response.
