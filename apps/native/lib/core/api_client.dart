import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'dart:io' show HttpDate;
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';

import '../api/binary.gen.dart';
import '../api/generated/api.dart';
import '../platform/file_bridge.dart';
import 'extensions.dart';
import 'validators.dart';

const chunkBytes = 4 * 1024 * 1024;
const previewLimit = 50 * 1024 * 1024;
const skipChallengeExtraKey = '_skipChallenge';
const bestEffortVisitExtraKey = '_bestEffortVisit';
const _inChallengeZone = #_inChallengeZone;
const _inRecovery = #_inRecovery;
const _actionScope = #_actionScope;
const _accountUpload = 'stuhelper.accountUpload';
const _accountPaths = [
  '/api/v1/auth',
  '/api/v1/profile',
  '/api/v1/oauth',
  '/api/v1/users',
  '/api/v1/me/oauth-grants',
  '/api/v1/me/developer-apps',
  '/api/v1/me/feedback',
  '/api/v1/feedback/tickets',
  '/api/v1/favorites',
  '/api/v1/me/review-drafts',
  '/api/v1/me/reviews',
  '/api/v1/me/review-votes',
  '/api/v1/me/resources',
  '/api/v1/me/groups',
  '/api/v1/me/recent-courses',
  '/api/v1/system',
  '/api/v1/legal',
  '/api/v1/notifications',
];
const _reservedExtraHeaders = {
  'authorization',
  'accept-language',
  'if-none-match',
  'cookie',
  'x-csrf-token',
};
bool isAccountUpload(CreateUploadBodyPurpose purpose) =>
    purpose == CreateUploadBodyPurpose.profileAvatar ||
    purpose == CreateUploadBodyPurpose.feedbackAttachment;

bool isPreviewableMime(String mime) => const {
  'application/pdf',
  'image/png',
  'image/gif',
  'image/jpeg',
  'image/webp',
  'text/plain',
  'text/markdown',
}.contains(mime);

String nonce() {
  final random = Random.secure();
  return base64Url
      .encode(List.generate(32, (_) => random.nextInt(256)))
      .replaceAll('=', '');
}

int? statusOf(Object? error) =>
    error is DioException ? error.response?.statusCode : null;
String problemKey(Object? error) {
  if (error is FormatException) return 'error.invalid';
  if (error is! DioException) return 'error.internal';
  final data = error.response?.data;
  if (data is Map && data['code'] is String) return 'error.${data['code']}';
  return switch (statusOf(error)) {
    401 => 'error.unauthorized',
    403 => 'error.forbidden',
    409 => 'error.conflict',
    422 => 'error.invalid',
    _ => 'error.network',
  };
}

typedef ProblemMeta = ({
  List<String> eligibilityMissing,
  String? entitlementFeature,
  String? readingSlug,
});

ProblemMeta? problemMeta(Object? error) {
  if (error is! DioException) return null;
  final headers = error.response?.headers;
  if (headers == null) return null;
  final missingRaw = headers['x-eligibility-missing']?.join(',') ?? '';
  final missing = missingRaw
      .split(',')
      .map((s) => s.trim())
      .where((s) => s.isNotEmpty)
      .toList();
  final feature = headers.value('x-entitlement-feature')?.trim();
  final slug = headers.value('x-reading-slug')?.trim();
  if (missing.isEmpty &&
      (feature == null || feature.isEmpty) &&
      (slug == null || slug.isEmpty)) {
    return null;
  }
  return (
    eligibilityMissing: missing,
    entitlementFeature: feature != null && feature.isNotEmpty ? feature : null,
    readingSlug: slug != null && slug.isNotEmpty ? slug : null,
  );
}

typedef _Scope = (String, String?, String, String);
typedef _Entry = ({String tag, Object? data});

// A reader owns only its own streams. Closing it must not close previews in
// another route or a modal.
class PreviewCancellation {
  final _token = CancelToken();
  bool _cancelled = false;
  bool get active => !_cancelled;
  CancelToken get cancelToken => _token;
  void cancel() {
    _cancelled = true;
    _token.cancel();
  }
}

const _purposeHeader = 'x-stuhelper-delivery-purpose';

/// Capture the server date for this reading attempt only.
final class ResponseClock {
  static const _key = 'stuhelper.responseClock';
  Map<String, Object?> get extra => {_key: this};
  DateTime? serverTime;
  void _capture(Headers headers) {
    final value = headers['date']?.firstOrNull;
    if (value == null) return;
    try {
      serverTime = HttpDate.parse(value);
    } on Exception {
      // An unavailable HTTP date never relaxes the server's reading gate.
    }
  }
}

/// Supply [extra] to a generated operation that must never return cacheable
/// content. Response metadata stays local to this request, including streams.
final class NoStoreReceipt {
  static const _key = 'stuhelper.requireNoStore';
  Map<String, Object?> get extra => {_key: this};
  String? _cacheControl;
  String? get cacheControl => _cacheControl;

