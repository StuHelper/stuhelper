import 'dart:async';
import 'dart:convert';
import 'dart:io' show Directory, File;
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';
import 'package:stuhelper_native/core/api_client.dart';
import 'package:stuhelper_native/core/class_day.dart';
import 'package:stuhelper_native/core/session_controller.dart';
import 'package:timezone/timezone.dart' as tz;

import 'fixture.dart';
import 'mobile_fixture.dart' show MobileFixture;
import 'transport.dart';

class _StartupVault extends MemoryVault {
  final entered = Completer<void>();
  final resume = Completer<void>();
  final writing = Completer<void>();
  final persist = Completer<void>();
  @override
  Future<String?> read() async {
    if (!entered.isCompleted) entered.complete();
    await resume.future;
    return value;
  }

  @override
  Future<void> write(String refresh) async {
    writing.complete();
    await persist.future;
    await super.write(refresh);
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    'first schedule response can contain past lessons without a next day',
    () async {
      final fixture = MobileFixture()..dayState = 'empty';
      final s = controller(Transport(fixture.handle));
      final day = await loadClassDay(s.api, 'east');
      expect(day.items, isEmpty);
      expect(day.todayItems, isNotEmpty);
      expect(tz.getLocation(day.timeZone).name, 'Asia/Shanghai');
    },
  );
  for (final first in ['startup', 'Dio', 'unconfirmed']) {
    test(
      'startup and Dio share one rotation and wait for persistence ($first first)',
      () async {
        final vault = _StartupVault()..value = 'refresh-old';
        final caps = Completer<ResponseBody>(), asked = Completer<void>();
        final rotated = Completer<void>(), release = Completer<void>();
        final refusal = Completer<void>(), verified = Completer<void>();
        var calls = 0;
        final s = controller(
          Transport((o) async {
            if (o.path.endsWith('/capabilities')) {
              asked.complete();
              return caps.future;
            }
            if (o.path.endsWith('/refresh')) {
              expect(++calls, 1);
              expect((o.data as Map)['refresh_token'], 'refresh-old');
              rotated.complete();
              await release.future;
              return response(tokens('new'));
            }
            if (o.path.endsWith('/session')) return response(principal());
            if (o.headers['Authorization'] == 'Bearer old') {
              return response({}, status: 401);
            }
            expect(o.headers['Authorization'], 'Bearer new');
            expect(vault.value, 'refresh-new');
            if (first == 'unconfirmed') await verified.future;
            return response([]);
          }),
          vault: vault,
        );
        s.http
          ..access = 'old'
          ..principal = first == 'unconfirmed' ? '' : 'one';
        s.cacheChanges.addListener(refusal.complete);
        final startup = s.start();
        await Future.wait([asked.future, vault.entered.future]);
        vault.resume.complete();
        void ready() =>
            caps.complete(response({'enabled': <String>[], 'version': '1'}));
        if (first != 'Dio') {
          ready();
          await rotated.future;
        }
        final pending = s.api.listSchools();
        // A read launched before the first identity check cannot carry its
        // result into the newly identified principal's cache.
        final accepted = first == 'unconfirmed'
            ? expectLater(pending, throwsStateError)
            : expectLater(pending, completion(isEmpty));
        await refusal.future;
        await rotated.future;
        release.complete();
        await vault.writing.future;
        expect(s.http.access, 'old');
        vault.persist.complete();
        if (first == 'unconfirmed') {
          await startup;
          verified.complete();
        }
        await accepted;
        if (first == 'Dio') ready();
        await startup;
        expect((calls, s.user?.id, s.http.access), (1, 'one', 'new'));
      },
    );
  }

