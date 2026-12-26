import 'dart:async';
import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart' show HttpClientAdapter;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/api.dart';
import '../platform/auth_launcher.dart';
import '../platform/file_bridge.dart';
import '../platform/secure_vault.dart';
import 'api_client.dart';
import 'extensions.dart';

const defaultCallback = 'org.stuhelper.app://auth/callback';
final sessionProvider = NotifierProvider<SessionController, Principal?>(
  SessionController.new,
);

class SessionController extends Notifier<Principal?>
    with WidgetsBindingObserver {
  SessionController({
    this.origin = const String.fromEnvironment(
      'API_ORIGIN',
      defaultValue: 'https://localhost',
    ),
    this.callback = const String.fromEnvironment(
      'AUTH_CALLBACK',
      defaultValue: defaultCallback,
    ),
    this.adapter,
    SecureVault? vault,
    ExternalAuthLauncher? browser,
    DeepLinkReceiver? receiver,
    FilePickerPort? picker,
  }) : vault = vault ?? platformVault(),
       browser = browser ?? SystemBrowser(),
       receiver = receiver ?? SystemBrowser(),
       picker = picker ?? SystemPicker();

  final String origin, callback;
  final HttpClientAdapter? adapter;
  final SecureVault vault;
  final ExternalAuthLauncher browser;
  final DeepLinkReceiver receiver;
  final FilePickerPort picker;
  late final StuHelperApiClient http;
  ApiClient get api => http.api;
  Principal? get user => state;
  final files = TemporaryFiles();
  Future<void> cleanup = Future.value();
  final sensitive = ValueNotifier(0);
  final navigation = ValueNotifier(0);
  final readingRequired = ValueNotifier<String?>(null);
  final locale = ValueNotifier(const Locale('zh', 'CN'));
  final theme = ValueNotifier(ThemeMode.system);
  int get sessionEpoch => http.sessionEpoch;
  int get denialEpoch => http.denialEpoch;
  int _authSeq = 0, _checkSeq = 0;
  ({String state, String verifier, int seq})? _flow;
  StreamSubscription<Uri>? _subscription;
  List<String> capabilities = const [];
  final loginError = ValueNotifier<String?>(null);
  Future<void> _storage = Future.value();
  late final List<StuHelperNativeExtension> _extensions;

  Map<String, String> _mergedExtraHeaders() {
    final merged = <String, String>{};
    for (final ext in _extensions) {
      final headers = ext.extraHeaders?.call();
      if (headers == null) continue;
      for (final entry in headers.entries) {
        if (entry.value.isNotEmpty) merged[entry.key] = entry.value;
      }
    }
    return merged;
  }

  void _notifyExtensionsCleared() {
    for (final ext in _extensions) {
      try {
        ext.onSessionCleared?.call();
      } catch (_) {
        // Extension cleanup must not interrupt session teardown.
      }
    }
  }

  @override
  Principal? build() {
    _extensions = ref.read(extensionsProvider);
    final challengeHandlers = [
      for (final ext in _extensions)
        if (ext.onChallenge != null) ext.onChallenge!,
    ];
    if (challengeHandlers.length > 1) {
      throw StateError('Duplicate onChallenge extension registration');
    }
    final extraBinaryEndpoints = [
      for (final ext in _extensions) ...ext.binaryEndpoints,
    ];
    final hasExtraHeaders = _extensions.any((ext) => ext.extraHeaders != null);
    http = StuHelperApiClient(
      origin: origin,
      adapter: adapter,
      refresh: _refresh,
      onDenied: () => _reset(denied: true),
      onForbidden: recheck,
      onReadingRequired: (slug) {
        if (user?.consentRequired == false && readingRequired.value == null) {
          readingRequired.value = slug;
        }
      },
      onSensitiveClear: clearSensitive,
      onChallenge: challengeHandlers.isEmpty ? null : challengeHandlers.single,
      extraHeaders: hasExtraHeaders ? _mergedExtraHeaders : null,
      extraBinaryEndpoints: extraBinaryEndpoints,
      onSessionCleared: _notifyExtensionsCleared,
    );
    WidgetsBinding.instance.addObserver(this);
    ref.onDispose(() {
      WidgetsBinding.instance.removeObserver(this);
      unawaited(_subscription?.cancel());
      http.dispose();
      unawaited(files.clear());
      for (final notifier in [
        sensitive,
        navigation,
        readingRequired,
        locale,
        theme,
        loginError,
      ]) {
        notifier.dispose();
      }
    });
    return null;
  }

  // Serialize writes and deletes even if the platform channel completes late.
  Future<T> _serial<T>(Future<T> Function() operation) {
    final result = _storage.then((_) => operation());
    _storage = result.then<void>((_) {}, onError: (Object _) {});
    return result;
  }

  Future<void>? _starting;
  Future<void> start() =>
      _starting ??= _start().whenComplete(() => _starting = null);

  Future<void> _start() async {
    _subscription ??= receiver.links.listen(
      (uri) => unawaited(_handleLink(uri)),
      onError: (Object error) => loginError.value = problemKey(error),
    );
    final seq = _authSeq;
    try {
      capabilities = (await api.capabilities()).enabled ?? [];
      navigation.value++;
      if (seq != _authSeq) return;
      final token = await _refresh(sessionEpoch);
      if (seq != _authSeq || token == null) return;
      http.access = token;
      await recheck();
    } catch (e) {
      if (seq != _authSeq) return;
      if (const {401, 403}.contains(statusOf(e))) await _reset(denied: true);
      loginError.value = problemKey(e);
    }
  }

  Future<String?> _refresh(int epoch) async {
    final seq = _authSeq;
    final refresh = await _serial(vault.read);
    if (refresh == null || sessionEpoch != epoch || seq != _authSeq) {
      return null;
    }
    final pair = await api.refreshTokenSession(
      body: RefreshInputBody(refreshToken: refresh),
    );
    if (sessionEpoch != epoch || seq != _authSeq) return null;
    await _serial(() => vault.write(pair.refreshToken));
    return sessionEpoch == epoch ? pair.accessToken : null;
  }

  void clearSensitive() {
    sensitive.value++;
    cleanup = files.clear();
    final images = PaintingBinding.instance.imageCache;
    images.clear();
    images.clearLiveImages();
  }

  void language(Locale next) {
    http.locale = next.toLanguageTag();
    locale.value = next;
  }

  Future<void> _reset({bool denied = false, bool revoke = false}) async {
    _authSeq++;
    _flow = null;
    _checkSeq++;
    readingRequired.value = null;
    http.clear(denied: denied);
    http.school = '';
    state = null;
    loginError.value = null;
    navigation.value++;
    await _clearVault(revoke: revoke);
  }

  Future<void> _clearVault({required bool revoke}) async {
    final old = await _serial(() async {
      String? previous;
      try {
        if (revoke) previous = await vault.read();
      } finally {
        await vault.clear();
      }
      return previous;
    });
    if (old != null) {
      try {
        await api.revokeTokenSession(body: RevokeInputBody(refreshToken: old));
      } catch (_) {
        if (state == null) loginError.value = 'auth.logoutUnconfirmed';
      }
    }
  }

  Future<void> logout() => _reset(revoke: true);

  Future<void> _login(Future<TokenPair> Function() issue) async {
    final seq = _authSeq + 1;
    if (state != null || http.access != null || http.cacheSize > 0) {
      await _reset(revoke: true);
    } else {
      _authSeq++;
      _flow = null;
      _checkSeq++;
      loginError.value = null;
      await _clearVault(revoke: true);
    }
    if (seq != _authSeq) return;
    final TokenPair pair;
    try {
      pair = await issue();
    } catch (e) {
      if (seq == _authSeq) loginError.value = problemKey(e);
      rethrow;
    }
    if (seq != _authSeq) return;
    await _serial(() => vault.write(pair.refreshToken));
    if (seq != _authSeq) return;
    http.access = pair.accessToken;
    await recheck();
  }

  Future<void> local(String username, String password) => _login(
    () => api.createTokenSession(
      body: TokenLoginBody(
        clientKind: TokenLoginBodyClientKind.native,
        deviceLabel: 'StuHelper',
        username: username,
        password: password,
      ),
    ),
  );

  Future<void> beginOidc() =>
      beginBrowserLogin('/api/v1/auth/oidc/mobile/login');

  Future<void> beginBrowserLogin(String path) async {
    if (!RegExp(r'^/api/v1/[a-zA-Z0-9_/-]+$').hasMatch(path)) {
      throw const FormatException();
    }
    final verifier = nonce();
    final flow = (state: nonce(), verifier: verifier, seq: ++_authSeq);
    _flow = flow;
    final digest = sha256.convert(ascii.encode(verifier));
    final uri = Uri.parse('$origin$path').replace(
      queryParameters: {
        'client_kind': 'native',
        'code_challenge_method': 'S256',
        'redirect_uri': callback,
        'state': flow.state,
        'code_challenge': base64Url.encode(digest.bytes).replaceAll('=', ''),
      },
    );
    try {
      await browser.open(uri);
    } catch (_) {
      if (_flow == flow) _flow = null;
      rethrow;
    }
  }

  bool _isOidcCallback(Uri uri) =>
      uri.toString().split('?').first.split('#').first == callback;

  Future<void> _handleLink(Uri uri) async {
    try {
      if (_isOidcCallback(uri)) {
        await finishOidc(uri);
        return;
      }
      for (final ext in _extensions) {
        final handler = ext.onDeepLink;
        if (handler == null) continue;
        if (await handler(uri, this)) return;
      }
    } catch (e) {
      loginError.value = problemKey(e);
    }
  }

  Future<void> finishOidc(Uri uri) async {
    final flow = _flow;
    final params = uri.queryParametersAll;
    if (flow == null ||
        flow.seq != _authSeq ||
        uri.hasFragment ||
        uri.toString().split('?').first != callback ||
        params.length != 2 ||
        params['state']?.length != 1 ||
        params['state']!.single != flow.state ||
        params['code']?.length != 1 ||
        params['code']!.single.isEmpty) {
      return;
    }
    _flow = null;
    await _login(
      () => api.exchangeAuthCode(
        body: ExchangeInputBody(
          clientKind: ExchangeInputBodyClientKind.native,
          code: params['code']!.single,
          codeVerifier: flow.verifier,
          redirectUri: callback,
          deviceLabel: 'StuHelper',
        ),
      ),
    );
  }

  Future<void> recheck() async {
    if (http.access == null) return;
    final seq = ++_checkSeq;
    final next = await api.session();
    if (seq != _checkSeq) return;
    final previous = state;
    if (previous != null && next.id != previous.id) return _reset(denied: true);
    if (previous != null &&
        (previous.isSuperAdmin != next.isSuperAdmin ||
            previous.consentRequired != next.consentRequired ||
            jsonEncode(previous.grants) != jsonEncode(next.grants))) {
      clearSensitive();
      _notifyExtensionsCleared();
    }
    http.principal = next.id;
    loginError.value = null;
    state = next;
    navigation.value++;
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      unawaited(
        recheck().catchError((Object error) {
          if (ref.mounted) loginError.value = problemKey(error);
        }),
      );
    } else if (state == AppLifecycleState.hidden ||
        state == AppLifecycleState.paused ||
        state == AppLifecycleState.detached) {
      http.closePreviews();
      clearSensitive();
      _notifyExtensionsCleared();
    }
  }
}