  void _accept(Headers headers) {
    final policy = headers['cache-control']?.join(',');
    if (policy == null ||
        policy.contains('"') ||
        !policy.split(',').any((v) => v.trim().toLowerCase() == 'no-store')) {
      throw StateError('Response requires Cache-Control: no-store');
    }
    _cacheControl = policy;
  }
}

bool _noReuse(Headers headers) {
  final purposes = headers[_purposeHeader];
  return (headers['cache-control']
              ?.join(',')
              .toLowerCase()
              .contains('no-store') ??
          false) ||
      (purposes != null &&
          (purposes.length != 1 ||
              purposes.single != DeliveryPurpose.publicCacheable.value));
}

// A weak annotation preserves restrictions without retaining media bytes.
final _memoryOnly = Expando<bool>();
bool requiresDirectDecode(Uint8List bytes) => _memoryOnly[bytes] == true;

class StuHelperApiClient {
  StuHelperApiClient({
    required this.origin,
    required this.refresh,
    required this.onDenied,
    required this.onForbidden,
    required this.onSensitiveClear,
    this.onSchoolClear,
    this.onAuthorizationLost,
    this.onCacheClear,
    this.onReadingRequired,
    this.onChallenge,
    this.extraHeaders,
    this.extraBinaryEndpoints = const [],
    this.onSessionCleared,
    HttpClientAdapter? adapter,
  }) {
    final uri = Uri.parse(origin);
    if (origin != uri.origin ||
        uri.userInfo.isNotEmpty ||
        (uri.scheme != 'https' &&
            !(uri.scheme == 'http' &&
                const {'localhost', '127.0.0.1', '::1'}.contains(uri.host)))) {
      throw ArgumentError('Expected a secure API origin');
    }
    _dio.httpClientAdapter = _HeaderAdapter(adapter ?? _dio.httpClientAdapter);
  }

  final String origin;
  final Future<String?> Function(int epoch, String? saved) refresh;
  final void Function()? onCacheClear;
  final Future<void> Function() onDenied;
  final Future<void> Function(String path, bool recovery) onForbidden;
  final void Function(String slug)? onReadingRequired;
  final void Function() onSensitiveClear;
  final void Function()? onSchoolClear;
  final void Function()? onAuthorizationLost;
  final Future<bool> Function(DioException error, Dio dio)? onChallenge;
  final Map<String, String> Function()? extraHeaders;
  final List<NativeBinaryEndpointSpec> extraBinaryEndpoints;
  final void Function()? onSessionCleared;
  late final _dio = _SessionDio(this);
  late final api = ApiClient(_dio);
  T createApiClient<T>(T Function(Dio dio) factory) => factory(_dio);
  String principal = '', _school = '', locale = 'zh-CN';
  String get school => _school;
  String? _access;
  String? get access => _access;
  // Replacing credentials from outside the negotiated refresh protocol
  // invalidates any outstanding identity check, even for the same user ID.
  int _credentialRevision = 0;
  int get credentialRevision => _credentialRevision;
  set access(String? value) {
    if (_access != value) {
      _credentialRevision++;
      cancelPendingRefresh();
    }
    _access = value;
  }

  int sessionEpoch = 0, schoolEpoch = 0, denialEpoch = 0;
  int _cacheEpoch = 0;
  int get cacheEpoch => _cacheEpoch;

  // Only the first refusal for an in-flight generation owns its invalidation.
  // Retried requests capture the new generation and share the same rotation.
  void _expireCache(int expected, CancelToken pending) {
    if (_cacheEpoch != expected) return;
    _cacheEpoch++;
    _cache.clear();
    _previews.remove(pending);
    closePreviews();
    onCacheClear?.call();
  }

  void changeSchool(String next) {
    if (school == next) return;
    schoolEpoch++;
    _school = next;
    for (final token in _schoolRequests.toList()) {
      token.cancel();
    }
    _schoolRequests.clear();
    _cache.removeWhere((key, _) => key.$2 != null);
    closePreviews();
    (onSchoolClear ?? onSensitiveClear)();
  }

  // Scope an entire async action, including requests started after an await.
  T inSchool<T>(int version, T Function() action) =>
      runZoned(action, zoneValues: {_actionScope: (sessionEpoch, version)});

  Future<T> recover<T>(Future<T> Function() read) =>
      runZoned(read, zoneValues: const {_inRecovery: true, _actionScope: null});

  final _schoolRequests = <CancelToken>{};
  final _active = <CancelToken>{};
  final _previews = <CancelToken>{};
  int _previewGeneration = 0;
  void closePreviews() {
    _previewGeneration++;
    for (final token in _previews.toList()) {
      token.cancel();
    }
    _previews.clear();
  }