  test(
    'rotatable 401 headers expire cache before body and fence late ETags',
    () async {
      final header = Completer<void>(), started = Completer<void>();
      final late = Completer<ResponseBody>();
      final body = StreamController<Uint8List>(onListen: header.complete);
      var count = 0;
      final s = controller(
        Transport((o) {
          if (o.path.endsWith('/refresh')) return response(tokens('new'));
          if (o.path.endsWith('/schools')) {
            if (++count == 1) return response([], tag: '"before"');
            started.complete();
            return late.future;
          }
          if (o.headers['Authorization'] == 'Bearer old') {
            return ResponseBody(
              body.stream,
              401,
              headers: {
                'content-type': ['application/json'],
              },
            );
          }
          return response({'items': <Object>[], 'next_cursor': ''});
        }),
        vault: MemoryVault()..value = 'refresh-old',
      );
      s.http.access = 'old';
      final epoch = s.sessionEpoch;
      await s.api.listSchools();
      final old = s.api.listSchools();
      await started.future;
      final retry = s.api.searchCatalog(q: 'query');
      await header.future;
      expect(
        (s.cacheEpoch, s.http.cacheSize, s.sessionEpoch, s.denialEpoch),
        (1, 0, epoch, 0),
      );
      late.complete(response([], tag: '"late"'));
      await old;
      expect(s.http.cacheSize, 0);
      body.add(utf8.encode('{}'));
      await body.close();
      await retry;
      expect(s.http.access, 'new');
    },
  );

  test(
    'late anonymous refusal cannot expire an identified principal',
    () async {
      for (final status in [401, 403]) {
        final started = Completer<void>(), late = Completer<ResponseBody>();
        final s = controller(
          Transport((o) {
            if (o.path.endsWith('/session')) return response(principal());
            started.complete();
            return late.future;
          }),
        );
        final pending = expectLater(s.api.listSchools(), throwsStateError);
        await started.future;
        s.http.access = 'current';
        await s.recheck();
        late.complete(response({}, status: status));
        await pending;
        expect(
          (
            s.user?.id,
            s.http.access,
            s.sessionEpoch,
            s.cacheEpoch,
            s.denialEpoch,
          ),
          ('one', 'current', 0, 0, 0),
        );
      }
    },
  );

  test(
    'late school responses cannot refill ETags or expire a new school',
    () async {
      for (final code in [200, 401, 403]) {
        final sent = Completer<void>(), late = Completer<ResponseBody>();
        final s = controller(
          Transport((o) {
            sent.complete();
            return late.future;
          }),
        );
        s.http
          ..access = 'active'
          ..changeSchool('east');
        final request = expectLater(
          s.api.listSchoolCourses(school: 'east'),
          throwsStateError,
        );
        await sent.future;
        s.http.changeSchool('west');
        late.complete(
          response({'items': <Object>[]}, status: code, tag: '"east"'),
        );
        await request;
        expect(s.http.access, 'active');
        expect(s.http.cacheSize, 0);
        expect(s.denialEpoch, 0);
      }
    },
  );
  const path = '/api/v1/admin/resources/versions/v/files/f/preview';
  test('private validators, LRU eviction, school + locale + principal, no-store and binary', () async {
    final seen = <String?>[];
    var cache = 'private';
    final s = controller(
      Transport((o) {
        expect(o.headers['Authorization'], 'Bearer access');
        expect(o.headers['Accept-Language'], isIn(['en-US', 'ar-EG']));
        expect(o.followRedirects, isFalse);
        if (o.uri.path == path) return ResponseBody.fromBytes([3, 4], 200);
        if (o.uri.path.endsWith('author-reveal')) {
          return response({
            'display_name': 'x',
            'user_id': 'x',
            'username': 'x',
          }, tag: 'sensitive');
        }
        final tag = o.headers['If-None-Match'] as String?;
        seen.add(tag);
        if (tag != null && cache == 'private') {
          return response(null, status: 304);
        }
        return response(
          {'items': <Object>[], 'next_cursor': ''},
          cache: cache,
          tag: '"v1"',
        );
      }),
    );
    final h = s.http
      ..access = 'access'
      ..principal = 'one'
      ..locale = 'en-US';
    Future<SearchPage> get([String q = 'test']) => s.api.searchCatalog(q: q);
    await get();
    expect((await get()).items, isEmpty);
    h.changeSchool('east');
    await get();
    h.principal = 'two';
    await get();
    h.locale = 'ar-EG';
    await get();
    expect(seen, [null, '"v1"', null, null, null]);
    cache = 'private, NO-STORE';
    await get();
    await get();
    expect(seen.last, isNull);
    cache = 'private';
    for (var i = 0; i < 128; i++) {
      await get('item-$i');
    }
    expect(h.cacheSize, 128);
    await get('item-0');
    expect(seen.last, '"v1"');
    await get('item-new');
    await get('item-1');
    expect(seen.last, isNull);
    await s.api.revealReviewAuthor(
      id: 'x',
      body: const ReasonInput(reason: 'audit'),
    );
    expect(await h.preview(path, 'application/pdf'), [3, 4]);
    for (final bad in [
      'https://invalid.example$path',
      '//invalid.example$path',
      '/api/v1/auth/session',
      '$path?x=1',
    ]) {
      await expectLater(h.preview(bad, 'image/png'), throwsFormatException);
    }
    await expectLater(h.preview(path, 'text/html'), throwsFormatException);
  });

