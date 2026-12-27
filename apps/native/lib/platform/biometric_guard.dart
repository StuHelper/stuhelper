import 'package:flutter/services.dart';

import 'platform_bridge.gen.dart' as bridge;
import 'secure_vault.dart';

enum SensitiveAction { accountChange, export }

abstract interface class LocalAuthenticationPort {
  Future<bool> hardwareAvailable();
  Future<bool> confirm(SensitiveAction action);
  Future<void> cancel();
  Future<void> seal(String refresh);
  Future<String> unseal();
  Future<void> delete();
}

class PigeonLocalAuthenticationPort implements LocalAuthenticationPort {
  final _auth = bridge.LocalAuthenticationPort();
  final _vault = bridge.SecureVault();

  @override
  Future<bool> hardwareAvailable() => _auth.hardwareAvailable();
  @override
  Future<bool> confirm(SensitiveAction action) =>
      _auth.confirmSensitiveAction(action.name);
  @override
  Future<void> cancel() => _auth.cancel();
  @override
  Future<void> seal(String refresh) async {
    await _vault.sealRefresh(refresh);
    if (!await _vault.isBiometricProtected()) {
      await _vault.clear();
      throw PlatformException(code: bridge.BridgeError.failed.name);
    }
  }

  @override
  Future<String> unseal() async {
    if (!await _vault.isBiometricProtected()) {
      throw PlatformException(code: bridge.BridgeError.keyInvalidated.name);
    }
    return _vault.unsealRefresh();
  }

  @override
  Future<void> delete() => _vault.clear();
}

// Select this vault only after opt-in. It has no reference to an unprotected
// store. Startup and refresh-on-401 must never present a biometric prompt.
final class BiometricGuard implements SecureVault {
  BiometricGuard(this.port);
  final LocalAuthenticationPort port;
  bool _requiresOidc = false;
  bool get requiresOidc => _requiresOidc;
  bool _deletionFailed = false;
  bool get deletionFailed => _deletionFailed;
  int _generation = 0;
  bool _prompting = false;

  @override
  Future<String?> read() async => null;

  Future<void> _invalidate(PlatformException error) async {
    if (error.code == bridge.BridgeError.keyInvalidated.name) {
      _requiresOidc = true;
      await clear();
    }
  }

  Future<T?> _prompt<T>(Future<T> Function() operation) async {
    if (_prompting || requiresOidc) return null;
    final current = _generation;
    _prompting = true;
    try {
      if (!await port.hardwareAvailable() || current != _generation) {
        return null;
      }
      final value = await operation();
      return current == _generation ? value : null;
    } on PlatformException catch (error) {
      if (current == _generation) await _invalidate(error);
      return null;
    } finally {
      _prompting = false;
    }
  }

  Future<String?> unseal() => _prompt(port.unseal);
  Future<bool> confirm(SensitiveAction action) async =>
      await _prompt(() => port.confirm(action)) ?? false;

  @override
  Future<void> write(String refresh) async {
    if (requiresOidc) throw StateError('OIDC required');
    await _seal(refresh);
  }

  Future<void> writeAfterOidc(String refresh) async {
    await _seal(refresh);
    _requiresOidc = false;
    _deletionFailed = false;
  }

  Future<void> _seal(String refresh) async {
    try {
      if (!await port.hardwareAvailable()) {
        throw PlatformException(code: bridge.BridgeError.unavailable.name);
      }
      await port.seal(refresh);
    } on PlatformException catch (error) {
      await _invalidate(error);
      rethrow;
    }
  }

  void cancel() {
    _generation++;
    if (_prompting) port.cancel().ignore();
  }

  @override
  Future<void> clear() async {
    cancel();
    try {
      await port.delete();
      _deletionFailed = false;
    } on PlatformException {
      // A missing or locked keystore must not prevent server revocation.
      // Reject any surviving local handle until OIDC replaces it.
      _deletionFailed = true;
      _requiresOidc = true;
    }
  }
}