  void _cancelAll() {
    for (final token in _active.toList()) {
      token.cancel();
    }
    _active.clear();
    _schoolRequests.clear();
  }

  Future<String?>? _refreshing;
  Future<bool>? _activeChallenge;
  String? _activeChallengeMode;
  final _cache = <_Scope, _Entry>{};
  int get cacheSize => _cache.length;

  void releaseMemory() {
    _cacheEpoch++;
    closePreviews();
    _cache.clear();
    onSensitiveClear();
  }

  void clear({bool denied = false}) {
    sessionEpoch++;
    if (denied) denialEpoch++;
    access = null;
    principal = '';
    _school = '';
    closePreviews();
    _cancelAll();
    _cache.clear();
    cancelPendingRefresh();
    _activeChallenge = null;
    _activeChallengeMode = null;
    onAuthorizationLost?.call();
    onSensitiveClear();
    onSessionCleared?.call();
  }

  void dispose() {
    _cancelAll();
    _dio.close(force: true);
  }

  void invalidateAuthorization() {
    _cache.clear();
    denialEpoch++;
    closePreviews();
    onAuthorizationLost?.call();
    onSensitiveClear();
  }

  Future<bool> _resolveChallenge(DioException error, int epoch) async {
    final handler = onChallenge;
    if (handler == null || Zone.current[_inChallengeZone] == true) {
      return false;
    }
    final header = error.response?.headers.value('x-guard-challenge') ?? '';
    final modeMatch = RegExp(r'mode=(public|member)').firstMatch(header);
    final scopeMatch = RegExp(r'scope=(auth|read|write|download)')
        .firstMatch(header);
    final mode =
        modeMatch?.group(1) ??
        (scopeMatch?.group(1) == 'auth' ? 'public' : 'member');
    for (;;) {
      _check(epoch);
      if (_activeChallenge != null && _activeChallengeMode != mode) {
        try {
          await _activeChallenge;
        } catch (_) {}
        continue;
      }
      if (_activeChallenge == null) {
        _activeChallengeMode = mode;
        late final Future<bool> pending;
        pending =
            Future<bool>.sync(
              () => runZoned(
                () => handler(error, _dio),
                zoneValues: const {_inChallengeZone: true},
              ),
            ).whenComplete(() {
              if (identical(_activeChallenge, pending)) {
                _activeChallenge = null;
                _activeChallengeMode = null;
              }
            });
        unawaited(pending.then<void>((_) {}, onError: (Object _) {}));
        _activeChallenge = pending;
      }
      final result = await _activeChallenge!;
      _check(epoch);
      return result;
    }
  }

  int _refreshRevision = 0;
  int get refreshRevision => _refreshRevision;

  void cancelPendingRefresh() => _refreshing = null;

  Future<String?> refreshSession(int epoch, {String? saved}) {
    _check(epoch);
    final active = _refreshing;
    if (active != null) return active;
    late final Future<String?> pending;
    pending = _rotate(epoch, saved).whenComplete(() {
      if (identical(_refreshing, pending)) _refreshing = null;
    });
    return _refreshing = pending;
  }

  Future<String?> _rotate(int epoch, String? saved) async {
    final revision = credentialRevision;
    final token = await refresh(epoch, saved);
    _check(epoch);
    if (revision != credentialRevision || token == null) return null;
    _refreshRevision++;
    return _access = token;
  }

  void _check(int epoch) {
    if (epoch != sessionEpoch) throw StateError('Expired session');
  }

