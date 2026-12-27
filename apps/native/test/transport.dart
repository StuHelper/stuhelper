import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';
import 'package:stuhelper_native/core/session_controller.dart';

import 'package:stuhelper_native/platform/secure_vault.dart';
import 'package:stuhelper_native/platform/push.dart';

import 'fixture.dart';

ResponseBody response(
  Object? value, {
  int status = 200,
  String? tag,
  String cache = 'private',
}) => ResponseBody.fromString(
  status == 304 || status == 204 ? '' : jsonEncode(value),
  status,
  headers: {
    Headers.contentTypeHeader: ['application/json'],
    'cache-control': [cache],
    if (tag != null) 'etag': [tag],
  },
);

class Transport implements HttpClientAdapter {
  Transport(this.handler);
  final FutureOr<ResponseBody> Function(RequestOptions) handler;
  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? stream,
    Future<void>? cancel,
  ) async => handler(options);
  @override
  void close({bool force = false}) {}
}

Principal principal({
  String id = 'one',
  bool admin = false,
  List<Grant> grants = const [],
}) => Principal(
  id: id,
  username: 'synthetic',
  displayName: 'Test',
  closureEffectiveAt: null,
  consentRequired: false,
  isSuperAdmin: admin,
  grants: grants,
  permissions: const [],
);

TokenPair tokens(String value) => TokenPair(
  accessToken: value,
  refreshToken: 'refresh-$value',
  expiresIn: 1800,
  refreshExpiresIn: 2592000,
  tokenType: 'Bearer',
);

SessionController controller(
  Transport adapter, {
  SecureVault? vault,
  PushCoordinator? push,
  TestBrowser? browser,
}) {
  final system = browser ?? TestBrowser();
  final container = ProviderContainer(
    overrides: [
      sessionProvider.overrideWith(
        () => SessionController(
          schoolStore: MemorySchools(),
          vault: vault ?? MemoryVault(),
          push: push,
          browser: system,
          receiver: system,
          adapter: adapter,
        ),
      ),
    ],
  );
  addTearDown(container.dispose);
  return container.read(sessionProvider.notifier);
}
