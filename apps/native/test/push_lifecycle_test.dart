import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/platform/push.dart';

import 'platform_fakes.dart';
import 'transport.dart';

const valid = {
  'version': 1,
  'eventType': 'inbox_changed',
  'opaqueEventId': '10469f4f65d34f4099afc90fad4304de',
};

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test('push rejects extra fields, PII, URLs and non-opaque identifiers', () {
    expect(PushEnvelope.parse(valid).toJson(), valid);
    for (final extra in [
      'name',
      'school',
      'url',
      'token',
      'content',
      'studentId',
      'message',
    ]) {
      expect(
        () => PushEnvelope.parse({...valid, extra: 'not-allowed'}),
        throwsFormatException,
      );
    }
    for (final invalid in [
      {'version': 2},
      {'version': 1.0},
      {'opaqueEventId': 'https://example.com'},
      {'eventType': 'open_url'},
    ]) {
      expect(
        () => PushEnvelope.parse({...valid, ...invalid}),
        throwsFormatException,
      );
    }
  });
  test('zero SDK init, permission and token calls before consent and explicit opt-in', () async {
    final port = FakePushPort();
    final bindings = FakePushBindings();
    final push = PushCoordinator(port, bindings);
    for (final (consent, optIn) in [
      (true, true),
      (true, false),
      (false, false),
    ]) {
      await push.configure(consentRequired: consent, optIn: optIn);
    }
    expect(
      [port.initializations, port.permissionRequests, port.tokenRequests],
      [0, 0, 0],
    );
    await push.configure(consentRequired: false, optIn: true);
    expect(
      [port.initializations, port.permissionRequests, port.tokenRequests],
      [1, 1, 1],
    );
    expect(bindings.bound, isTrue);
    await push.configure(consentRequired: false, optIn: false);
    expect(bindings.bound, isFalse);
  });
  for (final reason in PushTermination.values) {
    test(
      'clears device and prevents new dispatch after ${reason.name}',
      () async {
        final port = FakePushPort();
        final bindings = FakePushBindings();
        final push = PushCoordinator(port, bindings);
        await push.configure(consentRequired: false, optIn: true);
        bindings.rotate();
        expect(bindings.dispatch(), isTrue);
        port.badge = 1;
        port.notifications = 1;
        await push.terminate(reason);
        expect(bindings.dispatch(), isFalse);
        expect(bindings.sent, 1);
        expect([port.notifications, port.badge], [0, 0]);
        expect(port.stops, 1);
      },
    );
  }
  test('a late device token cannot bind after logout', () async {
    final port = FakePushPort();
    final bindings = FakePushBindings();
    final pending = port.pendingToken = Completer<String?>();
    final push = PushCoordinator(port, bindings);
    final initialization = push.configure(consentRequired: false, optIn: true);
    await Future<void>.delayed(Duration.zero);
    expect(port.tokenRequests, 1);
    await push.terminate(PushTermination.logout);
    pending.complete('late');
    await initialization;
    expect(bindings.bound, isFalse);
  });
  test('a terminal 401 clears an enrolled session and unbinds', () async {
    final port = FakePushPort();
    final bindings = FakePushBindings();
    final push = PushCoordinator(port, bindings);
    final s = controller(
      Transport((_) => response({}, status: 401)),
      push: push,
    );
    await push.configure(consentRequired: false, optIn: true);
    s.http.access = 'expired';
    await expectLater(s.api.session(), throwsA(anything));
    expect(bindings.bound, isFalse);
    expect(port.stops, 1);
  });
  test(
    'push click rechecks the server and ignores arbitrary destinations',
    () async {
      final port = FakePushPort();
      final bindings = FakePushBindings();
      final calls = <String>[];
      final rechecked = Completer<void>();
      var sessions = 0;
      final s = controller(
        Transport((o) {
          calls.add(o.path);
          if (o.path.endsWith('/session')) {
            if (++sessions == 2) rechecked.complete();
            return response(principal());
          }
          return response(tokens('access'));
        }),
        push: PushCoordinator(port, bindings),
      );
      await s.setNotificationsEnabled(true);
      expect(port.initializations, 0);
      await s.local('user', 'synthetic');
      await s.setNotificationsEnabled(true);
      calls.clear();
      port.listener!.notificationOpened(
        jsonEncode({...valid, 'url': 'https://example.org'}),
      );
      expect(calls, isEmpty);
      port.listener!.notificationOpened(jsonEncode(valid));
      await rechecked.future.timeout(const Duration(seconds: 3));
      expect(calls, ['/api/v1/auth/session']);
      await s.logout();
      expect(bindings.bound, isFalse);
      expect(port.badge, 0);
      final count = calls.length;
      port.listener!.notificationOpened(jsonEncode(valid));
      expect(calls, hasLength(count));
    },
  );
  test('token callback wins over a late initial registration fetch', () async {
    final port = FakePushPort();
    final bindings = FakePushBindings();
    final pending = port.pendingToken = Completer<String?>();
    final push = PushCoordinator(port, bindings)..listen();
    final initialization = push.configure(consentRequired: false, optIn: true);
    await Future<void>.delayed(Duration.zero);
    port.listener!.tokenChanged('current');
    pending.complete('stale');
    await initialization;
    expect(bindings.currentToken, 'current');
    await push.renewIfNeeded();
    expect(port.tokenRequests, 1);
  });
}