  Future<String> upload(
    PickedFile file,
    CreateUploadBodyPurpose purpose, {
    String? schoolSlug,
    void Function(int)? progress,
    void Function(Upload)? onComplete,
    PreviewCancellation? cancellation,
  }) async {
    final epoch = sessionEpoch, schoolVersion = schoolEpoch;
    final owner = principal, generation = denialEpoch;
    final token = cancellation?.cancelToken ?? CancelToken();
    final accountScoped = isAccountUpload(purpose);
    final target = schoolSlug ?? school;
    final extra = {if (accountScoped) _accountUpload: true};
    void checkUpload() {
      if (token.isCancelled) throw token.cancelError!;
      _check(epoch);
      if (!accountScoped && schoolVersion != schoolEpoch) {
        throw StateError('Expired upload');
      }
    }

    checkUpload();
    var upload = await api.createUpload(
      cancelToken: token,
      extra: extra,
      school: accountScoped || target.isEmpty ? null : target,
      idempotencyKey: nonce(),
      body: CreateUploadBody(
        declaredSize: file.size,
        filename: file.name,
        purpose: purpose,
      ),
    );
    checkUpload();
    if (upload.assetId != null) {
      onComplete?.call(upload);
      return upload.assetId!;
    }
    final id = upload.id;
    final input = StreamIterator(file.bytes);
    _active.add(token);
    if (!accountScoped) _schoolRequests.add(token);
    token.whenCancel.then((_) => input.cancel()).ignore();
    try {
      var skip = upload.uploadedBytes;
      final buffer = BytesBuilder(copy: false);
      while (await input.moveNext()) {
        final part = input.current;
        checkUpload();
        var index = min(skip, part.length);
        skip -= index;
        while (index < part.length) {
          final end = min(index + chunkBytes - buffer.length, part.length);
          buffer.add(Uint8List.sublistView(part, index, end));
          index = end;
          final offset = upload.uploadedBytes;
          final next = offset + buffer.length;
          if (next > file.size) throw const FormatException();
          if (buffer.length == chunkBytes || next == file.size) {
            final endpoint = offset == 0 && next == file.size
                ? BinaryEndpoint.uploadPUT
                : BinaryEndpoint.uploadPATCH;
            final path = endpoint.template.replaceFirst(
              '{id}',
              Uri.encodeComponent(upload.id),
            );
            final result = await _dio.request<Map<String, dynamic>>(
              path,
              cancelToken: token,
              data: buffer.takeBytes(),
              options: Options(
                method: endpoint.method,
                extra: extra,
                contentType: 'application/octet-stream',
                headers: {'Upload-Offset': offset},
              ),
            );
            checkUpload();
            upload = Upload.fromJson(result.data!);
            if (upload.uploadedBytes != next) throw const FormatException();
            progress?.call(next);
          }
        }
      }
      checkUpload();
      if (upload.uploadedBytes != file.size || upload.assetId == null) {
        throw const FormatException();
      }
    } catch (_) {
      // The failed request's token may already be cancelled. Cleanup is a
      // separate operation, scoped to the same owner and school only.
      if (upload.assetId == null &&
          sessionEpoch == epoch &&
          (accountScoped || schoolEpoch == schoolVersion) &&
          generation == denialEpoch &&
          principal == owner) {
        api.uploadDELETE(id: id, extra: extra).ignore();
      }
      rethrow;
    } finally {
      _active.remove(token);
      _schoolRequests.remove(token);
      // A failing platform stream must not mask the original upload error.
      await input.cancel().catchError((Object _) {});
    }
    checkUpload();
    onComplete?.call(upload);
    return upload.assetId!;
  }

  static bool matchesTemplate(String template, Uri uri) {
    final parts = uri.pathSegments, expected = Uri.parse(template).pathSegments;
    if (parts.length != expected.length) return false;
    for (var i = 0; i < parts.length; i++) {
      if (expected[i].startsWith('{') && expected[i].endsWith('}')
          ? !RegExp(r'^[\w-]+$').hasMatch(parts[i])
          : expected[i] != parts[i]) {
        return false;
      }
    }
    return true;
  }

  static bool matches(BinaryEndpoint endpoint, Uri uri) =>
      matchesTemplate(endpoint.template, uri);

