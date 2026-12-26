import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';

import '../api/binary.gen.dart';
import '../api/generated/api.dart';
import '../platform/file_bridge.dart';
import 'extensions.dart';

const chunkBytes = 4 * 1024 * 1024;
const previewLimit = 50 * 1024 * 1024;
const skipChallengeExtraKey = '_skipChallenge';
const _inChallengeZone = #_inChallengeZone;
const _reservedExtraHeaders = {
  'authorization',
  'accept-language',
  'if-none-match',
  'cookie',
  'x-csrf-token',
};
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
  if (error is DioException) {
    final data = error.response?.data;
    if (data is Map && data['code'] is String) return 'error.${data['code']}';
  }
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

class StuHelperApiClient {
  StuHelperApiClient({
    required this.origin,
    required this.refresh,
    required this.onDenied,
    required this.onForbidden,
    required this.onSensitiveClear,
    this.onAuthorizationLost,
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
    if (adapter != null) _dio.httpClientAdapter = adapter;
  }

  final String origin;
  final Future<String?> Function(int epoch) refresh;
  final Future<void> Function() onDenied;
  final Future<void> Function() onForbidden;
  final void Function(String slug)? onReadingRequired;
  final void Function() onSensitiveClear;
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
  String? access;
  int sessionEpoch = 0, schoolEpoch = 0, denialEpoch = 0;

  void changeSchool(String next) {
    if (school == next) return;
    schoolEpoch++;
    _school = next;
    _cache.removeWhere((key, _) => key.$2 != null);
    closePreviews();
    onSensitiveClear();
  }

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
  }

  Future<String?>? _refreshing;
  Future<void>? _confirming;
  Future<bool>? _activeChallenge;
  String? _activeChallengeMode;
  final _cache = <_Scope, _Entry>{};
  int get cacheSize => _cache.length;