  test('concurrent 401s rotate once, retry with new access and preserve valid refresh after business 403', () async {
    var refreshes = 0, checks = 0, forbidden = false, denied = false;
    final vault = MemoryVault();
    final s = controller(
      Transport((o) async {
        if (o.path.endsWith('/tokens')) return response(tokens('before'));
        if (o.path.endsWith('/refresh')) {
          refreshes++;
          await Future<void>.delayed(const Duration(milliseconds: 15));
          return response(tokens('new'));
        }
        if (o.path.endsWith('/session')) {
          checks++;
          return denied ? response({}, status: 403) : response(principal());
        }
        if (forbidden) return response({}, status: 403);
        if (o.headers['Authorization'] == 'Bearer before') {
          return response({}, status: 401);
        }
        expect(o.headers['Authorization'], 'Bearer new');
        return response([], tag: '"schools"');
      }),
      vault: vault,
    );
    await s.local('one', 'example');
    final before = s.denialEpoch, sensitive = s.sensitive.value;
    await Future.wait(List.generate(8, (_) => s.api.listSchools()));
    expect(refreshes, 1);
    expect(s.denialEpoch, before);
    expect(s.sensitive.value, sensitive);
    expect(s.http.cacheSize, 1);
    final epoch = s.sessionEpoch;
    forbidden = true;
    await expectLater(s.api.listSchools(), throwsA(isA<DioException>()));
    expect(s.http.cacheSize, 0);
    expect(s.denialEpoch, greaterThan(before));
    expect(checks, 2);
    expect(s.sessionEpoch, epoch);
    expect(vault.value, 'refresh-new');
    expect(s.user?.id, 'one');
    denied = true;
    await expectLater(s.recheck(), throwsA(isA<DioException>()));
    expect(s.user, isNull);
    expect(s.http.access, isNull);
    expect(vault.value, isNull);
    expect(s.sessionEpoch, greaterThan(epoch));
  });

  test(
    'a stale 401 during the first retry does not invalidate either response',
    () async {
      final firstRetry = Completer<void>(), secondRetry = Completer<void>();
      var initial = 0, refreshes = 0;
      final s = controller(
        Transport((o) async {
          if (o.path.endsWith('/refresh')) {
            refreshes++;
            return response(tokens('new'));
          }
          if (o.headers['Authorization'] == 'Bearer old') {
            if (++initial == 2) await firstRetry.future;
            return response({}, status: 401);
          }
          expect(o.headers['Authorization'], 'Bearer new');
          if (!firstRetry.isCompleted) {
            firstRetry.complete();
            await secondRetry.future;
          } else {
            secondRetry.complete();
          }
          return response([]);
        }),
        vault: MemoryVault()..value = 'refresh-old',
      );
      s.http.access = 'old';
      final results = await Future.wait([
        s.api.listSchools(),
        s.api.listSchools(),
      ]);
      expect(results, [isEmpty, isEmpty]);
      expect(initial, 2);
      expect(refreshes, 1);
    },
  );