  Future<T> _binary<T>(
    String path, {
    required bool download,
    required Future<T> Function(Stream<Uint8List>, DeliveryPurpose, bool)
    consume,
    UserExport? userAction,
    PreviewCancellation? cancellation,
  }) async {
    final uri = Uri.parse(path);
    final rawPath = path.split('?').first;
    if (uri.hasScheme ||
        uri.hasAuthority ||
        uri.hasFragment ||
        !path.startsWith('/api/v1/') ||
        uri.path != rawPath ||
        rawPath.contains('%') ||
        path.contains('..') ||
        path.contains('%2f') ||
        path.contains('%2F')) {
      throw const FormatException();
    }
    final coreEndpoint = BinaryEndpoint.values
        .where((e) => e.method == 'GET' && matches(e, uri))
        .firstOrNull;
    final extEndpoint = coreEndpoint == null
        ? extraBinaryEndpoints
              .where(
                (e) =>
                    e.method.toUpperCase() == 'GET' &&
                    matchesTemplate(e.template, uri),
              )
              .firstOrNull
        : null;
    final declared =
        coreEndpoint?.deliveryPurpose ??
        (extEndpoint?.download == true
            ? DeliveryPurpose.explicitExport
            : DeliveryPurpose.memoryOnly);
    final endpointDownload = coreEndpoint == null
        ? extEndpoint?.download
        : declared == DeliveryPurpose.explicitExport;
    if (endpointDownload == null ||
        download != endpointDownload ||
        uri.hasQuery &&
            (!download ||
                uri.queryParametersAll.length != 1 ||
                uri.queryParametersAll['ticket']?.length != 1)) {
      throw const FormatException();
    }
    final epoch = sessionEpoch, schoolVersion = schoolEpoch;
    void checkStream() {
      _check(epoch);
      if (schoolEpoch != schoolVersion) throw StateError('Expired school');
    }

    checkStream();
    final token = cancellation?._token ?? CancelToken();
    if (!download) {
      _previews.add(token);
    }
    userAction?.onCancelRequest = token.cancel;
    _active.add(token);
    _schoolRequests.add(token);
    try {
      final generation = denialEpoch;
      final singleFile = coreEndpoint == BinaryEndpoint.downloadResourceFile;
      var res = await _dio.get<ResponseBody>(
        path,
        cancelToken: token,
        options: Options(
          responseType: ResponseType.stream,
          headers: {
            if (coreEndpoint == BinaryEndpoint.getSchoolWikiRevisionImage ||
                coreEndpoint == BinaryEndpoint.getMyWikiDraftImage ||
                coreEndpoint == BinaryEndpoint.getMyWikiSubmissionImage)
              'Cache-Control': 'no-store',
          },
          validateStatus: (status) =>
              status == 200 || singleFile && status == 307,
        ),
      );
      final values = res.headers[_purposeHeader];
      final supplied = DeliveryPurpose.values
          .where((p) => values?.length == 1 && p.value == values!.single)
          .firstOrNull;
      final purpose = supplied == null || supplied.index < declared.index
          ? DeliveryPurpose.memoryOnly
          : supplied;
      final noReuse =
          _noReuse(res.headers) ||
          purpose != DeliveryPurpose.publicCacheable ||
          !RegExp(r'^"[^"]+"$').hasMatch(res.headers.value('etag') ?? '');
      if (download && purpose != DeliveryPurpose.explicitExport) {
        await res.data!.stream.listen(null).cancel();
        throw const FormatException();
      }
      if (res.statusCode == 307) {
        await res.data!.stream.listen(null).cancel();
        checkStream();
        final location = Uri.tryParse(res.headers.value('location') ?? '');
        if (generation != denialEpoch ||
            location == null ||
            location.scheme != 'https' ||
            location.host.isEmpty ||
            location.hasFragment ||
            location.userInfo.isNotEmpty) {
          throw const FormatException();
        }
        // The signed URL authorizes one object. Never forward session headers
        // or follow another redirect. The session still owns cancellation.
        res = await _anonymous().getUri<ResponseBody>(
          location,
          cancelToken: token,
          options: Options(
            responseType: ResponseType.stream,
            validateStatus: (status) => status == 200,
          ),
        );
        // Storage may further restrict the authorized redirect, never grant export.
        if (res.headers[_purposeHeader] != null &&
            res.headers[_purposeHeader]!.join(',') !=
                DeliveryPurpose.explicitExport.value) {
          await res.data!.stream.listen(null).cancel();
          throw const FormatException();
        }
      }
      final body = res.data!;
      checkStream();
      if (generation != denialEpoch || userAction?.cancelled == true) {
        await body.stream.listen(null).cancel();
        throw StateError('Expired delivery');
      }
      final limit = coreEndpoint == BinaryEndpoint.getUserAvatar
          ? 5 << 20
          : previewLimit;
      if (!download &&
          (int.tryParse(res.headers.value('content-length') ?? '') ?? 0) >
              limit) {
        await body.stream.listen(null).cancel();
        throw const FormatException();
      }
      Stream<Uint8List> read() async* {
        var total = 0;
        await for (final bytes in body.stream) {
          checkStream();
          total += bytes.length;
          if (generation != denialEpoch || (!download && total > limit)) {
            throw const FormatException();
          }
          yield bytes;
        }
        checkStream();
        if (generation != denialEpoch) throw StateError('Expired delivery');
      }

      return await consume(read(), purpose, noReuse);
    } finally {
      userAction?.onCancelRequest = null;
      _previews.remove(token);
      _active.remove(token);
      _schoolRequests.remove(token);
      token.cancel();
    }
  }

  (String, int, int, int, String, int, int) get _previewScope => (
    principal,
    sessionEpoch,
    cacheEpoch,
    schoolEpoch,
    locale,
    denialEpoch,
    _previewGeneration,
  );

  DioForNative _anonymous() => DioForNative(
    BaseOptions(
      followRedirects: false,
      connectTimeout: _dio.options.connectTimeout,
      receiveTimeout: _dio.options.receiveTimeout,
    ),
  )..httpClientAdapter = _dio.httpClientAdapter;