  void clear({bool denied = false}) {
    sessionEpoch++;
    if (denied) denialEpoch++;
    access = null;
    principal = '';
    _school = '';
    _cancelAll();
    _cache.clear();
    _refreshing = null;
    _confirming = null;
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

  void _denyResponse() {
    _cache.clear();
    denialEpoch++;
    onAuthorizationLost?.call();
    onSensitiveClear();
    onSessionCleared?.call();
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

  Future<String?> _rotate(int epoch) async {
    try {
      final token = await refresh(epoch);
      _check(epoch);
      return access = token;
    } finally {
      if (epoch == sessionEpoch) _refreshing = null;
    }
  }

  void _check(int epoch) {
    if (epoch != sessionEpoch) throw StateError('Expired session');
  }

  Future<String> upload(
    PickedFile file,
    CreateUploadBodyPurpose purpose, {
    String? schoolSlug,
    void Function(int)? progress,
  }) async {
    final epoch = sessionEpoch, schoolVersion = schoolEpoch;
    void checkUpload() {
      _check(epoch);
      if (schoolVersion != schoolEpoch) throw StateError('Expired upload');
    }

    var upload = await api.createUpload(
      school: schoolSlug ?? (school.isEmpty ? null : school),
      idempotencyKey: nonce(),
      body: CreateUploadBody(
        declaredSize: file.size,
        filename: file.name,
        purpose: purpose,
      ),
    );
    checkUpload();
    if (upload.assetId != null) return upload.assetId!;
    var skip = upload.uploadedBytes;
    final buffer = BytesBuilder(copy: false);
    await for (final part in file.bytes) {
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
            data: buffer.takeBytes(),
            options: Options(
              method: endpoint.method,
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
    if (upload.uploadedBytes != file.size || upload.assetId == null) {
      throw const FormatException();
    }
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

  Future<Stream<Uint8List>> _binary(
    String path, {
    required bool download,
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
    final bool? endpointDownload = coreEndpoint != null
        ? (coreEndpoint == BinaryEndpoint.downloadResourceFile ||
              coreEndpoint == BinaryEndpoint.downloadResourcePackage ||
              coreEndpoint == BinaryEndpoint.downloadAdminFeedbackAttachment ||
              coreEndpoint == BinaryEndpoint.exportMyScheduleIcs)
        : extEndpoint?.download;
    if (endpointDownload == null ||
        download != endpointDownload ||
        uri.hasQuery &&
            (!download ||
                uri.queryParametersAll.length != 1 ||
                uri.queryParametersAll['ticket']?.length != 1)) {
      throw const FormatException();
    }
    final epoch = sessionEpoch,
        previewGeneration = _previewGeneration,
        schoolVersion = schoolEpoch;
    void checkStream() {
      _check(epoch);
      if (schoolEpoch != schoolVersion) throw StateError('Expired school');
    }

    Stream<Uint8List> read() async* {
      checkStream();
      final token = CancelToken();
      if (!download) {
        if (previewGeneration != _previewGeneration) {
          throw StateError('Expired preview');
        }
        _previews.add(token);
      }
      _active.add(token);
      try {
        final generation = denialEpoch;
        final singleFile = coreEndpoint == BinaryEndpoint.downloadResourceFile;
        var res = await _dio.get<ResponseBody>(
          path,
          cancelToken: token,
          options: Options(
            responseType: ResponseType.stream,
            validateStatus: (status) =>
                status == 200 || singleFile && status == 307,
          ),
        );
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
          final storage = DioForNative(
            BaseOptions(
              followRedirects: false,
              connectTimeout: _dio.options.connectTimeout,
              receiveTimeout: _dio.options.receiveTimeout,
            ),
          )..httpClientAdapter = _dio.httpClientAdapter;
          res = await storage.getUri<ResponseBody>(
            location,
            cancelToken: token,
            options: Options(
              responseType: ResponseType.stream,
              validateStatus: (status) => status == 200,
            ),
          );
        }
        final body = res.data!;
        if (!download &&
            (int.tryParse(res.headers.value('content-length') ?? '') ?? 0) >
                previewLimit) {
          await body.stream.listen(null).cancel();
          throw const FormatException();
        }
        var total = 0;
        await for (final bytes in body.stream) {
          checkStream();
          total += bytes.length;
          if (generation != denialEpoch ||
              (!download && total > previewLimit)) {
            throw const FormatException();
          }
          yield bytes;
        }
      } finally {
        _previews.remove(token);
        _active.remove(token);
        token.cancel();
      }
    }

    return read();
  }

  Future<Uint8List> preview(String path, String mime) async {
    if (!isPreviewableMime(mime)) throw const FormatException();
    final bytes = BytesBuilder(copy: false);
    await for (final chunk in await _binary(path, download: false)) {
      bytes.add(chunk);
    }
    return bytes.takeBytes();
  }

  Future<void> download(String path, String mime, TemporaryFiles files) async {
    if (!TemporaryFiles.formats.containsKey(mime)) {
      throw const FormatException();
    }
    final stream = await _binary(path, download: true);
    await files.open(stream, mime);
  }

  Future<Map<String, dynamic>> uploadBinary(
    String path,
    Uint8List bytes,
    String contentType, {
    String? idempotencyKey,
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
      if (owned) client._active.remove(token);
    }
  }

  Future<Response<T>> _send<T>(RequestOptions request) async {
    final c = client;
    final epoch = c.sessionEpoch;
    final uri = request.uri;
    if (uri.origin != c.origin || uri.userInfo.isNotEmpty || uri.hasFragment) {
      throw const FormatException();
    }
    final auth = uri.path.startsWith('/api/v1/auth/tokens');
    final session = uri.path == '/api/v1/auth/session';
    final inChallenge =
        Zone.current[_inChallengeZone] == true ||
        request.extra[skipChallengeExtraKey] == true;
    final scoped =
        !auth &&
        !session &&
        uri.path != '/api/v1/schools' &&
        uri.path != '/api/v1/profile/me' &&
        !uri.path.startsWith('/api/v1/system/') &&
        !uri.path.startsWith('/api/v1/legal/') &&
        !uri.path.startsWith('/api/v1/notifications');
    final schoolEpoch = c.schoolEpoch;
    bool current() =>
        epoch == c.sessionEpoch && (!scoped || schoolEpoch == c.schoolEpoch);
    void check() {
      c._check(epoch);
      if (!current()) throw StateError('Expired school');
    }

    final key = (
      c.principal,
      scoped ? c.school : null,
      c.locale,
      uri.toString(),
    );
    final cacheable =
        request.method == 'GET' &&
        request.responseType == ResponseType.json &&
        // The public startup response must not populate the session cache.
        uri.path != '/api/v1/system/capabilities' &&
        !uri.path.startsWith('/api/v1/admin/') &&
        !uri.path.startsWith('/api/v1/auth/');
    // validateStatus runs as soon as headers arrive, before JSON decoding.
    final validate = request.validateStatus;
    final initialReceiveOnError = request.receiveDataWhenStatusError;
    final baseHeaders = Map<String, Object?>.from(request.headers);
    var canRotate = false;
    var rotatedOnce = false;
    var challengedOnce = false;
    var deniedInValidate = false;
    request.validateStatus = (status) {
      final immediate403 =
          status == 403 && (!inChallenge || session) && c.onChallenge == null;
      if (current() && (immediate403 || (status == 401 && !canRotate))) {
        deniedInValidate = true;
        c._denyResponse();
        if (request.responseType == ResponseType.stream) {
          request.receiveDataWhenStatusError = false;
        }
      } else if (status == 403 && request.responseType == ResponseType.stream) {
        request.receiveDataWhenStatusError = false;
      }
      return validate(status);
    };
    request.followRedirects = false;
    for (;;) {
      check();
      final token = c.access;
      canRotate = !auth && !rotatedOnce && token != null;
      deniedInValidate = false;
      request.receiveDataWhenStatusError = initialReceiveOnError;
      final generation = c.denialEpoch;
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
      final entry = cacheable ? c._cache[key] : null;
      request.headers.remove('If-None-Match');
      if (entry != null) request.headers['If-None-Match'] = entry.tag;
      try {
        final response = await super.fetch<T>(request);
        check();
        if (generation != c.denialEpoch && !auth && !session) {
          throw StateError('Access changed');
        }
        final tag = response.headers.value('etag');
        if (cacheable) {
          c._cache.remove(key);
          final policy =
              response.headers['cache-control']?.join(',').toLowerCase() ?? '';
          if (tag != null &&
              response.statusCode == 200 &&
              !policy.contains('no-store')) {
            c._cache[key] = (tag: tag, data: response.data);
            if (c.cacheSize > 128) c._cache.remove(c._cache.keys.first);
          }
        }
        return response;
      } on DioException catch (e) {
        check();
        final status = statusOf(e);
        if (status == 304 &&
            entry != null &&
            c._cache[key] == entry &&
            generation == c.denialEpoch) {
          c._cache.remove(key);
          if (!(e.response!.headers['cache-control']
                  ?.join(',')
                  .toLowerCase()
                  .contains('no-store') ??
              false)) {
            c._cache[key] = entry;
          }
          return Response<T>(
            requestOptions: request,
            statusCode: 200,
            data: entry.data as T?,
            headers: e.response!.headers,
          );
        }
        if (status != 401 && status != 403) rethrow;
        final hasChallenge =
            status == 403 &&
            (e.response?.headers.value('x-guard-challenge')?.isNotEmpty ??
                false);
        if (hasChallenge &&
            c.onChallenge != null &&
            !challengedOnce &&
            !inChallenge) {
          challengedOnce = true;
          var retry = false;
          try {
            retry = await c._resolveChallenge(e, epoch);
          } catch (_) {
            check();
            retry = false;
          }
          check();
          if (retry) continue;
        }
        if (inChallenge && status == 403 && !session) rethrow;
        if (status == 403 && !deniedInValidate && epoch == c.sessionEpoch) {
          c._denyResponse();
        }
        if (auth) rethrow;
        if (status == 403 && !session) {
          if (c.principal.isNotEmpty) {
            await (c._confirming ??= c.onForbidden().whenComplete(() {
              if (epoch == c.sessionEpoch) c._confirming = null;
            }));
            if (epoch == c.sessionEpoch &&
                problemKey(e) == 'error.reading_required' &&
                !uri.path.startsWith('/api/v1/legal/')) {
              final slug = problemMeta(e)?.readingSlug;
              if (slug != null) c.onReadingRequired?.call(slug);
            }
          }
          rethrow;
        }
        if (status == 401 && canRotate) {
          rotatedOnce = true;
          if (token != c.access && c.access != null) continue;
          try {
            final rotated = await (c._refreshing ??= c._rotate(epoch));
            check();
            if (rotated != null) continue;
          } on DioException catch (refreshError) {
            if (!const {401, 403}.contains(statusOf(refreshError))) rethrow;
          }
        }
        if (current()) await c.onDenied();
        rethrow;
      }
    }
  }
}