  for (final (status, code) in [
    (429, 'rate_limited'),
    (403, 'consent_required'),
  ]) {
    test('retry preserves the $status problem code', () async {
      final s = controller(
        Transport((o) {
          if (o.path.endsWith('/refresh')) return response(tokens('new'));
          if (o.headers['Authorization'] == 'Bearer old') {
            return response({}, status: 401);
          }
          expect(o.headers['Authorization'], 'Bearer new');
          return response({'code': code}, status: status);
        }),
        vault: MemoryVault()..value = 'refresh-old',
      );
      s.http.access = 'old';
      await expectLater(
        s.api.listSchools(),
        throwsA(
          isA<DioException>().having(problemKey, 'problemKey', 'error.$code'),
        ),
      );
    });
  }

  test(
    'login supersedes a pending startup refresh and rotates its own 401 once',
    () async {
      final started = Completer<void>(), finish = Completer<void>();
      final rotating = Completer<void>(), release = Completer<void>();
      final vault = MemoryVault()..value = 'refresh-old';
      String? revoked;
      var rotations = 0;
      final s = controller(
        Transport((o) async {
          if (o.path.endsWith('/capabilities')) {
            return response({
              'enabled': ['auth.local'],
              'version': 'test',
            });
          }
          if (o.path.endsWith('/refresh')) {
            if ((o.data as Map)['refresh_token'] == 'refresh-new') {
              rotations++;
              if (!rotating.isCompleted) rotating.complete();
              await release.future;
              return response(tokens('rotated'));
            }
            started.complete();
            await finish.future;
            return response(tokens('stale'));
          }
          if (o.path.endsWith('/schools')) {
            if (o.headers['Authorization'] == 'Bearer new') {
              return response({}, status: 401);
            }
            expect(o.headers['Authorization'], 'Bearer rotated');
            return response([]);
          }
          if (o.path.endsWith('/revoke')) {
            revoked = (o.data as Map)['refresh_token'] as String;
            return response(null, status: 204);
          }
          if (o.path.endsWith('/tokens')) return response(tokens('new'));
          return response(principal());
        }),
        vault: vault,
      );
      // Hold cancellation delivery even after Dio cancels the startup request.
      s.http.createApiClient(
        (dio) => dio.interceptors.add(
          InterceptorsWrapper(
            onError: (error, handler) async {
              if (CancelToken.isCancel(error)) await finish.future;
              handler.next(error);
            },
          ),
        ),
      );
      final startup = s.start();
      await started.future;
      final epoch = s.sessionEpoch;
      await s.local('one', 'example');
      expect((s.http.access, vault.value), ('new', 'refresh-new'));
      final read = s.api.listSchools();
      await rotating.future.timeout(const Duration(seconds: 3));
      final active = s.http.refreshSession(epoch);
      finish.complete();
      await startup;
      expect(s.http.refreshSession(epoch), same(active));
      release.complete();
      expect(await read, isEmpty);
      expect(rotations, 1);
      expect(revoked, 'refresh-old');
      expect(s.sessionEpoch, epoch);
      expect(s.user?.id, 'one');
      expect(s.http.access, 'rotated');
      expect(vault.value, 'refresh-rotated');
    },
  );

  test('successful session recheck clears a stale login error', () async {
    final s = controller(Transport((o) => response(principal())));
    s.http.access = 'access';
    s.loginError.value = 'error.network';
    await s.recheck();
    expect(s.user?.id, 'one');
    expect(s.loginError.value, isNull);
  });

