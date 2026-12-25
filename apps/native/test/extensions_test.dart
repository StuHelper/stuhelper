import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/community/posts.dart' as community;
import 'package:stuhelper_native/features/resources/resources.dart'
    as resources_feature;
import 'package:stuhelper_native/main.dart';

import 'fixture.dart';
import 'transport.dart';

class _StreamBrowser extends TestBrowser {
  final _links = StreamController<Uri>.broadcast();
  @override
  Stream<Uri> get links => _links.stream;

  void emit(Uri uri) => _links.add(uri);

  Future<void> close() => _links.close();
}

class _ExtApiClient {
  _ExtApiClient(this._dio);
  final Dio _dio;

  Future<Map<String, dynamic>> fetchCustom() async {
    final res = await _dio.get<Map<String, dynamic>>('/api/v1/ext/custom');
    return res.data!;
  }
}

void _mobile(WidgetTester tester) {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = const Size(375, 812);
  tester.platformDispatcher.textScaleFactorTestValue = 1.5;
  addTearDown(() {
    tester.view.resetDevicePixelRatio();
    tester.view.resetPhysicalSize();
    tester.platformDispatcher.clearTextScaleFactorTestValue();
  });
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('empty extensions preserve default transport, l10n and strict binary validation', () async {
    final s = controller(Transport((_) => response([])));
    expect(problemMeta(Exception('plain')), isNull);
    expect(
      problemMeta(
        DioException(
          requestOptions: RequestOptions(path: '/api/v1/test'),
          response: Response<Object?>(
            requestOptions: RequestOptions(path: '/api/v1/test'),
            statusCode: 403,
          ),
        ),
      ),
      isNull,
    );
    await expectLater(
      s.http.uploadBinary(
        '/api/v1/ext/upload',
        Uint8List.fromList([1, 2, 3]),
        'image/png',
      ),
      throwsFormatException,
    );
    const delegate = StuHelperLocalizationsDelegate();
    final loaded = await delegate.load(const Locale('en', 'US'));
    expect(loaded, same(dictionaries[const Locale('en', 'US')]));
  });

  test(
    'createApiClient, extraHeaders, single-flight challenge, mode serialization, binary endpoints, problemMeta and deep links',
    () async {
      final browser = _StreamBrowser();
      addTearDown(browser.close);
      final vault = MemoryVault();
      var activePass = '';
      var challengeCalls = 0;
      var clearedCount = 0;
      var cancelChallenge = false;
      final seenModes = <String>[];
      final seenHeaders = <Map<String, Object?>>[];
      final deepLinks = <Uri>[];
      Uint8List? uploadedBytes;
      String? uploadedType;
      String? uploadedKey;

      final adapter = Transport((o) async {
        seenHeaders.add(Map<String, Object?>.from(o.headers));
        if (o.path.endsWith('/capabilities')) {
          return response({'enabled': ['ext.sample'], 'version': 'test'});
        }
        if (o.path.endsWith('/tokens')) return response(tokens('access-1'));
        if (o.path.endsWith('/refresh')) return response(tokens('access-2'));
        if (o.path.endsWith('/session')) return response(principal());
        if (o.path == '/api/v1/ext/items/img-1/preview') {
          return ResponseBody.fromBytes([0x89, 0x50, 0x4e, 0x47], 200);
        }
        if (o.path == '/api/v1/ext/items/upload') {
          uploadedBytes = o.data as Uint8List;
          uploadedType = o.contentType;
          uploadedKey = o.headers['Idempotency-Key'] as String?;
          return response({'asset_id': 'ext-asset-1'});
        }
        if (o.path == '/api/v1/ext/public-op') {
          if (o.headers['X-Ext-Pass'] != 'pub-pass') {
            return ResponseBody.fromString(
              '{"code":"challenge_required"}',
              403,
              headers: {
                Headers.contentTypeHeader: ['application/json'],
                'x-guard-challenge': ['required; mode=public'],
              },
            );
          }
          return response({'ok': true});
        }
        if (o.path == '/api/v1/ext/custom') {
          if (o.headers['X-Ext-Pass'] != 'mem-pass') {
            return ResponseBody.fromString(
              '{"code":"challenge_required"}',
              403,
              headers: {
                Headers.contentTypeHeader: ['application/json'],
                'x-guard-challenge': ['required; mode=member'],
                'x-eligibility-missing': ['step_a, step_b'],
                'x-entitlement-feature': ['unlock_item'],
                'x-reading-slug': ['guide-doc'],
              },
            );
          }
          return response({'value': 42}, tag: '"ext-v1"');
        }
        if (o.path == '/api/v1/ext/forbidden') {
          return ResponseBody.fromString(
            '{"code":"eligibility_required"}',
            403,
            headers: {
              Headers.contentTypeHeader: ['application/json'],
              'x-eligibility-missing': ['step_a, step_b'],
              'x-entitlement-feature': ['unlock_item'],
              'x-reading-slug': ['guide-doc'],
            },
          );
        }
        return response([]);
      });

      final ext = StuHelperNativeExtension(
        id: 'ext-sample',
        binaryEndpoints: const [
          NativeBinaryEndpointSpec(
            method: 'GET',
            template: '/api/v1/ext/items/{id}/preview',
          ),
          NativeBinaryEndpointSpec(
            method: 'POST',
            template: '/api/v1/ext/items/upload',
          ),
        ],
        extraHeaders: () => {
          if (activePass.isNotEmpty) 'X-Ext-Pass': activePass,
          'X-Ext-Client': 'native',
          'Authorization': 'Bearer spoofed',
          'Accept-Language': 'fr-FR',
        },
        onChallenge: (error, dio) async {
          challengeCalls++;
          final hdr = error.response?.headers.value('x-guard-challenge') ?? '';
          final mode = hdr.contains('mode=public') ? 'public' : 'member';
          seenModes.add(mode);
          await Future<void>.delayed(const Duration(milliseconds: 10));
          if (cancelChallenge) return false;
          activePass = mode == 'public' ? 'pub-pass' : 'mem-pass';
          return true;
        },
        onSessionCleared: () {
          clearedCount++;
          activePass = '';
        },
        onDeepLink: (uri, session) async {
          deepLinks.add(uri);
          return uri.host == 'ext';
        },
      );

      final container = ProviderContainer(
        overrides: [
          extensionsProvider.overrideWithValue([ext]),
          sessionProvider.overrideWith(
            () => SessionController(
              vault: vault,
              browser: browser,
              receiver: browser,
              adapter: adapter,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);

      final s = container.read(sessionProvider.notifier);
      await s.start();
      await s.local('demo', 'secret');
      final extApi = s.http.createApiClient(_ExtApiClient.new);

      // Single-flight challenge coalesces concurrent member requests without bumping denialEpoch.
      final beforeDenial = s.denialEpoch;
      final results = await Future.wait([
        extApi.fetchCustom(),
        extApi.fetchCustom(),
      ]);
      expect(results, [
        {'value': 42},
        {'value': 42},
      ]);
      expect(challengeCalls, 1);
      expect(s.denialEpoch, beforeDenial);
      expect(s.http.cacheSize, 1);
      // Built-in headers were never overwritten by extraHeaders.
      expect(seenHeaders.last['Authorization'], 'Bearer access-1');
      expect(seenHeaders.last['Accept-Language'], 'zh-CN');
      expect(seenHeaders.last['X-Ext-Client'], 'native');
      expect(seenHeaders.last['X-Ext-Pass'], 'mem-pass');

      // Public and member challenges serialize cleanly without coalescing across modes.
      activePass = '';
      seenModes.clear();
      await Future.wait([
        s.http.createApiClient((d) => d.get<Object?>('/api/v1/ext/public-op')),
        extApi.fetchCustom(),
      ]);
      expect(seenModes, unorderedEquals(['public', 'member']));

      // Extra binary GET preview and POST uploadBinary enforce strict whitelist.
      final previewBytes = await s.http.preview(
        '/api/v1/ext/items/img-1/preview',
        'image/png',
      );
      expect(previewBytes, [0x89, 0x50, 0x4e, 0x47]);
      final raw = Uint8List.fromList([10, 20, 30, 40]);
      final uploaded = await s.http.uploadBinary(
        '/api/v1/ext/items/upload',
        raw,
        'image/jpeg',
        idempotencyKey: 'idem-1',
      );
      expect(uploaded, {'asset_id': 'ext-asset-1'});
      expect(uploadedBytes, raw);
      expect(uploadedType, 'image/jpeg');
      expect(uploadedKey, 'idem-1');
      for (final badPath in [
        '/api/v1/ext/items/other',
        '/api/v1/ext/items/upload?x=1',
        '/api/v1/ext/items/../upload',
        'https://evil.example/api/v1/ext/items/upload',
        '/api/v1/ext/items/img-1/preview',
      ]) {
        await expectLater(
          s.http.uploadBinary(badPath, raw, 'image/jpeg'),
          throwsFormatException,
        );
      }

      // Non-challenge 403 preserves problemMeta and fires onSessionCleared.
      final clearedBefore403 = clearedCount;
      DioException? captured;
      try {
        await s.http.createApiClient(
          (d) => d.get<Object?>('/api/v1/ext/forbidden'),
        );
      } on DioException catch (e) {
        captured = e;
      }
      expect(captured, isNotNull);
      final meta = problemMeta(captured);
      expect(meta, isNotNull);
      expect(meta!.eligibilityMissing, ['step_a', 'step_b']);
      expect(meta.entitlementFeature, 'unlock_item');
      expect(meta.readingSlug, 'guide-doc');
      expect(clearedCount, greaterThan(clearedBefore403));

      // Cancelled challenge triggers terminal 403 denial and clears pass state.
      cancelChallenge = true;
      final beforeCancelDenial = s.denialEpoch;
      await expectLater(extApi.fetchCustom(), throwsA(isA<DioException>()));
      expect(s.denialEpoch, greaterThan(beforeCancelDenial));

      // Deep links: OIDC callback is never forwarded to extensions; non-OIDC links are dispatched.
      browser.emit(Uri.parse('$defaultCallback?code=secret&state=bad'));
      browser.emit(Uri.parse('org.stuhelper.app://ext/action?code=99'));
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(deepLinks, [Uri.parse('org.stuhelper.app://ext/action?code=99')]);

      // Background lifecycle invokes onSessionCleared.
      final beforePause = clearedCount;
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      expect(clearedCount, greaterThan(beforePause));
    },
  );

  test('rejects duplicate onChallenge registration across extensions', () {
    final container = ProviderContainer(
      overrides: [
        extensionsProvider.overrideWithValue([
          StuHelperNativeExtension(
            id: 'a',
            onChallenge: (_, _) async => false,
          ),
          StuHelperNativeExtension(
            id: 'b',
            onChallenge: (_, _) async => false,
          ),
        ]),
        sessionProvider.overrideWith(
          () => SessionController(
            vault: MemoryVault(),
            browser: TestBrowser(),
            receiver: TestBrowser(),
            adapter: Transport((_) => response([])),
          ),
        ),
      ],
    );
    addTearDown(container.dispose);
    expect(
      () => container.read(sessionProvider),
      throwsA(
        predicate<Object>(
          (e) => e.toString().contains(
            'Duplicate onChallenge extension registration',
          ),
        ),
      ),
    );
  });

  testWidgets(
    'wires overlayBuilder, merged 8-locale i18n with RTL, meEntries in Drawer & Campus, errorActionBuilder, communityLinkBuilders, dynamic publish channels, and resourceBannerBuilder',
    (tester) async {
      _mobile(tester);
      final browser = TestBrowser();
      final vault = MemoryVault();
      Map<String, Object?>? createdPostBody;
      var failLoad = true;
      var resourceLoads = 0;

      final adapter = Transport((o) {
        if (o.path.endsWith('/capabilities')) {
          return response({
            'enabled': [
              'auth.local',
              'catalog',
              'community',
              'resources',
              'ext.sample',
            ],
            'version': 'test',
          });
        }
        if (o.path.endsWith('/tokens')) return response(tokens('tok'));
        if (o.path.endsWith('/session')) return response(principal());
        if (o.path.endsWith('/schools')) {
          return response([
            {
              'id': 's-1',
              'slug': 'east',
              'code': 'EAST',
              'name': 'East University',
              'short_name': 'East',
              'english_name': 'East',
              'description': 'Main',
              'status': 'active',
              'revision': 1,
              'created_at': '2026-01-01T00:00:00Z',
              'updated_at': '2026-01-01T00:00:00Z',
              'campuses': <Object>[],
            },
          ]);
        }
        if (o.path.endsWith('/community/meta')) {
          return response({
            'allow_anonymous': true,
            'posts_enabled': true,
            'moderation_mode': 'published',
            'extension_channels': [
              {
                'channel': 'custom_channel',
                'label_key': 'ext.customChannel',
                'zone': 'mutual_aid',
                'linked_kinds': ['custom_item'],
              },
            ],
          });
        }
        if (o.path.endsWith('/community/posts') && o.method == 'POST') {
          createdPostBody = Map<String, Object?>.from(o.data as Map);
          return response({
            'id': 'post-1',
            'short_code': '1234567890',
            'revision': 1,
            'state': 'published',
          });
        }
        if (o.path.endsWith('/community/posts/1234567890')) {
          return response({
            'id': 'post-1',
            'short_code': '1234567890',
            'school': 'east',
            'campus': 'main',
            'zone': 'mutual_aid',
            'channel': 'custom_channel',
            'title': 'Linked Post',
            'body': 'Body',
            'tags': <String>[],
            'images': <Object>[],
            'anonymous': false,
            'author': {
              'username': 'demo',
              'display_name': 'Demo',
              'avatar_url': '',
            },
            'like_count': 0,
            'comment_count': 0,
            'liked': false,
            'pinned': false,
            'locked': false,
            'mine': false,
            'state': 'published',
            'revision': 1,
            'created_at': '2026-01-01T00:00:00Z',
            'updated_at': '2026-01-01T00:00:00Z',
            'linked_card': {
              'available': true,
              'id': 'item-7',
              'code': '777',
              'kind': 'custom_item',
              'title': 'Custom Target',
              'subtitle': 'Target Sub',
            },
          });
        }
        if (o.path.endsWith('/comments')) {
          return response({'items': <Object>[]});
        }
        if (o.path.endsWith('/resources/9876543210')) {
          resourceLoads++;
          return response({
            'id': 'res-1',
            'short_code': '9876543210',
            'school': 'east',
            'campus': 'main',
            'course_id': 'c-1',
            'course_name': 'Algorithms',
            'uploader': null,
            'mine': false,
            'state': 'published',
            'revision': 1,
            'version': {
              'id': 'ver-1',
              'state': 'published',
              'version_no': 1,
              'title': 'Lecture Notes',
              'description': 'Summary',
              'category_id': 'cat-1',
              'origin_kind': 'original',
              'files': <Object>[],
              'tags': <String>[],
            },
          });
        }
        return response([]);
      });

      final ext = StuHelperNativeExtension(
        id: 'ext-ui',
        routes: {
          'ext-page': AppRouteMeta(
            titleKey: 'ext.pageTitle',
            capability: 'ext.sample',
            view: (c) => Text(c.tr('ext.pageBody')),
          ),
        },
        meEntries: const [
          StuHelperNativeMeEntry(
            routeName: 'ext-page',
            titleKey: 'ext.entryTitle',
            capability: 'ext.sample',
          ),
          StuHelperNativeMeEntry(
            routeName: 'ext-hidden',
            titleKey: 'ext.hiddenTitle',
            capability: 'ext.disabled',
          ),
        ],
        i18nBundles: const {
          'zh-CN': {
            'ext.pageTitle': 'ExtZHTitle',
            'ext.pageBody': 'ExtZHBody',
            'ext.entryTitle': 'ExtZHEntry',
            'ext.hiddenTitle': 'HiddenEntry',
            'ext.customChannel': 'CustomChannelZH',
          },
          'en-US': {
            'ext.pageTitle': 'ExtENTitle',
            'ext.entryTitle': 'ExtENEntry',
            'ext.customChannel': 'CustomChannelEN',
          },
          'ar-EG': {
            'ext.pageTitle': 'ExtARTitle',
            'ext.entryTitle': 'ExtAREntry',
          },
        },
        overlayBuilder: (context, child) => Stack(
          children: [
            child,
            const IgnorePointer(
              child: Align(
                alignment: AlignmentDirectional.topEnd,
                child: SizedBox(key: ValueKey('ext-overlay-marker')),
              ),
            ),
          ],
        ),
        errorActionBuilder: (context, error, retry) {
          final meta = problemMeta(error);
          if (meta == null) return const SizedBox.shrink();
          return FilledButton(
            onPressed: retry,
            child: Text('EXT_ACTION:${meta.entitlementFeature}'),
          );
        },
        communityLinkBuilders: {
          'custom_item': (context, card) =>
              Text('CUSTOM_CARD:${card.title}:${card.code}'),
        },
        resourceBannerBuilder: (context, resource, reload) => OutlinedButton(
          onPressed: reload,
          child: Text('BANNER:${resource.shortCode}'),
        ),
      );

      final container = ProviderContainer(
        overrides: [
          extensionsProvider.overrideWithValue([ext]),
          sessionProvider.overrideWith(
            () => SessionController(
              adapter: adapter,
              vault: vault,
              browser: browser,
              receiver: browser,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: StuHelperApp(extensions: [ext]),
        ),
      );
      await tester.pumpAndSettle();

      final s = container.read(sessionProvider.notifier);
      await tester.runAsync(() => s.local('demo', 'secret'));
      await tester.pumpAndSettle();

      // Overlay mounted via MaterialApp.builder.
      expect(find.byKey(const ValueKey('ext-overlay-marker')), findsOneWidget);

      // Campus home renders capability-gated meEntries and hides disabled capability.
      expect(find.text('ExtZHEntry'), findsOneWidget);
      expect(find.text('HiddenEntry'), findsNothing);

      // RTL ar-EG locale merges extension bundle with zh-CN fallback and 0 overflow at 150% scale.
      s.language(const Locale('ar', 'EG'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      final arCtx = tester.element(find.byType(Scaffold).first);
      expect(Directionality.of(arCtx), TextDirection.rtl);
      expect(arCtx.tr('ext.entryTitle'), 'ExtAREntry');
      expect(arCtx.tr('ext.pageBody'), 'ExtZHBody');
      expect(
        arCtx.tr('brand.name'),
        dictionaries[const Locale('ar', 'EG')]!['brand.name'],
      );

      // Drawer renders extension entry and navigates to extension route.
      s.language(const Locale('en', 'US'));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.menu));
      await tester.pumpAndSettle();
      expect(find.text('ExtENEntry'), findsWidgets);
      await tester.tap(find.text('ExtENEntry').last);
      await tester.pumpAndSettle();
      expect(find.text('ExtZHBody'), findsOneWidget);
      expect(tester.takeException(), isNull);

      // Load & Pages errorActionBuilder with problemMeta + retry callback.
      var failPages = true;
      final dioErr = DioException(
        requestOptions: RequestOptions(path: '/api/v1/test'),
        response: Response<Object?>(
          requestOptions: RequestOptions(path: '/api/v1/test'),
          statusCode: 403,
          headers: Headers.fromMap({
            'x-entitlement-feature': ['unlock_item'],
          }),
        ),
      );
      await tester.pumpWidget(
        AppScope(
          session: s,
          extensions: [ext],
          child: MaterialApp(
            locale: const Locale('en', 'US'),
            supportedLocales: dictionaries.keys,
            localizationsDelegates: [
              StuHelperLocalizationsDelegate(extraBundles: [ext.i18nBundles]),
              ...GlobalMaterialLocalizations.delegates,
            ],
            home: Scaffold(
              body: SingleChildScrollView(
                child: Column(
                  children: [
                    Load<String>(() async {
                      if (failLoad) {
                        failLoad = false;
                        throw dioErr;
                      }
                      return 'RECOVERED_LOAD';
                    }, (value, _) => Text(value)),
                    Pages<String>((_) async {
                      if (failPages) {
                        failPages = false;
                        throw dioErr;
                      }
                      return (items: ['RECOVERED_PAGE'], next: null);
                    }, (value, _) => Text(value)),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('EXT_ACTION:unlock_item'), findsNWidgets(2));
      await tester.tap(find.text('EXT_ACTION:unlock_item').first);
      await tester.pumpAndSettle();
      expect(find.text('RECOVERED_LOAD'), findsOneWidget);
      await tester.tap(find.text('EXT_ACTION:unlock_item').first);
      await tester.pumpAndSettle();
      expect(find.text('RECOVERED_PAGE'), findsOneWidget);

      // Community post linkedCard custom builder, publish dynamic channels + linked params, and ResourceScreen banner.
      final subRouter = GoRouter(
        initialLocation: '/post?school=east&code=1234567890',
        routes: [
          GoRoute(
            path: '/post',
            builder: (c, _) =>
                Scaffold(body: SingleChildScrollView(child: community.post(c))),
          ),
          GoRoute(
            path: '/publish',
            builder: (c, _) => Scaffold(
              body: SingleChildScrollView(child: community.publish(c)),
            ),
          ),
          GoRoute(
            path: '/resource',
            builder: (c, _) => const Scaffold(
              body: SingleChildScrollView(
                child: resources_feature.ResourceScreen(),
              ),
            ),
          ),
        ],
      );
      addTearDown(subRouter.dispose);
      await tester.pumpWidget(
        AppScope(
          session: s,
          extensions: [ext],
          child: MaterialApp.router(
            locale: const Locale('en', 'US'),
            supportedLocales: dictionaries.keys,
            localizationsDelegates: [
              StuHelperLocalizationsDelegate(extraBundles: [ext.i18nBundles]),
              ...GlobalMaterialLocalizations.delegates,
            ],
            routerConfig: subRouter,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('CUSTOM_CARD:Custom Target:777'), findsOneWidget);

      // Navigate to publish with extension channel + linked_kind + linked_id.
      subRouter.go(
        '/publish?school=east&channel=custom_channel&linked_kind=custom_item&linked_id=item-7',
      );
      await tester.pumpAndSettle();
      expect(find.text('CustomChannelEN'), findsOneWidget);
      await tester.enterText(find.byType(TextFormField).at(0), 'Title');
      await tester.enterText(find.byType(TextFormField).at(1), 'Body');
      final submitBtn = find.byType(FilledButton);
      await tester.ensureVisible(submitBtn);
      await tester.tap(submitBtn);
      await tester.pumpAndSettle();
      expect(createdPostBody, isNotNull);
      expect(createdPostBody!['channel'], 'custom_channel');
      expect(createdPostBody!['zone'], 'mutual_aid');
      expect(createdPostBody!['linked_kind'], 'custom_item');
      expect(createdPostBody!['linked_id'], 'item-7');

      // Navigate to ResourceScreen and verify resourceBannerBuilder + reload callback.
      subRouter.go('/resource?school=east&code=9876543210');
      await tester.pumpAndSettle();
      expect(find.text('BANNER:9876543210'), findsOneWidget);
      expect(resourceLoads, 1);
      await tester.tap(find.text('BANNER:9876543210'));
      await tester.pumpAndSettle();
      expect(resourceLoads, 2);
      expect(tester.takeException(), isNull);
    },
  );
}
