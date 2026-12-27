import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/platform/biometric_guard.dart';
import 'package:stuhelper_native/platform/platform_bridge.gen.dart'
    show BridgeError;

import 'fixture.dart';
import 'platform_fakes.dart';
import 'transport.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test('startup never prompts and interactive unseal still requires server rotation', () async {
    final hardware = FakeLocalAuthenticationPort();
    final guard = BiometricGuard(hardware);
    await guard.write('synthetic');
    var rotations = 0;
    final s = controller(
      Transport((o) {
        if (o.path.endsWith('/capabilities')) {
          return response({'enabled': <String>[]});
        }
        if (o.path.endsWith('/refresh')) {
          rotations++;
          expect(o.data, {'refresh_token': 'synthetic'});
          return response(tokens('rotated'));
        }
        if (o.path.endsWith('/session')) return response(principal());
        return response([]);
      }),
      vault: guard,
    );
    await s.start();
    expect(hardware.prompts, 0);
    expect(s.user, isNull);
    await s.unlockWithBiometrics();
    expect(rotations, 1);
    expect(hardware.prompts, 1);
    expect(hardware.sealed, 'refresh-rotated');
    expect(s.user?.id, 'one');
  });
  test(
    'enrollment change forces OIDC and never downgrades vault storage',
    () async {
      final hardware = FakeLocalAuthenticationPort();
      final guard = BiometricGuard(hardware);
      await guard.write('local');
      hardware.failure = BridgeError.keyInvalidated;
      final browser = TestBrowser();
      final s = controller(
        Transport((_) => fail('No backend exchange for a local result')),
        browser: browser,
        vault: guard,
      );
      await s.unlockWithBiometrics();
      expect(guard.requiresOidc, isTrue);
      expect(browser.opened.path, '/api/v1/auth/oidc/mobile/login');
      expect(hardware.sealed, isNull);
      expect(s.user, isNull);
      expect(s.http.access, isNull);
      await expectLater(guard.write('unprotected'), throwsStateError);
      await expectLater(s.local('test', 'x'), throwsStateError);
    },
  );
  test(
    'locked out, cancelled and unavailable never authorize a sensitive action',
    () async {
      final port = FakeLocalAuthenticationPort();
      final guard = BiometricGuard(port);
      for (final error in [
        BridgeError.lockedOut,
        BridgeError.cancelled,
        BridgeError.unavailable,
      ]) {
        port.failure = error;
        expect(await guard.confirm(SensitiveAction.accountChange), isFalse);
      }
      port.failure = null;
      port.available = false;
      await expectLater(
        guard.write('rejected'),
        throwsA(isA<PlatformException>()),
      );
      expect(port.sealed, isNull);
    },
  );
  test('logout deletes without a prompt, revokes by access and rejects a late unlock', () async {
    final port = FakeLocalAuthenticationPort();
    final guard = BiometricGuard(port);
    await guard.write('refresh');
    final pending = Completer<String>();
    port.pending = pending;
    final late = guard.unseal();
    await Future<void>.delayed(Duration.zero);
    final s = controller(
      Transport((o) {
        expect(o.path, endsWith('/revoke'));
        expect(o.data, {'access_token': 'access'});
        return response(null, status: 204);
      }),
      vault: guard,
    );
    s.http.access = 'access';
    await s.logout();
    expect(port.sealed, isNull);
    expect(port.prompts, 1);
    pending.complete('late');
    expect(await late, isNull);
    expect(s.http.access, isNull);
  });
  test('invalidated confirmation revokes the session before OIDC', () async {
    final hardware = FakeLocalAuthenticationPort();
    final browser = TestBrowser();
    final guard = BiometricGuard(hardware);
    final requests = <String>[];
    final s = controller(
      Transport((o) {
        requests.add(o.path);
        if (o.path.endsWith('/session')) return response(principal());
        if (o.path.endsWith('/revoke')) return response(null, status: 204);
        return response(tokens('access'));
      }),
      vault: guard,
      browser: browser,
    );
    await s.local('user', 'synthetic');
    hardware.failure = BridgeError.keyInvalidated;
    expect(
      await s.confirmSensitiveAction(SensitiveAction.accountChange),
      isFalse,
    );
    expect(s.user, isNull);
    expect(requests.last, endsWith('/revoke'));
    expect(browser.opened.path, endsWith('/oidc/mobile/login'));
  });
  test(
    'a failed hardware deletion cannot block logout or restore a stale handle',
    () async {
      final hardware = FakeLocalAuthenticationPort()..failDelete = true;
      final guard = BiometricGuard(hardware);
      await guard.write('synthetic');
      var revocations = 0;
      final s = controller(
        Transport((o) {
          expect(o.path, endsWith('/revoke'));
          revocations++;
          return response(null, status: 204);
        }),
        vault: guard,
      );
      s.http.access = 'access';
      await s.logout();
      expect(s.http.access, isNull);
      expect(s.loginError.value, 'auth.logoutUnconfirmed');
      expect(revocations, 1);
      expect(await guard.unseal(), isNull);
      expect(hardware.prompts, 0);
    },
  );
}