  test('logout cancels the old account and fences a late refresh', () async {
    final started = Completer<RequestOptions>(),
        late = Completer<ResponseBody>();
    String id = 'first';
    final vault = MemoryVault();
    final s = controller(
      Transport((o) async {
        if (o.path.endsWith('/tokens')) return response(tokens(id));
        if (o.path.endsWith('/session')) return response(principal(id: id));
        if (o.path.endsWith('/refresh')) {
          started.complete(o);
          return late.future;
        }
        if (o.path.endsWith('/revoke')) return response(null, status: 204);
        return response({}, status: 401);
      }),
      vault: vault,
    );
    await s.local('one', 'example');
    final request = expectLater(s.api.listSchools(), throwsA(anything));
    final options = await started.future;
    s.remember('courses', {'school': 'east'}, scoped: true);
    final sessionEpoch = s.sessionEpoch;
    s.unreadCount.value = 7;
    id = 'second';
    await s.local('two', 'example');
    expect(s.sessionEpoch, sessionEpoch + 1);
    expect(s.unreadCount.value, isNull);
    expect(s.pendingIntent, isNull);
    expect(options.cancelToken!.isCancelled, isTrue);
    late.complete(response(tokens('stale')));
    await request;
    expect(s.user?.id, 'second');
    expect(s.http.access, 'second');
    expect(vault.value, 'refresh-second');
    final out = s.logout();
    expect(s.user, isNull);
    expect(s.http.access, isNull);
    await out;
    expect(vault.value, isNull);
  });

  test('PKCE enforces exact callback, single use and S256, foreground rejects revoked tokens', () async {
    var exchanges = 0, revoked = false;
    final vault = MemoryVault(), browser = TestBrowser();
    final s = controller(
      Transport((o) {
        if (o.path.endsWith('/exchange')) {
          exchanges++;
          final verifier = (o.data as Map)['code_verifier'] as String;
          expect(verifier.length, 43);
          expect(
            base64Url
                .encode(sha256.convert(ascii.encode(verifier)).bytes)
                .replaceAll('=', ''),
            browser.opened.queryParameters['code_challenge'],
          );
          return response(tokens('pkce'));
        }
        if (revoked) return response({}, status: 401);
        if (o.path.endsWith('/session')) return response(principal());
        return response([], tag: '"cached"');
      }),
      vault: vault,
      browser: browser,
    );
    await s.beginOidc();
    final link = Uri.parse(defaultCallback).replace(
      queryParameters: {
        'code': 'synthetic',
        'state': browser.opened.queryParameters['state'],
      },
    );
    for (final invalid in [
      link.replace(host: 'other'),
      link.replace(path: '/other'),
      link.replace(fragment: 'x'),
      Uri.parse('$link&state=other'),
      link.replace(queryParameters: {'code': 'x', 'state': 'bad'}),
    ]) {
      await s.finishOidc(invalid);
    }
    expect(exchanges, 0);
    await s.finishOidc(link);
    await s.finishOidc(link);
    expect(exchanges, 1);
    await s.api.listSchools();
    expect(s.http.cacheSize, 1);
    for (final state in [AppLifecycleState.paused, AppLifecycleState.hidden]) {
      final file = File('${Directory.systemTemp.path}/${nonce()}');
      await file.writeAsString('test');
      s.files.track(file);
      final before = s.sensitive.value;
      s.didChangeAppLifecycleState(state);
      expect(s.sensitive.value, greaterThan(before));
      await s.cleanup;
      expect(await file.exists(), isFalse);
    }
    s.unreadCount.value = 4;
    s.remember('reviews', {'school': 'east'}, scoped: true);
    revoked = true;
    final changed = Completer<void>();
    s.navigation.addListener(() => changed.complete());
    s.didChangeAppLifecycleState(AppLifecycleState.resumed);
    await changed.future;
    expect(s.unreadCount.value, isNull);
    expect(s.pendingIntent, isNull);
    await Future<void>.delayed(Duration.zero);
    expect(s.user, isNull);
    expect(vault.value, isNull);
    expect(s.http.cacheSize, 0);
  });

