// Generated from pigeons/platform_bridge.dart. Do not edit.
// Pass decoded StandardMessageCodec messages to handle. A distribution may
// install hardware handlers here. Unsupported methods always fail closed.
export const hostChannels: string[] = [
  'dev.flutter.pigeon.stuhelper_native.PushPort.isSupported',
  'dev.flutter.pigeon.stuhelper_native.PushPort.initialize',
  'dev.flutter.pigeon.stuhelper_native.PushPort.requestPermission',
  'dev.flutter.pigeon.stuhelper_native.PushPort.registrationToken',
  'dev.flutter.pigeon.stuhelper_native.PushPort.stop',
  'dev.flutter.pigeon.stuhelper_native.PushPort.clearNotificationsAndBadge',
  'dev.flutter.pigeon.stuhelper_native.LocalAuthenticationPort.hardwareAvailable',
  'dev.flutter.pigeon.stuhelper_native.LocalAuthenticationPort.confirmSensitiveAction',
  'dev.flutter.pigeon.stuhelper_native.LocalAuthenticationPort.cancel',
  'dev.flutter.pigeon.stuhelper_native.SecureVault.isBiometricProtected',
  'dev.flutter.pigeon.stuhelper_native.SecureVault.sealRefresh',
  'dev.flutter.pigeon.stuhelper_native.SecureVault.unsealRefresh',
  'dev.flutter.pigeon.stuhelper_native.SecureVault.clear',
]
export const flutterChannels: string[] = [
  'dev.flutter.pigeon.stuhelper_native.PushEvents.tokenChanged',
  'dev.flutter.pigeon.stuhelper_native.PushEvents.notificationOpened',
]
export enum BridgeError {
  unavailable = 'unavailable',
  cancelled = 'cancelled',
  lockedOut = 'lockedOut',
  keyInvalidated = 'keyInvalidated',
  failed = 'failed',
}

export class PlatformBridge {
  handle(channel: string, args: Array<string> | null): Array<string | boolean | null> {
    if (!hostChannels.includes(channel)) return [BridgeError.failed, null, null]
    switch (channel) {
      case 'dev.flutter.pigeon.stuhelper_native.PushPort.isSupported':
      case 'dev.flutter.pigeon.stuhelper_native.LocalAuthenticationPort.hardwareAvailable':
        return [false]
      default:
        return [BridgeError.unavailable, null, null]
    }
  }
}