  /// User-provided avatars never receive account, language or extension
  /// headers. Keep the same preview lifecycle and decode budget as local images.
  Future<Uint8List> externalAvatar(
    String url, {
    PreviewCancellation? cancellation,
  }) async {
    final uri = checkedWebUri(url);
    if (url.length > 1024 ||
        uri == null ||
        (uri.origin == origin && uri.path.startsWith('/api/'))) {
      throw const FormatException();
    }
    final token = cancellation?.cancelToken ?? CancelToken();
    final scope = _previewScope;
    _previews.add(token);
    try {
      final response = await _anonymous().getUri<ResponseBody>(
        uri,
        cancelToken: token,
        options: Options(
          responseType: ResponseType.stream,
          validateStatus: (status) => status == 200,
        ),
      );
      const limit = 2 * 1024 * 1024;
      final type = response.headers
          .value('content-type')
          ?.split(';')
          .first
          .trim()
          .toLowerCase();
      final body = response.data!.stream;
      if (type == null ||
          !type.startsWith('image/') ||
          !isPreviewableMime(type) ||
          (int.tryParse(response.headers.value('content-length') ?? '') ?? 0) >
              limit) {
        await body.listen(null).cancel();
        throw const FormatException();
      }
      final buffer = BytesBuilder(copy: false);
      await for (final chunk in body) {
        if (token.isCancelled || scope != _previewScope) {
          throw StateError('Expired preview');
        }
        if (chunk.length > limit - buffer.length) {
          throw const FormatException();
        }
        buffer.add(chunk);
      }
      if (token.isCancelled || scope != _previewScope) {
        throw StateError('Expired preview');
      }
      final result = buffer.takeBytes();
      _memoryOnly[result] = true;
      return result;
    } finally {
      _previews.remove(token);
      token.cancel();
    }
  }

  Future<Uint8List> preview(
    String path,
    String mime, {
    PreviewCancellation? cancellation,
  }) async {
    if (!isPreviewableMime(mime)) throw const FormatException();
    final scope = _previewScope;
    return _binary(
      path,
      download: false,
      cancellation: cancellation,
      consume: (stream, purpose, noReuse) async {
        final bytes = BytesBuilder(copy: false);
        await for (final chunk in stream) {
          bytes.add(chunk);
        }
        if (scope != _previewScope || cancellation?.active == false) {
          throw StateError('Expired preview');
        }
        final result = bytes.takeBytes();
        if (noReuse) _memoryOnly[result] = true;
        return result;
      },
    );
  }

  Future<void> download(
    String path,
    String mime,
    TemporaryFiles files, {
    required UserExport userAction,
  }) async {
    if (!userAction.available || !TemporaryFiles.formats.containsKey(mime)) {
      throw const FormatException();
    }
    await _binary(
      path,
      download: true,
      userAction: userAction,
      consume: (stream, purpose, _) =>
          files.open(stream, mime, purpose: purpose, userAction: userAction),
    );
  }

  Future<Map<String, dynamic>> uploadBinary(
    String path,
    Uint8List bytes,
    String contentType, {
    String? idempotencyKey,
    Map<String, String>? queryParameters,
  }) async {
    final uri = Uri.parse(path);
    final matched = extraBinaryEndpoints.any(
      (e) =>
          e.method.toUpperCase() == 'POST' && matchesTemplate(e.template, uri),
    );
    if (uri.hasScheme ||
        uri.hasAuthority ||
        uri.hasFragment ||
        uri.hasQuery ||
        !path.startsWith('/api/v1/') ||
        uri.path != path ||
        path.contains('%') ||
        path.contains('..') ||
        !matched ||
        contentType.trim().isEmpty) {
      throw const FormatException();
    }
    final epoch = sessionEpoch;
    final result = await _dio.post<Map<String, dynamic>>(
      path,
      queryParameters: queryParameters,
      data: bytes,
      options: Options(
        contentType: contentType,
        headers: {
          if (idempotencyKey != null && idempotencyKey.isNotEmpty)
            'Idempotency-Key': idempotencyKey,
        },
      ),
    );
    _check(epoch);
    return result.data ?? const <String, dynamic>{};
  }
}

// Dio validates status before decoding, but validateStatus cannot inspect
// challenge headers. Observe only the originating session request here. A
// storage redirect using the same adapter has no associated callback.
class _HeaderAdapter implements HttpClientAdapter {
  _HeaderAdapter(this.delegate);
  final HttpClientAdapter delegate;
  static final listeners = Expando<void Function(ResponseBody)>();

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? stream,
    Future<void>? cancelFuture,
  ) async {
    final response = await delegate.fetch(options, stream, cancelFuture);
    if (options.cancelToken?.isCancelled != true) {
      listeners[options]?.call(response);
    }
    return response;
  }

  @override
  void close({bool force = false}) => delegate.close(force: force);
}

// Capture scope before Dio schedules any interceptor microtasks. A late
// callback must never be sent with credentials from the next account.
class _SessionDio extends DioForNative {
  _SessionDio(this.client)
    : super(
        BaseOptions(
          baseUrl: client.origin,
          followRedirects: false,
          connectTimeout: const Duration(seconds: 15),
          receiveTimeout: const Duration(seconds: 60),
        ),
      );
  final StuHelperApiClient client;

  @override
  Future<Response<T>> fetch<T>(RequestOptions request) async {
    // A completed request must release its cancellation listeners, including
    // any captured body. Streaming callers keep their token until EOF.
    final token = request.cancelToken ?? CancelToken();
    final owned = client._active.add(token);
    request.cancelToken = token;
    try {
      return await _send<T>(request);
    } finally {
      _HeaderAdapter.listeners[request] = null;
      if (owned) {
        client._active.remove(token);
        client._schoolRequests.remove(token);
      }
    }
  }