  for (final purpose in [
    CreateUploadBodyPurpose.profileAvatar,
    CreateUploadBodyPurpose.feedbackAttachment,
  ]) {
    test(
      'account upload ${purpose.value} survives school resolution in every phase',
      () async {
        final calls = <String>[];
        late SessionController session;
        session = controller(
          Transport((o) {
            calls.add(o.method);
            expect(o.uri.queryParameters.containsKey('school'), isFalse);
            session.http.changeSchool(o.method == 'POST' ? 'east' : 'west');
            expect(o.cancelToken!.isCancelled, isFalse);
            final complete = o.method == 'PUT';
            return response(
              Upload(
                id: 'upload',
                declaredSize: 3,
                filename: 'avatar.png',
                uploadedBytes: complete ? 3 : 0,
                state: complete ? 'ready' : 'active',
                assetId: complete ? 'asset' : null,
              ),
            );
          }),
        );
        final result = await session.http.inSchool(
          0,
          () => session.http.upload(
            (size: 3, name: 'avatar.png', bytes: Stream.value(Uint8List(3))),
            purpose,
            schoolSlug: 'ignored',
          ),
        );
        expect(result, 'asset');
        expect(calls, ['POST', 'PUT']);
      },
    );
  }

  test(
    'account endpoints keep their exact path scope across school changes',
    () async {
      late SessionController s;
      s = controller(
        Transport((o) {
          s.http.changeSchool(s.http.school == 'east' ? 'west' : 'east');
          return response(null, status: 204);
        }),
      );
      final dio = s.http.createApiClient((dio) => dio);
      for (final path in [
        'oauth/authorize',
        'me/oauth-grants/app',
        'users/profile',
        'feedback/tickets',
        'me/review-drafts',
        'me/review-drafts/id/publish',
        'me/reviews/id',
        'me/review-votes',
        'me/resources',
        'me/groups',
      ]) {
        await s.http.inSchool(
          s.schoolEpoch,
          () => dio.get<void>('/api/v1/$path'),
        );
      }
      await expectLater(
        dio.get<void>('/api/v1/me/groups-extra'),
        throwsA(anything),
      );
    },
  );

  test('unread reads coalesce and cannot publish while backgrounded', () async {
    final pending = Completer<ResponseBody>();
    var reads = 0;
    final s = controller(
      Transport((o) {
        if (o.path.endsWith('/session')) return response(principal());
        reads++;
        return pending.future;
      }),
    );
    s.http.access = 'test';
    await s.recheck();
    s.capabilities = ['notifications'];
    final first = s.refreshUnread(), second = s.refreshUnread();
    expect(identical(first, second), isTrue);
    s.foreground.value = false;
    pending.complete(response(MobileFixture().count));
    await Future.wait([first, second]);
    expect(reads, 1);
    expect(s.unreadSummary.value, isNull);
    expect(s.unreadCount.value, isNull);
  });

  test(
    'sequential chunks preserve offsets across arbitrary source blocks',
    () async {
      const size = chunkBytes + 27;
      final parts = <int>[];
      var offset = 0;
      final s = controller(
        Transport((o) async {
          if (o.method == 'PATCH') {
            expect(o.headers['Upload-Offset'], offset);
            expect(o.contentType, 'application/octet-stream');
            final chunk = o.data as Uint8List;
            parts.add(chunk.length);
            await Future<void>.delayed(Duration.zero);
            offset += chunk.length;
          }
          return response(
            Upload(
              id: 'upload',
              declaredSize: size,
              filename: 'a.txt',
              uploadedBytes: offset,
              state: 'active',
              assetId: offset == size ? 'ready' : null,
            ),
          );
        }),
      );
      final result = await s.http.upload((
        size: size,
        name: 'a.txt',
        bytes: Stream.fromIterable([
          Uint8List(17),
          Uint8List(chunkBytes),
          Uint8List(10),
        ]),
      ), CreateUploadBodyPurpose.resourceFile);
      expect(result, 'ready');
      expect(parts, [chunkBytes, 27]);
    },
  );

