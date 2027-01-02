import 'dart:async';
import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart' show CancelToken, HttpClientAdapter;
import 'package:flutter/foundation.dart' show ValueListenable;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/api.dart';
import '../features/moderation/rules.dart' show QueueScope, moderationScopes;
import '../platform/auth_launcher.dart';
import '../platform/push.dart';
import '../platform/biometric_guard.dart';
import '../platform/file_bridge.dart';
import '../platform/installation_id.dart';
import '../platform/secure_vault.dart';
import '../platform/school_store.dart';
import 'api_client.dart';
import 'extensions.dart';
import 'router.dart' show AppRouteMeta, RouteSchoolSource, routes;
import 'validators.dart';

const defaultCallback = 'org.stuhelper.app://auth/callback';
final sessionProvider = NotifierProvider<SessionController, Principal?>(
  SessionController.new,
);

typedef ReadScope = ({
  String principal,
  int sessionEpoch,
  int cacheEpoch,
  String effectiveSchool,
  int schoolEpoch,
  String locale,
  int denialEpoch,
  int sensitiveGeneration,
  Object resourceIdentity,
  Object resourceRevision,
});

class PendingIntent {
  const PendingIntent(this.route, this.params, this.school, this.attempt);
  final String route, school;
  final Map<String, String> params;
  final int attempt;
}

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
    PushCoordinator? push,
    this.resolveDefaultSchool,
    this.schoolStore = const LocalSchoolStore(),
    this.deviceId = installationId,
    SecureVault? vault,
    ExternalAuthLauncher? browser,
    DeepLinkReceiver? receiver,
    FilePickerPort? picker,
  }) : _providedPush = push,
       vault = vault ?? platformVault(),
       browser = browser ?? SystemBrowser(),
       receiver = receiver ?? SystemBrowser(),
       picker = picker ?? SystemPicker();

  final String origin, callback;
  final Future<String?> Function() deviceId;
  final HttpClientAdapter? adapter;
  final DefaultSchoolResolver? resolveDefaultSchool;
  late final DefaultSchoolResolver? _suggestSchools;
  final SecureVault vault;
  final PushCoordinator? _providedPush;
  late final PushCoordinator push;

  Future<void> setNotificationsEnabled(bool enabled) async {
    await push.configure(consentRequired: !member || closing, optIn: enabled);
  }

  Future<void> _inboxChanged() async {
    final epoch = sessionEpoch;
    await recheck();
    if (ref.mounted && member && epoch == sessionEpoch) await refreshUnread();
  }

  Future<void> unlockWithBiometrics() async {
    final guard = vault;
    if (guard is! BiometricGuard || user != null || !foreground.value) return;
    final seq = _authSeq, epoch = sessionEpoch;
    final refresh = await guard.unseal();
    if (!ref.mounted || seq != _authSeq || sessionEpoch != epoch) return;
    if (guard.requiresOidc) return _reauthenticate(seq);
    if (refresh == null) return;
    final token = await http.refreshSession(epoch, saved: refresh);
    if (token != null &&
        ref.mounted &&
        seq == _authSeq &&
        epoch == sessionEpoch) {
      await recheck();
    }
  }

  Future<void> _reauthenticate(int seq) async {
    await _reset(denied: true, revoke: true);
    if (ref.mounted && _authSeq == seq + 1) await beginOidc();
  }

  Future<bool> confirmSensitiveAction(SensitiveAction action) async {
    final guard = vault;
    if (guard is! BiometricGuard || !member || !foreground.value) return false;
    final seq = _authSeq, generation = sensitive.value;
    final confirmed = await guard.confirm(action);
    if (!ref.mounted || seq != _authSeq) return false;
    if (guard.requiresOidc) {
      await _reauthenticate(seq);
      return false;
    }
    return confirmed &&
        generation == sensitive.value &&
        member &&
        foreground.value;
  }

  final SchoolStore schoolStore;
  final unreadCount = ValueNotifier<int?>(null);
  final _unreadSummary = ValueNotifier<UnreadSummary?>(null);
  ValueListenable<UnreadSummary?> get unreadSummary => _unreadSummary;
  Future<void>? _readingUnread;
  final reconfirmed = ValueNotifier<({int sessionEpoch, int denialEpoch})?>(
    null,
  );
  final unreadError = ValueNotifier<String?>(null);
  final schoolChanges = ValueNotifier(0);
  final scrollTop = ValueNotifier<String?>(null);
  final homeRefresh = ValueNotifier(0);
  final foreground = ValueNotifier(true);
  final resumeError = ValueNotifier<String?>(null);

  int _systemPickerDepth = 0;
  bool get inSystemPicker => _systemPickerDepth > 0;

  /// Run a native OS picker (file/image/camera/SAF save) without invalidating
  /// the active form on the temporary background pause. Previews still close
  /// and the UI stays hidden while backgrounded; resume runs normal `recheck`.
  Future<T?> runSystemPicker<T>(
    Future<T?> Function() open, {
    bool waitForForeground = true,
    CancelToken? cancel,
  }) async {
    _systemPickerDepth++;
    try {
      final result = await open();
      if (waitForForeground && !foreground.value) {
        if (!await awaitForeground(cancel: cancel)) return null;
      }
      return result;
    } finally {
      _systemPickerDepth--;
    }
  }

  Future<bool> awaitForeground({
    Duration timeout = const Duration(seconds: 30),
    CancelToken? cancel,
  }) async {
    if (foreground.value) return ref.mounted;
    if (resumeError.value != null) return false;
    final epoch = sessionEpoch, denial = denialEpoch, owner = http.principal;
    final ready = Completer<bool>();
    void check() {
      if (ready.isCompleted) return;
      if (!ref.mounted ||
          resumeError.value != null ||
          sessionEpoch != epoch ||
          denialEpoch != denial ||
          http.principal != owner) {
        ready.complete(false);
      } else if (foreground.value) {
        ready.complete(true);
      }
    }

    foreground.addListener(check);
    resumeError.addListener(check);
    navigation.addListener(check);
    sensitive.addListener(check);
    if (cancel != null) {
      unawaited(
        cancel.whenCancel.then((_) {
          if (!ready.isCompleted) ready.complete(false);
        }),
      );
    }
    try {
      return await ready.future.timeout(timeout, onTimeout: () => false);
    } finally {
      foreground.removeListener(check);
      resumeError.removeListener(check);
      navigation.removeListener(check);
      sensitive.removeListener(check);
    }
  }

  int get schoolEpoch => http.schoolEpoch;
  bool get closing => user?.closureEffectiveAt != null;
  bool get member => user?.consentRequired == false;
  List<SchoolSummary> schools = const [];
  String? schoolsError;
  bool loadingSchools = false;
  int _loads = 0, _unreadRequest = 0;
  PendingIntent? _pendingIntent;
  String? _returnPrincipal;
  bool get awaitingReauthentication => _returnPrincipal != null && user == null;

  /// Forget all current form data and credentials. Restore only the authorized
  /// route, and only if the new login resolves to the original account.
  Future<void> reauthenticate(
    String route, {
    Map<String, String> params = const {},
  }) async {
    if (!member || !foreground.value) return;
    final meta =
        routes[route] ??
        _extensions.map((e) => e.routes[route]).nonNulls.firstOrNull;
    if (meta == null || !meta.allows(this) || !meta.member) {
      throw const FormatException();
    }
    remember(route, params, scoped: meta.schoolScoped);
    await _reset(revoke: true, resume: pendingIntent);
  }

  PendingIntent? get pendingIntent =>
      _pendingIntent?.attempt == _authSeq ? _pendingIntent : null;
  SchoolSummary? get currentSchool =>
      schools.where((e) => e.slug == http.school).firstOrNull;

  void remember(
    String route,
    Map<String, String> params, {
    required bool scoped,
  }) {
    final fields = {
      'id',
      'kind',
      'code',
      'draft',
      'reviewId',
      'slug',
      'mine',
      'tab',
      'mode',
      'category',
      if (route == 'search') 'q',
      if (route == 'notifications') ...['box', 'unread_only', 'section'],
      'channel',
      'course',
      'linked_kind',
      'linked_id',
      if (route == 'wikiPage') 'anchor',
      if (route == 'feedback') ...['wikiSchool', 'wikiCode', 'wikiVersion'],
      if (route == 'publicProfile') 'username',
      if (route == 'upload') 'directory',
      if (route == 'publish') ...['campus', 'zone'],
    };
    bool valid(String key, String value) => switch ((route, key)) {
      ('search', 'q') =>
        value.isNotEmpty &&
            value.runes.length <= 128 &&
            !RegExp(r'[\x00-\x1f]').hasMatch(value),
      ('notifications', 'box') => ListNotificationsBox.values.any(
        (box) => box.value == value,
      ),
      ('notifications', 'unread_only') => value == 'true' || value == 'false',
      ('notifications', 'section') => value == 'preferences',
      ('legalReading', 'version') => legalVersionPattern.hasMatch(value),
      ('legalReading', 'digest') => digestPattern.hasMatch(value),
      _ =>
        fields.contains(key) &&
            RegExp(r'^[a-zA-Z0-9_-]{1,80}$').hasMatch(value),
    };
    final target =
        routes[route] ??
        _extensions
            .map((e) => e.routes[route])
            .whereType<AppRouteMeta>()
            .firstOrNull;
    final school = switch (target?.sourceFor(params)) {
      RouteSchoolSource.resource => params['school'] ?? '',
      RouteSchoolSource.current => params['school'] ?? http.school,
      _ => '',
    };
    _pendingIntent = PendingIntent(
      route,
      Map.unmodifiable({
        for (final e in params.entries)
          if (valid(e.key, e.value)) e.key: e.value,
      }),
      scoped && schoolSlugPattern.hasMatch(school) ? school : '',
      _authSeq,
    );
  }

  int _beginLogin() {
    // A login from the anonymous shell can supersede restore without changing
    // sessionEpoch. A late refusal from that exchange must not clear the login.
    _rotationRequest?.cancel();
    http.cancelPendingRefresh();
    final intent = pendingIntent;
    _authSeq++;
    if (intent != null) {
      _pendingIntent = PendingIntent(
        intent.route,
        intent.params,
        intent.school,
        _authSeq,
      );
    }
    return _authSeq;
  }

  void cancelIntent() {
    _pendingIntent = null;
    _returnPrincipal = null;
    _flow = null;
  }

  void consumeIntent(String route) {
    if (member && pendingIntent?.route == route) _pendingIntent = null;
  }

  Future<void> loadSchools() async {
    final request = ++_loads;
    final principal = http.principal;
    final epoch = sessionEpoch;
    final version = schoolEpoch;
    final explicit = pendingIntent?.school;
    bool current() =>
        ref.mounted &&
        epoch == sessionEpoch &&
        request == _loads &&
        http.principal == principal;
    loadingSchools = true;
    schoolsError = null;
    try {
      final rows = await api.listSchools();
      if (!current()) return;
      schools = [
        for (final row in rows ?? const <SchoolSummary>[])
          if (row.status == 'active') row,
      ];
      if (schools.isEmpty) {
        _selectSchool('');
        return;
      }
      bool valid(String? slug) => schools.any((item) => item.slug == slug);
      String? selected = valid(explicit) && pendingIntent?.school == explicit
          ? explicit
          : null;
      if (selected == null && valid(http.school)) selected = http.school;
      if (selected == null) {
        final local = await schoolStore.read(principal);
        if (!current()) return;
        if (valid(local)) selected = local;
      }
      if (selected == null && member) {
        final profile = await api.myProfile();
        if (!current()) return;
        if (valid(profile.preferredSchool)) selected = profile.preferredSchool;
      }
      if (selected == null && schools.length == 1) {
        selected = schools.single.slug;
      }
      if (selected == null && member && _suggestSchools != null) {
        final suggestions = await _suggestSchools(this);
        if (!current() || !member) return;
        final candidates = suggestions.where(valid).toSet();
        if (candidates.length == 1) selected = candidates.single;
      }
      if (version == schoolEpoch) _selectSchool(selected ?? '');
    } catch (e) {
      if (current()) schoolsError = problemKey(e);
    } finally {
      if (current()) {
        loadingSchools = false;
        navigation.value++;
      }
    }
  }

  Future<void> chooseSchool(String slug, {bool makeDefault = false}) async {
    if (!schools.any((school) => school.slug == slug)) {
      throw const FormatException();
    }
    final choice = ++_loads;
    loadingSchools = false;
    final epoch = sessionEpoch;
    final principal = http.principal;
    bool current() =>
        ref.mounted &&
        choice == _loads &&
        epoch == sessionEpoch &&
        principal == http.principal;
    if (makeDefault && member) {
      final profile = await api.myProfile();
      if (!current()) return;
      if (profile.preferredSchool != slug) {
        await api.updateProfile(
          body: ProfileInputBody(
            expectedRevision: profile.profileRevision,
            preferredSchool: slug,
          ),
        );
      }
    }
    if (!current()) return;
    await _serial(() => schoolStore.write(principal, slug));
    if (!current()) return;
    schoolsError = null;
    _selectSchool(slug);
    navigation.value++;
  }

  void _selectSchool(String slug) {
    final previous = http.school;
    if (previous != slug) {
      if (pendingIntent?.school.isNotEmpty == true &&
          pendingIntent!.school != slug) {
        cancelIntent();
      }
      http.changeSchool(slug);
      // Route builders also observe navigation for initial selection.
      if (previous.isNotEmpty) schoolChanges.value++;
    }
  }

  bool get _canReadUnread =>
      ref.mounted &&
      foreground.value &&
      member &&
      capabilities.contains('notifications');

  void _setUnread(UnreadSummary? summary) {
    // Keep existing badge listeners compatible. The full summary drives the inbox.
    _unreadSummary.value = summary;
    unreadCount.value = summary?.count;
    unreadError.value = null;
  }

  void _clearUnread() {
    _unreadRequest++;
    _readingUnread = null;
    _setUnread(null);
  }

  Future<void> acknowledge(Future<UnreadSummary> receipt) async {
    _readingUnread = null;
    final request = ++_unreadRequest;
    final result = await receipt;
    if (_canReadUnread && request == _unreadRequest) _setUnread(result);
  }

  Future<void> refreshUnread() {
    if (!_canReadUnread) {
      if (ref.mounted) _clearUnread();
      return Future.value();
    }
    return _readingUnread ??= _readUnread(++_unreadRequest);
  }

  Future<void> _readUnread(int request) async {
    try {
      final summary = await api.getNotificationUnreadCount();
      if (_canReadUnread && request == _unreadRequest) _setUnread(summary);
    } catch (e) {
      if (_canReadUnread && request == _unreadRequest) {
        unreadError.value = problemKey(e);
      }
    } finally {
      if (request == _unreadRequest) _readingUnread = null;
    }
  }

  final ExternalAuthLauncher browser;
  final DeepLinkReceiver receiver;
  final FilePickerPort picker;
  late final StuHelperApiClient http;
  ApiClient get api => http.api;
  Principal? get user => state;
  final files = TemporaryFiles();
  Future<void> cleanup = Future.value();
  final sensitive = ValueNotifier(0);
  final cacheChanges = ValueNotifier(0);
  late final mediaChanges = Listenable.merge([sensitive, cacheChanges, locale]);
  int get cacheEpoch => http.cacheEpoch;

  ReadScope captureRead(
    String effectiveSchool,
    Object identity,
    Object revision,
  ) => (
    principal: http.principal,
    sessionEpoch: sessionEpoch,
    cacheEpoch: cacheEpoch,
    effectiveSchool: effectiveSchool,
    schoolEpoch: schoolEpoch,
    locale: http.locale,
    denialEpoch: denialEpoch,
    sensitiveGeneration: sensitive.value,
    resourceIdentity: identity,
    resourceRevision: revision,
  );

  bool accepts(ReadScope scope) =>
      ref.mounted &&
      foreground.value &&
      scope ==
          captureRead(
            scope.effectiveSchool,
            scope.resourceIdentity,
            scope.resourceRevision,
          );

  Future<T> scopedRead<T>(
    ReadScope scope,
    Future<T> Function() work,
    bool Function() active,
  ) async {
    void check() {
      if (!active() || !accepts(scope)) throw StateError('Expired read');
    }

    check();
    final result = await work();
    check();
    return result;
  }

  final navigation = ValueNotifier(0);
  final readingRequired = ValueNotifier<String?>(null);
  final locale = ValueNotifier(const Locale('zh', 'CN'));
  final theme = ValueNotifier(ThemeMode.system);
  int get sessionEpoch => http.sessionEpoch;
  int get denialEpoch => http.denialEpoch;
  int _authSeq = 0, _checkSeq = 0;
  ({String state, String verifier, int seq})? _flow;
  StreamSubscription<Uri>? _subscription;
  List<String> _capabilities = const [];
  List<String> get capabilities => _capabilities;
  set capabilities(List<String> next) {
    _capabilities = List.unmodifiable(next);
    if (!next.contains('notifications')) _clearUnread();
  }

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
      } catch (error, stack) {
        FlutterError.reportError(
          FlutterErrorDetails(exception: error, stack: stack, library: ext.id),
        );
      }
    }
  }

  @override
  Principal? build() {
    _extensions = ref.read(extensionsProvider);
    final resolvers = [
      ?resolveDefaultSchool,
      for (final ext in _extensions) ?ext.resolveDefaultSchool,
    ];
    if (resolvers.length > 1) {
      throw StateError('Duplicate resolveDefaultSchool registration');
    }
    _suggestSchools = resolvers.firstOrNull;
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
      onForbidden: _onForbidden,
      onReadingRequired: (slug) {
        if (user?.consentRequired == false && readingRequired.value == null) {
          readingRequired.value = slug;
        }
      },
      onSensitiveClear: clearSensitive,
      onSchoolClear: _clearContent,
      onCacheClear: () {
        cacheChanges.value++;
        _clearImages();
      },
      onAuthorizationLost: _clearUnread,
      onChallenge: challengeHandlers.isEmpty ? null : challengeHandlers.single,
      extraHeaders: hasExtraHeaders ? _mergedExtraHeaders : null,
      extraBinaryEndpoints: extraBinaryEndpoints,
      onSessionCleared: _notifyExtensionsCleared,
    );
    push =
        _providedPush ??
        PushCoordinator(PigeonPushPort(), ApiPushBindings(api));
    push.onInboxChanged = _inboxChanged;
    push.listen();
    WidgetsBinding.instance.addObserver(this);
    ref.onDispose(() {
      WidgetsBinding.instance.removeObserver(this);
      unawaited(_subscription?.cancel());
      push.dispose();
      http.dispose();
      unawaited(files.clear());
      for (final notifier in [
        reconfirmed,
        _unreadSummary,
        unreadCount,
        unreadError,
        foreground,
        resumeError,
        schoolChanges,
        scrollTop,
        homeRefresh,
        sensitive,
        cacheChanges,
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
    final seq = _authSeq,
        epoch = sessionEpoch,
        revision = http.credentialRevision;
    final rotation = http.refreshRevision;
    bool current() =>
        ref.mounted &&
        seq == _authSeq &&
        epoch == sessionEpoch &&
        revision == http.credentialRevision;
    try {
      final (info, saved) = await (
        api.capabilities(),
        _serial(vault.read),
      ).wait;
      if (!current()) return;
      capabilities = info.enabled ?? [];
      navigation.value++;
      // Dio may already have consumed the token while capabilities was pending.
      final token = rotation != http.refreshRevision
          ? http.access
          : saved == null
          ? null
          : await http.refreshSession(epoch, saved: saved);
      if (!current()) return;
      if (token == null) {
        if (capabilities.contains('catalog')) await loadSchools();
        return;
      }
      await recheck();
    } catch (error) {
      if (!current()) return;
      final e =
          error
              is ParallelWaitError<
                Object,
                (AsyncError<Object?>?, AsyncError<Object?>?)
              >
          ? (error.errors.$1 ?? error.errors.$2)!.error
          : error;
      if (const {401, 403}.contains(statusOf(e))) await _reset(denied: true);
      loginError.value = problemKey(e);
    }
  }

  CancelToken? _rotationRequest;

  Future<String?> _refresh(int epoch, String? saved) async {
    final seq = _authSeq, revision = http.credentialRevision;
    bool current() =>
        ref.mounted &&
        sessionEpoch == epoch &&
        seq == _authSeq &&
        revision == http.credentialRevision;
    final refresh = saved ?? await _serial(vault.read);
    if (refresh == null || !current()) {
      return null;
    }
    final request = _rotationRequest = CancelToken();
    final TokenPair pair;
    try {
      pair = await api.refreshTokenSession(
        cancelToken: request,
        body: RefreshInputBody(refreshToken: refresh),
      );
    } finally {
      if (identical(_rotationRequest, request)) _rotationRequest = null;
    }
    if (!current()) return null;
    await _serial(() async {
      if (current()) await vault.write(pair.refreshToken);
    });
    return current() ? pair.accessToken : null;
  }

  @override
  void didHaveMemoryPressure() {
    http.releaseMemory();
  }

  // School changes retire school content without invalidating account forms.
  int _accountGeneration = 0;
  int get accountGeneration => _accountGeneration;

  void clearSensitive() {
    _accountGeneration++;
    _clearContent();
  }

  void _clearContent() {
    sensitive.value++;
    cleanup = files.clear();
    _clearImages();
  }

  void _clearImages() {
    final images = PaintingBinding.instance.imageCache;
    images.clear();
    images.clearLiveImages();
  }

  void language(Locale next) {
    http.locale = next.toLanguageTag();
    locale.value = next;
  }

  Future<void> _reset({
    bool denied = false,
    bool revoke = false,
    PendingIntent? resume,
  }) async {
    _authSeq++;
    _flow = null;
    _checkSeq++;
    _confirming = null;
    _waiting = null;
    cancelIntent();
    if (resume != null) {
      _returnPrincipal = http.principal;
      _pendingIntent = PendingIntent(
        resume.route,
        resume.params,
        resume.school,
        _authSeq,
      );
    }
    _loads++;
    loadingSchools = false;
    schoolsError = null;
    schools = const [];
    readingRequired.value = null;
    final previousAccess = http.access;
    final revokePush = denied && push.hasBinding;
    final detached = push.terminate(
      denied ? PushTermination.terminal401 : PushTermination.logout,
    );
    http.clear(denied: denied);
    state = null;
    loginError.value = null;
    navigation.value++;
    await _clearVault(revoke: revoke || revokePush, access: previousAccess);
    await detached;
  }

  Future<void> _clearVault({required bool revoke, String? access}) async {
    final old = await _serial(() async {
      String? previous;
      try {
        if (revoke && vault is! BiometricGuard) previous = await vault.read();
      } finally {
        await vault.clear();
      }
      return previous;
    });
    if (vault case BiometricGuard(deletionFailed: true)) {
      loginError.value = 'auth.logoutUnconfirmed';
    }
    if (revoke && (old != null || access != null)) {
      try {
        await api.revokeTokenSession(
          body: RevokeInputBody(
            refreshToken: old,
            accessToken: old == null ? access : null,
          ),
        );
      } catch (_) {
        if (state == null) loginError.value = 'auth.logoutUnconfirmed';
      }
    }
  }

  Future<void> logout() => _reset(revoke: true);

  Future<void> _login(
    Future<TokenPair> Function() issue, {
    bool oidc = false,
  }) async {
    final guard = vault;
    if (guard is BiometricGuard && guard.requiresOidc && !oidc) {
      throw StateError('OIDC required');
    }
    final seq = _authSeq + 1;
    if (state != null || http.access != null) {
      await _reset(revoke: true);
    } else {
      _beginLogin();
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
    await _serial(
      () => oidc && guard is BiometricGuard
          ? guard.writeAfterOidc(pair.refreshToken)
          : vault.write(pair.refreshToken),
    );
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

  Future<void> beginOidc() => beginBrowserLogin(
    '/api/v1/auth/oidc/mobile/login',
    stepUp: awaitingReauthentication,
  );

  Future<void> beginBrowserLogin(String path, {bool stepUp = false}) async {
    if (!RegExp(r'^/api/v1/[a-zA-Z0-9_/-]+$').hasMatch(path)) {
      throw const FormatException();
    }
    final verifier = nonce();
    final flow = (state: nonce(), verifier: verifier, seq: _beginLogin());
    _flow = flow;
    final digest = sha256.convert(ascii.encode(verifier));
    final uri = Uri.parse('$origin$path').replace(
      queryParameters: {
        'client_kind': 'native',
        if (stepUp) 'reauthenticate': 'true',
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
      oidc: true,
    );
  }

  Future<void>? _confirming;
  bool _recoverUnread = false;
  ({int schoolEpoch, QueueScope scope})? _waiting;
  ({int schoolEpoch, QueueScope scope})? get _waitingKey {
    if (!member || !capabilities.contains('moderation')) return null;
    final scope = moderationScopes(user, http.school).firstOrNull;
    return scope == null ? null : (schoolEpoch: schoolEpoch, scope: scope);
  }

  int _unreadAtDenial = 0;
  int _lifecycle = 0;

  // A hidden workbench can claim this when it next becomes visible. Its own
  // grants, scope and request generation must still match before publishing.
  bool takeWaitingRecovery() {
    final event = reconfirmed.value;
    if (_waiting == null ||
        _waiting != _waitingKey ||
        !foreground.value ||
        !member ||
        event?.sessionEpoch != sessionEpoch ||
        event?.denialEpoch != denialEpoch) {
      return false;
    }
    _waiting = null;
    return true;
  }

  Future<void> _onForbidden(String path, bool recovery) {
    if (!foreground.value || !member) return Future.value();
    if (_confirming == null) {
      _recoverUnread = !recovery;
      _waiting = recovery ? null : _waitingKey;
    }
    _unreadAtDenial = _unreadRequest;
    if (path == '/api/v1/notifications/unread-count' || recovery) {
      _recoverUnread = false;
      if (path == '/api/v1/notifications/unread-count') {
        unreadError.value = 'error.forbidden';
      }
    }
    if (path == '/api/v1/admin/moderation/summary' || recovery) {
      _waiting = null;
    }
    return _confirming ??= _confirm(sessionEpoch, _lifecycle, recovery);
  }

  Future<void> _confirm(int epoch, int lifecycle, bool recovery) async {
    final id = http.principal;
    bool current() =>
        ref.mounted &&
        sessionEpoch == epoch &&
        lifecycle == _lifecycle &&
        foreground.value;
    try {
      await _checkSession();
      if (!current() || !member || user?.id != id) return;
      final restore =
          _recoverUnread &&
          _unreadAtDenial == _unreadRequest &&
          capabilities.contains('notifications');
      _recoverUnread = false;
      if (restore) unawaited(http.recover(refreshUnread));
      if (!recovery) {
        reconfirmed.value = (sessionEpoch: epoch, denialEpoch: denialEpoch);
      }
    } catch (error) {
      if (current()) {
        await _reset(denied: true);
        if (ref.mounted && user == null) loginError.value = problemKey(error);
      }
    } finally {
      if (current()) _confirming = null;
    }
  }

  Future<void> recheck() => _confirming ?? _checkSession();

  Future<void> _checkSession() async {
    if (http.access == null) {
      if (state != null) await _reset(denied: true);
      return;
    }
    final revision = http.credentialRevision;
    final seq = ++_checkSeq;
    final epoch = sessionEpoch;
    final previous = state;
    final next = await api.session();
    if (!ref.mounted || seq != _checkSeq || epoch != sessionEpoch) return;
    if (revision != http.credentialRevision ||
        http.access == null ||
        previous != null &&
            (next.id != previous.id || http.principal != previous.id)) {
      return _reset(denied: true);
    }
    if (previous != null &&
        (previous.isSuperAdmin != next.isSuperAdmin ||
            previous.consentRequired != next.consentRequired ||
            jsonEncode(previous.grants) != jsonEncode(next.grants))) {
      http.invalidateAuthorization();
    }
    if (previous == null && http.principal != next.id) {
      http.changeSchool('');
    }
    if (_returnPrincipal != null && _returnPrincipal != next.id) cancelIntent();
    _returnPrincipal = null;
    http.principal = next.id;
    loginError.value = null;
    state = next;
    if (!member || closing) {
      final detached = push.terminate(
        closing ? PushTermination.closeAccount : PushTermination.optOut,
      );
      // A refusal during bind can itself trigger this recheck.
      if (closing && _confirming == null) {
        await detached;
        if (!ref.mounted || seq != _checkSeq || epoch != sessionEpoch) return;
      } else {
        detached.ignore();
      }
    }
    if (member && (previous == null || previous.consentRequired)) {
      if (capabilities.any(
        const {
          'catalog',
          'community',
          'reviews',
          'resources',
          'groups',
        }.contains,
      )) {
        unawaited(loadSchools());
      }
      unawaited(refreshUnread());
    }
    navigation.value++;
  }

  Future<void> resume() async {
    final lifecycle = ++_lifecycle;
    bool current() => ref.mounted && lifecycle == _lifecycle;
    resumeError.value = null;
    try {
      await recheck();
    } catch (error) {
      if (!current()) return;
      loginError.value = problemKey(error);
      if (user != null || http.access != null) {
        // Do not reveal the previous principal while a transient failure
        // leaves the session unverified. The shell provides a retry action.
        resumeError.value = loginError.value;
        return;
      }
    }
    if (!current()) return;
    foreground.value = true;
    if (member && !closing) push.renewIfNeeded().ignore();
    await refreshUnread();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      if (_confirming != null && foreground.value) return;
      unawaited(resume());
    } else if (state == AppLifecycleState.hidden ||
        state == AppLifecycleState.paused ||
        state == AppLifecycleState.detached) {
      _lifecycle++;
      _checkSeq++;
      _confirming = null;
      _waiting = null;
      if (vault case final BiometricGuard guard) guard.cancel();
      resumeError.value = null;
      foreground.value = false;
      if (_systemPickerDepth > 0 && state != AppLifecycleState.detached) {
        http.closePreviews();
        _clearImages();
      } else {
        http.invalidateAuthorization();
      }
    }
  }
}
