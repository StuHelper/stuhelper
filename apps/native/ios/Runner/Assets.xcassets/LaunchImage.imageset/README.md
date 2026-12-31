# iOS launch images

For a managed copy, update the source template or the host's assembly rules. Local changes in a synchronized asset catalog will be overwritten.

To update the shared template on macOS, run `open apps/native/ios/Runner.xcworkspace` from the StuHelper repository root. In Xcode, choose **Runner → Assets.xcassets → LaunchImage**. Supply all three scales and keep the filenames in `Contents.json`.

| Scale | File |
| --- | --- |
| 1x | `LaunchImage.png` |
| 2x | `LaunchImage@2x.png` |
| 3x | `LaunchImage@3x.png` |
