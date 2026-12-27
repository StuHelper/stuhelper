import 'package:pigeon/pigeon.dart';

@ConfigurePigeon(
  PigeonOptions(
    dartPackageName: 'stuhelper_native',
    dartOut: 'lib/platform/platform_bridge.gen.dart',
    kotlinOut: 'android/app/src/main/kotlin/org/stuhelper/stuhelper_native/PlatformBridge.gen.kt',
    kotlinOptions: KotlinOptions(package: 'org.stuhelper.stuhelper_native'),
    swiftOut: 'ios/Runner/PlatformBridge.gen.swift',
  ),
)
// Keep method arguments primitive so ArkTS can use StandardMessageCodec.
@HostApi()
abstract class PushPort {
  bool isSupported();
  @async
  void initialize();
  @async
  bool requestPermission();
  @async
  String? registrationToken();
  @async
  void stop();
  void clearNotificationsAndBadge();
}

@FlutterApi()
abstract class PushEvents {
  void tokenChanged(String token);
  void notificationOpened(String envelope);
}

@HostApi()
abstract class LocalAuthenticationPort {
  bool hardwareAvailable();
  @async
  bool confirmSensitiveAction(String purpose);
  void cancel();
}

// Protected operations must use a key bound to the current biometric set.
// Only unsealRefresh and confirmSensitiveAction may present a prompt.
@HostApi()
abstract class SecureVault {
  bool isBiometricProtected();
  @async
  void sealRefresh(String refresh);
  @async
  String unsealRefresh();
  @async
  void clear();
}

enum BridgeError { unavailable, cancelled, lockedOut, keyInvalidated, failed }
