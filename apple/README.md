<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Apple clients

The Mac shell opens a page with the app name in a private WebKit view. The iPhone and iPad share one SwiftUI app. Both run offline without local services.

## Building and testing

Use the Xcode version in `.bazelrc`. Specify the targets because wildcard builds skip them. CI doesn't build or test these targets yet.

```sh
bazelisk build //apple/macOS:AfaktMac //apple/iOS:AfaktMobile
bazelisk test //apple/macOS:AfaktMacTests
```

Run the Mac app or open the mobile app in the simulator.

```sh
bazelisk run //apple/macOS:AfaktMac
bazelisk run //apple/iOS:AfaktMobile
```
