import 'dart:async';

import 'package:flutter/services.dart';
import 'package:stuhelper_native/platform/platform_bridge.gen.dart'
    show BridgeError, PushEvents;
import 'package:stuhelper_native/platform/biometric_guard.dart';
import 'package:stuhelper_native/platform/push.dart';

class FakeLocalAuthenticationPort implements LocalAuthenticationPort {
  int prompts = 0;
  bool available = true;
  bool failDelete = false;
  String? sealed;
  BridgeError? failure;
  Completer<String>? pending;
  void _prompt() {
    prompts++;
    if (failure != null) throw PlatformException(code: failure!.name);
  }

  @override
  Future<bool> hardwareAvailable() async => available;
  @override
  Future<bool> confirm(SensitiveAction action) async {
    _prompt();
    return true;
  }

  @override
  Future<String> unseal() async {
    _prompt();
    if (pending != null) return pending!.future;
    return sealed!;
  }

  @override
  Future<void> seal(String refresh) async {
    sealed = refresh;
  }

  @override
  Future<void> delete() async {
    if (failDelete) throw PlatformException(code: BridgeError.unavailable.name);
    sealed = null;
  }

  @override
  Future<void> cancel() async {}
}

class FakePushPort implements PushPort {
  int initializations = 0,
      permissionRequests = 0,
      tokenRequests = 0,
      stops = 0,
      badge = 0,
      notifications = 0;
  Completer<String?>? pendingToken;
  PushEvents? listener;
  @override
  void listen(PushEvents? events) {
    listener = events;
  }

  @override
  Future<bool> isSupported() async => true;
  @override
  Future<void> initialize() async {
    initializations++;
  }

  @override
  Future<bool> requestPermission() async {
    permissionRequests++;
    return true;
  }

  @override
  Future<String?> registrationToken() async {
    tokenRequests++;
    return pendingToken?.future ?? Future.value('synthetic');
  }

  @override
  Future<void> stop() async {
    stops++;
  }

  @override
  Future<void> clearNotificationsAndBadge() async {
    badge = 0;
    notifications = 0;
  }
}

class FakePushBindings implements PushBindings {
  int sent = 0, revision = 0;
  final Object _family = Object();
  final _registrations = <Object, String>{};
  String? get currentToken => _registrations[_family];
  bool get bound => _registrations.containsKey(_family);
  void rotate() {
    revision++;
  }

  @override
  Future<void> bind(String token) async {
    _registrations[_family] = token;
  }

  @override
  Future<void> unbind(PushTermination reason) async {
    _registrations.remove(_family);
  }

  bool dispatch() {
    if (!bound) return false;
    sent++;
    return true;
  }
}
