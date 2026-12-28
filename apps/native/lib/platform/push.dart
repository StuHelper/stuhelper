import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';

import '../api/generated/api.dart' show ApiClient, PushInputBody;
import 'platform_bridge.gen.dart' as bridge;

final class PushEnvelope {
  const PushEnvelope._(this.opaqueEventId);
  final String opaqueEventId;
  static final _opaque = RegExp(r'^[0-9a-f]{32}$');

  factory PushEnvelope.parse(Object? value) {
    if (value is! Map ||
        value.length != 3 ||
        value['version'] is! int ||
        value['version'] != 1 ||
        value['eventType'] != 'inbox_changed') {
      throw const FormatException();
    }
    final id = value['opaqueEventId'];
    if (id is! String || !_opaque.hasMatch(id)) throw const FormatException();
    return PushEnvelope._(id);
  }

  Map<String, Object> toJson() => {
    'version': 1,
    'opaqueEventId': opaqueEventId,
    'eventType': 'inbox_changed',
  };
}

abstract interface class PushPort {
  void listen(bridge.PushEvents? events);
  Future<bool> isSupported();
  Future<void> initialize();
  Future<bool> requestPermission();
  Future<String?> registrationToken();
  Future<void> stop();
  Future<void> clearNotificationsAndBadge();
}

class PigeonPushPort implements PushPort {
  final _host = bridge.PushPort();
  @override
  void listen(bridge.PushEvents? events) => bridge.PushEvents.setUp(events);
  @override
  Future<bool> isSupported() async {
    try {
      return await _host.isSupported();
    } on PlatformException catch (e) {
      if (e.code == 'channel-error' ||
          e.code == bridge.BridgeError.unavailable.name) {
        return false;
      }
      rethrow;
    }
  }

  @override
  Future<void> initialize() => _host.initialize();
  @override
  Future<bool> requestPermission() => _host.requestPermission();
  @override
  Future<String?> registrationToken() => _host.registrationToken();
  @override
  Future<void> stop() => _host.stop();
  @override
  Future<void> clearNotificationsAndBadge() =>
      _host.clearNotificationsAndBadge();
}

enum PushTermination { logout, terminal401, revokeFamily, closeAccount, optOut }

// The authenticated server resolves the current token family. Never send a
// user ID, a family ID or an arbitrary notification destination from Dart.
abstract interface class PushBindings {
  Future<void> bind(String token);
  Future<void> unbind(PushTermination reason);
}

final class ApiPushBindings implements PushBindings {
  ApiPushBindings(this.api);
  final ApiClient api;

  @override
  Future<void> bind(String token) =>
      api.bindNativePush(body: PushInputBody(registrationToken: token));

  @override
  Future<void> unbind(PushTermination reason) async {
    // Both actions leave the current session usable. Revocation clears its
    // registration on the server even when the device is offline.
    if (reason == PushTermination.optOut ||
        reason == PushTermination.closeAccount) {
      await api.unbindNativePush();
    }
  }
}

class PushCoordinator implements bridge.PushEvents {
  PushCoordinator(this.port, this.bindings);
  final PushPort port;
  final PushBindings bindings;
  Future<void> Function()? onInboxChanged;
  int _generation = 0, _tokenRevision = 0;
  DateTime? _renewAt;
  bool _started = false;
  bool _active = false;
  bool _bound = false;
  bool get hasBinding => _bound;
  Future<void> _updates = Future.value();
  Future<void> _lifecycle = Future.value();

  Future<void> _enqueue(Future<void> Function() operation) {
    final next = _lifecycle.then((_) => operation());
    _lifecycle = next.catchError((Object _) {});
    return next;
  }

  void listen() => port.listen(this);

  Future<void> configure({
    required bool consentRequired,
    required bool optIn,
  }) async {
    if (consentRequired || !optIn) {
      await terminate(PushTermination.optOut);
      return;
    }
    if (_started) return;
    final current = ++_generation;
    if (!await port.isSupported() || current != _generation) return;
    _started = true;
    try {
      await _enqueue(() async {
        if (current == _generation) await port.initialize();
      });
      if (current != _generation) return;
      final allowed = await port.requestPermission();
      if (current != _generation) {
        await _stopIfIdle();
        return;
      }
      if (!allowed) {
        await terminate(PushTermination.optOut);
        return;
      }
      _active = true;
      await renewIfNeeded();
    } catch (_) {
      if (current == _generation) await terminate(PushTermination.optOut);
      rethrow;
    }
  }

  // An outstanding permission prompt can reactivate an idle SDK. Recheck
  // ownership when this reaches the front of the native queue.
  Future<void> _stopIfIdle() {
    final current = _generation;
    return _enqueue(() async {
      if (!_started && current == _generation) {
        await port.stop().catchError((Object _) {});
      }
    });
  }

  // Renew a 24-hour lease only while the active account still opts in.
  // A token-change callback takes precedence over an older pending fetch.
  Future<void> renewIfNeeded() async {
    if (!_active) return;
    final current = _generation, revision = ++_tokenRevision;
    await _updates;
    final renewAt = _renewAt;
    if (current != _generation ||
        revision != _tokenRevision ||
        (renewAt != null && DateTime.now().isBefore(renewAt))) {
      return;
    }
    final token = await port.registrationToken();
    if (token != null && current == _generation && revision == _tokenRevision) {
      await _register(token);
    }
  }

  Future<void> _register(String token) {
    final current = _generation;
    final update = _updates.then((_) async {
      if (!_active || current != _generation || token.isEmpty) return;
      _bound = true;
      await bindings.bind(token);
      if (current == _generation) {
        _renewAt = DateTime.now().add(const Duration(hours: 12));
      }
    });
    _updates = update.catchError((Object _) {});
    return update;
  }

  @override
  void tokenChanged(String token) {
    if (!_active || token.isEmpty) return;
    _tokenRevision++;
    _renewAt = null;
    _register(token).ignore();
  }

  @override
  void notificationOpened(String envelope) {
    if (!_active || envelope.length > 256) return;
    try {
      PushEnvelope.parse(jsonDecode(envelope));
    } on FormatException {
      return;
    }
    // Ignore all navigation supplied by the sender. Only the session can
    // reopen the inbox after first rechecking the principal with the server.
    onInboxChanged?.call().ignore();
  }

  Future<void> terminate(PushTermination reason) async {
    _generation++;
    final stop = _started, unbind = _bound;
    _started = false;
    _active = false;
    _renewAt = null;
    _bound = false;
    if (!stop && !unbind) return;
    // An in-flight bind must finish before opt-out. Terminal 401 can itself
    // come from a bind, so it must never wait for that request to complete.
    Future<void> detach() async {
      if (!unbind) return;
      if (reason == PushTermination.optOut ||
          reason == PushTermination.closeAccount) {
        await _updates;
      }
      await bindings.unbind(reason);
    }

    final detached = detach();
    _updates = detached.catchError((Object _) {});
    await Future.wait([
      // Enqueue cleanup synchronously, ahead of any subsequent opt-in.
      _enqueue(() async {
        if (stop) await port.stop().catchError((Object _) {});
        await port.clearNotificationsAndBadge().catchError((Object _) {});
      }),
      if (reason == PushTermination.optOut) detached else _updates,
    ]);
  }

  void dispose() {
    port.listen(null);
    onInboxChanged = null;
    if (_started || _bound) unawaited(terminate(PushTermination.logout));
  }
}