  Future<Response<T>> _send<T>(RequestOptions request) async {
    final c = client;
    final action = Zone.current[_actionScope] as (int, int)?;
    final epoch = action?.$1 ?? c.sessionEpoch;
    final credentialRevision = c.credentialRevision;
    final principal = c.principal;
    final uri = request.uri;
    if (uri.origin != c.origin || uri.userInfo.isNotEmpty || uri.hasFragment) {
      throw const FormatException();
    }
    final auth = uri.path.startsWith('/api/v1/auth/tokens');
    final session = uri.path == '/api/v1/auth/session';
    final inChallenge =
        Zone.current[_inChallengeZone] == true ||
        request.extra[skipChallengeExtraKey] == true;
    // A passive history write may be forbidden independently of the course
    // read. Reject it locally at both headers and decode, retaining normal 401s.
    final bestEffortVisit =
        request.extra[bestEffortVisitExtraKey] == true &&
        request.method == 'POST' &&
        uri.path.endsWith('/visit');
    final localForbidden = bestEffortVisit || inChallenge && !session;
    // A school page can also issue account requests. Match whole path
    // segments so a sibling endpoint never inherits the exemption.
    final scoped =
        uri.path != '/api/v1/schools' &&
        request.extra[_accountUpload] != true &&
        !_accountPaths.any(
          (base) => uri.path == base || uri.path.startsWith('$base/'),
        );
    final schoolEpoch = action?.$2 ?? c.schoolEpoch;
    if (scoped) c._schoolRequests.add(request.cancelToken!);
    bool current() =>
        epoch == c.sessionEpoch && (!scoped || schoolEpoch == c.schoolEpoch);
    bool sameIdentity() =>
        principal == c.principal && credentialRevision == c.credentialRevision;
    void check() {
      c._check(epoch);
      if (!current()) throw StateError('Expired school');
      if (!auth && !sameIdentity()) {
        if (session && principal.isNotEmpty && principal == c.principal) {
          unawaited(c.onDenied());
        }
        throw StateError('Expired credentials');
      }
    }

    final key = (
      c.principal,
      scoped ? c.school : null,
      c.locale,
      uri.toString(),
    );
    final receipt = request.extra[NoStoreReceipt._key] as NoStoreReceipt?;
    if (receipt != null) {
      receipt._cacheControl = null;
      c._cache.remove(key);
    }
    final cacheable =
        receipt == null &&
        request.method == 'GET' &&
        request.responseType == ResponseType.json &&
        // The public startup response must not populate the session cache.
        uri.path != '/api/v1/system/capabilities' &&
        !uri.path.startsWith('/api/v1/admin/') &&
        !uri.path.startsWith('/api/v1/auth/');
    final initialReceiveOnError = request.receiveDataWhenStatusError;
    final baseHeaders = Map<String, Object?>.from(request.headers);
    var rotatedOnce = false;
    var challengedOnce = false;
    var refetched304 = false;
    final recovery = Zone.current[_inRecovery] == true;
    final validate = request.validateStatus;
    request.validateStatus = (status) =>
        status != 401 && status != 403 && validate(status);
    request.followRedirects = false;
    for (;;) {
      check();
      final token = c.access;
      final canRotate = !auth && !rotatedOnce && token != null;
      final generation = c.denialEpoch;
      final cacheEpoch = c.cacheEpoch;
      bool cacheCurrent() =>
          cacheEpoch == c.cacheEpoch &&
          key.$3 == c.locale &&
          request.cancelToken?.isCancelled != true;
      void expireCache() {
        if (current() &&
            sameIdentity() &&
            token == c.access &&
            generation == c.denialEpoch) {
          c._expireCache(cacheEpoch, request.cancelToken!);
        }
      }

      Future<void>? denial;
      Response<Object?>? refusal;
      void deny(int status) {
        if (!current() ||
            !sameIdentity() ||
            denial != null ||
            status == 403 && token != c.access) {
          return;
        }
        // Keep the rejected response readable while invalidating siblings.
        final pending = request.cancelToken!;
        c._previews.remove(pending);
        if ((status == 401 || session) && !auth ||
            uri.path == '/api/v1/auth/tokens/refresh') {
          c._active.remove(pending);
          denial = c.onDenied();
        } else {
          c.invalidateAuthorization();
          denial = !auth && c.principal.isNotEmpty
              ? c.onForbidden(uri.path, recovery)
              : Future.value();
        }
      }

      request.receiveDataWhenStatusError = initialReceiveOnError;
      _HeaderAdapter.listeners[request] = (body) {
        final status = body.statusCode;
        if (status != 401 && status != 403) return;
        // A malformed or interrupted error body must not erase the original
        // refusal or its actionable response headers.
        final headers = Headers.fromMap(body.headers);
        refusal = Response<Object?>(
          requestOptions: request,
          statusCode: status,
          headers: headers,
        );
        if (request.responseType == ResponseType.stream) {
          request.receiveDataWhenStatusError = false;
        }
        if (status == 401 && canRotate) {
          expireCache();
          return;
        }
        if (status == 403) {
          if (localForbidden) return;
          final challenge = headers['x-guard-challenge'];
          if (!inChallenge &&
              !challengedOnce &&
              c.onChallenge != null &&
              challenge?.length == 1 &&
              challenge!.single.trim().isNotEmpty) {
            expireCache();
            return;
          }
        }
        deny(status);
      };
      request.headers
        ..clear()
        ..addAll(baseHeaders);
      final extra = c.extraHeaders?.call();
      if (extra != null) {
        for (final h in extra.entries) {
          final lower = h.key.toLowerCase();
          if (h.value.isEmpty ||
              _reservedExtraHeaders.contains(lower) ||
              request.headers.keys.any((k) => k.toLowerCase() == lower)) {
            continue;
          }
          request.headers[h.key] = h.value;
        }
      }
      request.headers['Accept-Language'] = c.locale;
      if (token != null) {
        request.headers['Authorization'] = 'Bearer $token';
      } else {
        request.headers.remove('Authorization');
      }
      final entry = cacheable && !refetched304 && cacheCurrent()
          ? c._cache[key]
          : null;
      request.headers.remove('If-None-Match');
      if (entry != null) request.headers['If-None-Match'] = entry.tag;
      try {
        final response = await super.fetch<T>(request);
        check();
        if (generation != c.denialEpoch && !auth && !session) {
          throw StateError('Access changed');
        }
        if (receipt != null) {
          try {
            receipt._accept(response.headers);
          } on StateError {
            if (response.data case ResponseBody body) {
              await body.stream.listen(null).cancel();
            }
            rethrow;
          }
        }
        (request.extra[ResponseClock._key] as ResponseClock?)?._capture(
          response.headers,
        );
        final tag = response.headers.value('etag');
        if (cacheable && cacheCurrent()) {
          c._cache.remove(key);
          if (tag != null &&
              response.statusCode == 200 &&
              !_noReuse(response.headers)) {
            c._cache[key] = (tag: tag, data: response.data);
            if (c.cacheSize > 128) c._cache.remove(c._cache.keys.first);
          }
        }
        return response;
      } on DioException catch (cause, stack) {
        final e = cause.response == null && refusal != null
            ? cause.copyWith(
                response: refusal,
                type: DioExceptionType.badResponse,
              )
            : cause;
        Never reject() => Error.throwWithStackTrace(e, stack);
        if (denial != null) {
          await denial;
          if (!current()) reject();
        }
        check();
        final status = statusOf(e);
        if (status == 304 && entry != null) {
          final sameEntry = c._cache[key] == entry;
          if (sameEntry) c._cache.remove(key);
          if (generation != c.denialEpoch) throw StateError('Access changed');
          if (sameEntry && cacheCurrent() && !_noReuse(e.response!.headers)) {
            c._cache[key] = entry;
            return Response<T>(
              requestOptions: request,
              statusCode: 200,
              data: entry.data as T?,
              headers: e.response!.headers,
            );
          }
          // Even if a newer entry exists, retry once without a validator.
          refetched304 = true;
          continue;
        }
        if (status != 401 && status != 403) rethrow;
        if (!sameIdentity()) reject();
        if (status == 403) {
          if (localForbidden) reject();
          if (denial == null &&
              !challengedOnce &&
              !inChallenge &&
              c.onChallenge != null &&
              (e.response?.headers
                      .value('x-guard-challenge')
                      ?.trim()
                      .isNotEmpty ??
                  false)) {
            challengedOnce = true;
            var retry = false;
            try {
              retry = await c._resolveChallenge(e, epoch);
            } catch (_) {
              check();
            }
            check();
            if (retry && generation == c.denialEpoch) continue;
          }
          deny(403);
          await denial;
          if (current() &&
              !auth &&
              !session &&
              c.principal.isNotEmpty &&
              problemKey(e) == 'error.reading_required' &&
              !uri.path.startsWith('/api/v1/legal/')) {
            final slug = problemMeta(e)?.readingSlug;
            if (slug != null) c.onReadingRequired?.call(slug);
          }
          reject();
        }
        if (auth) reject();
        if (status == 401 && canRotate) {
          rotatedOnce = true;
          if (token != c.access && c.access != null) continue;
          try {
            final rotated = await c.refreshSession(epoch);
            check();
            if (rotated != null) continue;
          } catch (_) {
            // The original 401 is terminal once its single rotation fails.
            // A rejected refresh may already have ended the session.
            if (!current()) rethrow;
          }
        }
        deny(401);
        await denial;
        reject();
      }
    }
  }
}
