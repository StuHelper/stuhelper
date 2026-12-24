import 'dart:io' show Platform;

import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

abstract interface class SecureVault {
  Future<String?> read();
  Future<void> write(String refresh);
  Future<void> clear();
}

class DeviceVault implements SecureVault {
  static const _storage = FlutterSecureStorage(
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
      synchronizable: false,
    ),
    aOptions: AndroidOptions(
      storageCipherAlgorithm: StorageCipherAlgorithm.AES_GCM_NoPadding,
    ),
  );
  static const _key = 'stuhelper.refresh';

  @override
  Future<String?> read() => _storage.read(key: _key);
  @override
  Future<void> write(String refresh) =>
      _storage.write(key: _key, value: refresh);
  @override
  Future<void> clear() => _storage.delete(key: _key);
}

SecureVault platformVault() =>
    Platform.operatingSystem == 'ohos' ? AssetVault() : DeviceVault();

// No fallback to preferences when the OHOS channel is missing.
class AssetVault implements SecureVault {
  static const _channel = MethodChannel('org.stuhelper.app/vault');
  @override
  Future<String?> read() => _channel.invokeMethod<String>('read');
  @override
  Future<void> write(String refresh) =>
      _channel.invokeMethod<void>('write', {'refresh': refresh});
  @override
  Future<void> clear() => _channel.invokeMethod<void>('clear');
}