  test(
    'a late 304 cannot retry or refill cache after authorization is lost',
    () async {
      final sent = Completer<void>(), release = Completer<void>();
      var calls = 0;
      final s = controller(
        Transport((o) async {
          if (++calls == 2) {
            expect(o.headers['If-None-Match'], '"old"');
            sent.complete();
            await release.future;
            return response(null, status: 304);
          }
          return response(
            const SearchPage(items: [], nextCursor: ''),
            tag: '"old"',
          );
        }),
      );
      await s.api.searchCatalog(q: 'target');
      final pending = s.api.searchCatalog(q: 'target');
      await sent.future;
      s.http.invalidateAuthorization();
      release.complete();
      await expectLater(pending, throwsStateError);
      expect(calls, 2);
      expect(s.http.cacheSize, 0);
    },
  );

  for (final cause in ['memory pressure', 'LRU eviction', 'replacement']) {
    test(
      'in-flight 304 refetches once without a validator after $cause',
      () async {
        final sent = Completer<void>(), release = Completer<void>();
        final validators = <String?>[];
        final s = controller(
          Transport((o) async {
            if (o.queryParameters['q'] != 'target') {
              return response(
                const SearchPage(items: [], nextCursor: ''),
                tag: '"other"',
              );
            }
            validators.add(o.headers['If-None-Match'] as String?);
            if (validators.length == 2) {
              sent.complete();
              await release.future;
              return response(null, status: 304);
            }
            final version = validators.length;
            return response(
              SearchPage(items: const [], nextCursor: 'v$version'),
              tag: '"v$version"',
            );
          }),
        );
        Future<SearchPage> read() => s.api.searchCatalog(q: 'target');
        await read();
        final pending = read();
        await sent.future;
        switch (cause) {
          case 'memory pressure':
            s.didHaveMemoryPressure();
          case 'LRU eviction':
            for (var i = 0; i < 128; i++) {
              await s.api.searchCatalog(q: 'other-$i');
            }
          case 'replacement':
            await read();
        }
        release.complete();
        expect(
          (await pending).nextCursor,
          cause == 'replacement' ? 'v4' : 'v3',
        );
        expect(validators, [
          null,
          '"v1"',
          if (cause == 'replacement') '"v1"',
          null,
        ]);
      },
    );
  }

  test('304 with Cache-Control: no-store evicts cache and refetches without stale data', () async {
    var calls = 0;
    const emptyFacets = {
      'departments': <Object>[],
      'campuses': <Object>[],
      'categories': <Object>[],
      'natures': <Object>[],
    };
    final s = controller(
      Transport((o) async {
        calls++;
        if (calls == 1) {
          return response({
            'items': <Object>[],
            'facets': emptyFacets,
            'total': 0,
            'next_cursor': 'old-cursor',
          }, tag: '"v1"');
        }
        if (calls == 2) {
          expect(o.headers['If-None-Match'], '"v1"');
          return response(null, status: 304, cache: 'no-store');
        }
        expect(o.headers['If-None-Match'], isNull);
        return response({
          'items': <Object>[],
          'facets': emptyFacets,
          'total': 0,
          'next_cursor': 'fresh-cursor',
        }, cache: 'no-store');
      }),
    );
    final first = await s.api.listSchoolCourses(school: 'east');
    expect(first.nextCursor, 'old-cursor');
    expect(s.http.cacheSize, 1);

    final second = await s.api.listSchoolCourses(school: 'east');
    expect(second.nextCursor, 'fresh-cursor');
    expect(calls, 3);
    expect(s.http.cacheSize, 0);
  });
}
