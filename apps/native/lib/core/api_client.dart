import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';

import '../api/binary.gen.dart';
import '../api/generated/api.dart';
import '../platform/file_bridge.dart';

const chunkBytes = 4 * 1024 * 1024;
const previewLimit = 50 * 1024 * 1024;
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

typedef _Scope = (String, String, String, String);
typedef _Entry = ({String tag, Object? data});

class StuHelperApiClient {
  StuHelperApiClient({
    required this.origin,
    required this.refresh,
    required this.onDenied,
    required this.onForbidden,
    required this.onSensitiveClear,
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
  final void Function() onSensitiveClear;
  late final _dio = _SessionDio(this);
  late final api = ApiClient(_dio);
  String principal = '', school = '', locale = 'zh-CN';
  String? access;
  int sessionEpoch = 0, denialEpoch = 0;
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
  final _cache = <_Scope, _Entry>{};
  int get cacheSize => _cache.length;

  void clear({bool denied = false}) {
    sessionEpoch++;
    if (denied) denialEpoch++;
    access = null;
    principal = '';
    _cancelAll();
    _cache.clear();
    _refreshing = null;
    _confirming = null;
    onSensitiveClear();
  }

  void dispose() {
    _cancelAll();
    _dio.close(force: true);
  }

  void _denyResponse() {
    _cache.clear();
    denialEpoch++;
    onSensitiveClear();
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
    void Function(int)? progress,
  }) async {
    final epoch = sessionEpoch;
    var upload = await api.createUpload(
      school: school,
      idempotencyKey: nonce(),
      body: CreateUploadBody(
        declaredSize: file.size,
        filename: file.name,
        purpose: purpose,
      ),
    );
    _check(epoch);
    if (upload.assetId != null) return upload.assetId!;
    var skip = upload.uploadedBytes;
    final buffer = BytesBuilder(copy: false);
    await for (final part in file.bytes) {
      _check(epoch);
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
          _check(epoch);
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

  static bool matches(BinaryEndpoint endpoint, Uri uri) {
    final parts = uri.pathSegments,
        expected = Uri.parse(endpoint.template).pathSegments;
    if (parts.length != expected.length) return false;
    for (var i = 0; i < parts.length; i++) {
      if (expected[i].startsWith('{')
          ? !RegExp(r'^[\w-]+$').hasMatch(parts[i])
          : expected[i] != parts[i]) {
        return false;
      }
    }
    return true;
  }

  Future<Stream<Uint8List>> _binary(
    String path, {
    required bool download,
  }) async {
    final uri = Uri.parse(path);
    final endpoint = BinaryEndpoint.values
        .where((e) => e.method == 'GET' && matches(e, uri))
        .firstOrNull;
    if (uri.hasScheme ||
        uri.hasAuthority ||
        uri.hasFragment ||
        !path.startsWith('/') ||
        endpoint == null ||
        download !=
            (endpoint == BinaryEndpoint.downloadResourceFile ||
                endpoint == BinaryEndpoint.downloadResourcePackage ||
                endpoint == BinaryEndpoint.exportMyScheduleIcs) ||
        uri.hasQuery &&
            (!download ||
                uri.queryParametersAll.length != 1 ||
                uri.queryParametersAll['ticket']?.length != 1)) {
      throw const FormatException();
    }
    final epoch = sessionEpoch, previewGeneration = _previewGeneration;
    Stream<Uint8List> read() async* {
      _check(epoch);
      final token = CancelToken();
      if (!download) {
        if (previewGeneration != _previewGeneration) {
          throw StateError('Expired preview');
        }
        _previews.add(token);
      }
      _active.add(token);
      try {
        final res = await _dio.get<ResponseBody>(
          path,
          cancelToken: token,
          options: Options(responseType: ResponseType.stream),
        );
        final body = res.data!;
        if (!download &&
            (int.tryParse(res.headers.value('content-length') ?? '') ?? 0) >
                previewLimit) {
          await body.stream.listen(null).cancel();
          throw const FormatException();
        }
        final generation = denialEpoch;
        var total = 0;
        await for (final bytes in body.stream) {
          _check(epoch);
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
    final key = (c.principal, c.school, c.locale, uri.toString());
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
    var canRotate = false;
    request.validateStatus = (status) {
      if (epoch == c.sessionEpoch &&
          (status == 403 || (status == 401 && !canRotate))) {
        c._denyResponse();
        if (request.responseType == ResponseType.stream) {
          request.receiveDataWhenStatusError = false;
        }
      }
      return validate(status);
    };
    request.followRedirects = false;
    request.headers['Accept-Language'] = c.locale;
    for (var attempt = 0; ; attempt++) {
      c._check(epoch);
      final token = c.access;
      canRotate = !auth && attempt == 0 && token != null;
      request.receiveDataWhenStatusError = initialReceiveOnError;
      final generation = c.denialEpoch;
      if (token != null) request.headers['Authorization'] = 'Bearer $token';
      final entry = cacheable ? c._cache[key] : null;
      request.headers.remove('If-None-Match');
      if (entry != null) request.headers['If-None-Match'] = entry.tag;
      try {
        final response = await super.fetch<T>(request);
        c._check(epoch);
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
        c._check(epoch);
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
        if (auth) rethrow;
        if (status == 403 && !session) {
          if (c.principal.isNotEmpty) {
            await (c._confirming ??= c.onForbidden().whenComplete(() {
              if (epoch == c.sessionEpoch) c._confirming = null;
            }));
          }
          rethrow;
        }
        if (status == 401 && canRotate) {
          if (token != c.access && c.access != null) continue;
          try {
            final rotated = await (c._refreshing ??= c._rotate(epoch));
            c._check(epoch);
            if (rotated != null) continue;
          } on DioException catch (refreshError) {
            if (!const {401, 403}.contains(statusOf(refreshError))) rethrow;
          }
        }
        if (epoch == c.sessionEpoch) await c.onDenied();
        rethrow;
      }
    }
  }
}
