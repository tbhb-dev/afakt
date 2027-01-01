<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Apple clients

The Mac shell opens a page with the app name in a private WebKit view. The iPhone and iPad share one SwiftUI app. Both run offline without local services.

## Building and testing

Use the Xcode version in `.bazelrc`. Specify the targets because wildcard builds skip them. The mobile target runs in the simulator.

```sh
bazelisk build //apple/macOS:AfaktMac //apple/iOS:AfaktMobile
bazelisk test //apple/macOS:AfaktMacTests
```
