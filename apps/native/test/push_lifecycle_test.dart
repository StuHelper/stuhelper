import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/platform/push.dart';

import 'mobile_fixture.dart' show MobileFixture;
import 'platform_fakes.dart';
import 'transport.dart';

const valid = {
  'version': 1,
  'eventType': 'inbox_changed',
  'opaqueEventId': '10469f4f65d34f4099afc90fad4304de',
};

class _DelayedPushPort extends FakePushPort {
  _DelayedPushPort(this.stage);
  final String stage;
  final entered = Completer<void>(), release = Completer<void>();

  Future<void> _pause() {
    if (entered.isCompleted) return Future.value();
    entered.complete();
    return release.future;
  }

  @override
  Future<void> initialize() async {
    await super.initialize();
    if (stage == 'initialize') await _pause();
  }

  @override
  Future<void> stop() async {
    if (stage == 'stop') await _pause();
    await super.stop();
  }

  @override
  Future<bool> requestPermission() async {
    if (stage == 'permission') await _pause();
    return super.requestPermission();
  }
}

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
  test(
    'closing an account deletes the current push binding and stops renewal',
    () async {
      final requests = <String>[];
      final s = controller(
        Transport((o) {
          requests.add('${o.method} ${o.path}');
          return response(null, status: 204);
        }),
      );
      final push = PushCoordinator(FakePushPort(), ApiPushBindings(s.api));
      await push.configure(consentRequired: false, optIn: true);
      await push.terminate(PushTermination.closeAccount);
      push.tokenChanged('late');
      await push.renewIfNeeded();
      expect(push.hasBinding, isFalse);
      expect(requests, [
        'PUT /api/v1/auth/sessions/current/push',
        'DELETE /api/v1/auth/sessions/current/push',
      ]);
    },
  );
  test(
    'cancelling closure does not restore the previous push opt-in',
    () async {
      final fixture = MobileFixture();
      final port = FakePushPort();
      final bindings = FakePushBindings();
      final s = controller(
        Transport(fixture.handle),
        push: PushCoordinator(port, bindings),
      );
      await s.local('demo', 'test');
      await s.setNotificationsEnabled(true);
      expect(bindings.bound, isTrue);
      fixture.closing = true;
      await s.recheck();
      expect(bindings.bound, isFalse);
      fixture.closing = false;
      await s.recheck();
      await s.push.renewIfNeeded();
      expect(s.closing, isFalse);
      expect(bindings.bound, isFalse);
      expect(port.initializations, 1);
    },
  );
  for (final reason in [PushTermination.optOut, PushTermination.closeAccount]) {
    test('${reason.name} unbinds only after a pending bind', () async {
      final entered = Completer<void>(), release = Completer<void>();
      final calls = <String>[];
      final s = controller(
        Transport((request) async {
          calls.add(request.method);
          if (request.method == 'PUT') {
            entered.complete();
            await release.future;
          }
          return response(null, status: 204);
        }),
      );
      final push = PushCoordinator(FakePushPort(), ApiPushBindings(s.api));
      final initial = push.configure(consentRequired: false, optIn: true);
      await entered.future;
      final done = push.terminate(reason);
      await Future<void>.delayed(Duration.zero);
      expect(calls, ['PUT']);
      release.complete();
      await Future.wait([initial, done]);
      expect(calls, ['PUT', 'DELETE']);
      expect(push.hasBinding, isFalse);
    });
  }
  for (final stage in ['initialize', 'stop']) {
    test('native $stage cannot overlap a new initialization', () async {
      final port = _DelayedPushPort(stage);
      final bindings = FakePushBindings();
      final push = PushCoordinator(port, bindings);
      final old = push.configure(consentRequired: false, optIn: true);
      if (stage == 'initialize') {
        await port.entered.future;
      } else {
        await old;
      }
      final stopped = push.terminate(PushTermination.logout);
      if (stage == 'stop') await port.entered.future;
      final next = push.configure(consentRequired: false, optIn: true);
      await Future<void>.delayed(Duration.zero);
      expect(port.stops, 0);
      expect(port.initializations, 1);
      port.release.complete();
      await Future.wait([old, stopped, next]);
      expect(port.stops, 1);
      expect(port.initializations, 2);
      expect(port.tokenRequests, stage == 'initialize' ? 1 : 2);
      expect(push.hasBinding, isTrue);
      expect(bindings.bound, isTrue);
    });
  }
  test(
    'logout waits for initialization and stops before requesting permission',
    () async {
      final port = _DelayedPushPort('initialize');
      final bindings = FakePushBindings();
      final push = PushCoordinator(port, bindings);
      final pending = push.configure(consentRequired: false, optIn: true);
      await port.entered.future;
      final stopped = push.terminate(PushTermination.logout);
      await Future<void>.delayed(Duration.zero);
      expect(port.stops, 0);
      port.release.complete();
      await Future.wait([pending, stopped]);
      expect(port.stops, 1);
      expect(port.permissionRequests, 0);
      expect(port.tokenRequests, 0);
      expect(bindings.bound, isFalse);
    },
  );
  test('a late permission cannot stop a newer opted-in session', () async {
    final port = _DelayedPushPort('permission');
    final bindings = FakePushBindings();
    final push = PushCoordinator(port, bindings);
    final old = push.configure(consentRequired: false, optIn: true);
    await port.entered.future;
    await push.terminate(PushTermination.logout);
    await push.configure(consentRequired: false, optIn: true);
    expect(push.hasBinding, isTrue);
    port.release.complete();
    await old;
    expect(port.stops, 1);
    expect(port.tokenRequests, 1);
    expect(bindings.bound, isTrue);
  });
  test(
    'a late permission completion stops the SDK again after logout',
    () async {
      final port = _DelayedPushPort('permission');
      final bindings = FakePushBindings();
      final push = PushCoordinator(port, bindings);
      final pending = push.configure(consentRequired: false, optIn: true);
      await port.entered.future;
      await push.terminate(PushTermination.logout);
      expect(port.stops, 1);
      port.release.complete();
      await pending;
      expect(port.stops, 2);
      expect(port.tokenRequests, 0);
      expect(bindings.bound, isFalse);
    },
  );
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
