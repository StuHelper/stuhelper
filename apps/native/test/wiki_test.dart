import 'dart:async';
import 'dart:convert';
import 'dart:ui' as ui;

import 'package:dio/dio.dart' show ResponseBody, RequestOptions;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/wiki/ast_renderer.dart';
import 'package:stuhelper_native/features/wiki/reader.dart';
import 'package:stuhelper_native/features/wiki/revision_image.dart';

import 'transport.dart';

const en = Locale('en', 'US');
String tr(String key) => dictionaries[en]![key]!;
const code = '1234567890', other = '1234567891';
const rev = '00000000-1111-2222-3333-444444444444';
const asset = '00000000-1111-2222-3333-555555555555';
const base = '/api/v1/schools/east/wiki', path = '$base/pages/$code';
const imagePath = '$path/revisions/$rev/images/$asset';
const now = '2026-01-01T12:00:00Z';
final bytes = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
);
final image = WikiImage(
  assetId: asset,
  filename: 'sample.png',
  mimeType: 'image/png',
  sizeBytes: bytes.length,
  url: imagePath,
);
const version = {
  'id': rev,
  'title': 'Article',
  'slug': 'article',
  'summary': 'Updated',
  'version_no': 2,
  'published_at': now,
  'origin': 'review',
  'added_lines': 4,
  'removed_lines': 2,
};
const entry = {
  'id': 'p',
  'title': 'Tree page',
  'slug': 'article',
  'short_code': code,
  'section_id': 's',
  'sort_order': 1,
  'published_at': now,
  'campus': '',
};
Map<String, Object?> article({bool full = false, String url = imagePath}) {
  final nodes = <Map<String, Object?>>[];
  int add(String type, int parent, [Map<String, Object?> fields = const {}]) {
    final index = nodes.length;
    nodes.add({
      'type': type,
      'index': index,
      'parent_index': parent,
      ...fields,
    });
    return index;
  }

  final doc = add('document', -1);
  for (var i = 1; i <= 6; i++) {
    add('text', add('heading', doc, {'level': i, 'anchor': 'section$i'}), {
      'text': 'Heading $i',
    });
    if (!full) add('text', add('paragraph', doc), {'text': 'example\n' * 5});
  }
  final p = add('paragraph', add('blockquote', doc));
  add('text', add('strikethrough', add('strong', add('emphasis', p))), {
    'text': 'plain <tag>',
  });
  add('link', p, {'text': 'AutoLink', 'href': 'https://example.org'});
  add('code', add('link', p, {'href': 'mailto:user@example.org'}), {
    'text': 'Mail',
  });
  add('link', p, {'href': 'javascript:secret', 'text': 'secret'});
  add('wiki_link', p, {'short_code': other, 'fragment': 'section2'});
  add('text', add('wiki_link', p, {'short_code': '1234567892'}), {
    'text': 'secret',
  });
  final list = add('list', doc, {'ordered': true, 'start': 4});
  final item = add('list_item', list);
  final paragraph = add('paragraph', item);
  add('task', paragraph, {'checked': true});
  add('text', paragraph, {'text': 'before'});
  if (full) add('image', paragraph, {'asset_id': asset, 'alt': 'figure'});
  add('text', paragraph, {'text': 'after'});
  add('text', add('paragraph', add('list_item', add('list', item))), {
    'text': 'nested',
  });
  add('text', add('paragraph', add('list_item', list)), {'text': 'next'});
  add('code_block', doc, {'language': 'ts', 'text': 'let n=0'});
  add('rule', doc);
  final table = add('table', doc);
  add(
    'text',
    add('table_cell', add('table_header', table), {'align': 'RIGHT'}),
    {'text': 'Header'},
  );
  final cell = add('table_cell', add('table_row', table), {'align': 'center'});
  add('text', cell, {'text': 'one'});
  add('line_break', cell);
  add('text', cell, {'text': 'two'});
  if (full) add('image', doc, {'asset_id': asset});
  return {
    'id': 'p',
    'school': 'east',
    'short_code': code,
    'revision': version,
    'campus': '',
    'ai_hold': false,
    'protection': 'open',
    'nodes': nodes,
    'toc': [
      for (var i = 1; i <= 6; i++)
        {'anchor': 'section$i', 'level': i, 'text': 'Heading $i'},
    ],
    'breadcrumbs': [
      {
        'title': 'Parent',
        'id': 'parent',
        'short_code': other,
        'slug': 'parent',
      },
    ],
    'section': {
      'id': 's',
      'slug': 'guide',
      'sort_order': 1,
      'nav_group': '',
      'names': {'en-US': 'Guide'},
    },
    'images': [
      if (full) {...image.toJson(), 'url': url},
    ],
    'resolved_links': [
      {'short_code': other, 'available': true, 'title': 'Destination'},
      {'short_code': '1234567892', 'available': false, 'title': 'secret'},
    ],
  };
}

ResponseBody binary({bool corrupt = false}) => ResponseBody.fromBytes(
  corrupt ? List.filled(bytes.length, 0) : bytes,
  200,
  headers: {
    'content-type': ['image/png'],
    'cache-control': ['no-store'],
  },
);

const delegates = [
  StuHelperLocalizationsDelegate(),
  ...GlobalMaterialLocalizations.delegates,
];
Widget shell(SessionController s, Widget child) => AppScope(
  session: s,
  child: MaterialApp(
    locale: en,
    supportedLocales: dictionaries.keys,
    localizationsDelegates: delegates,
    home: Scaffold(
      body: child is WikiAstRenderer
          ? CustomScrollView(slivers: [child])
          : SingleChildScrollView(child: child),
    ),
  ),
);

Future<void> tap(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Map<String, Object?> favorite(bool ok) => {
  'id': ok ? 'saved' : 'gone',
  'folder_id': 'folder',
  'target_kind': 'wiki',
  'target_id': 'p',
  'target_code': code,
  'school_slug': 'east',
  'revision': 1,
  'available': ok,
  'title_snapshot': ok ? 'Saved article' : 'secret',
};

class ReaderApi {
  final requests = <RequestOptions>[];
  final overrides = <String, FutureOr<ResponseBody> Function()>{};
  bool saved = false;
  FutureOr<ResponseBody> handle(RequestOptions o) {
    requests.add(o);
    final route = o.uri.path;
    if (overrides[route] case final handler?) return handler();
    switch (route) {
      case '/api/v1/auth/session':
        return response(principal());
      case '/api/v1/schools':
        return response([]);
      case '$base/me/workspace':
        return response({
          'items': <Object>[],
          'edit_mode': 'read_only',
        }, cache: 'no-store');
      case '$base/tree':
        return response({
          'sections': [
            {
              'id': 's',
              'names': {'zh-CN': 'Main guide'},
              'slug': 'guide',
              'nav_group': '',
              'sort_order': 1,
              'page_count': 2,
            },
          ],
          'pages': [
            {
              ...entry,
              'id': 'child',
              'parent_id': 'p',
              'section_id': 'other',
              'title': 'Child',
              'sort_order': 0,
            },
            {...entry, 'id': 'last', 'sort_order': 2, 'title': 'Last'},
            entry,
          ],
        });
      case '$base/recent':
        return response({
          'items': [
            {...entry, 'title': 'Recently published'},
          ],
        });
      case '$base/search':
        return response({
          'items': [
            {
              'id': 'p',
              'short_code': code,
              'section_id': 's',
              'section_name': 'Guide',
              'title': o.queryParameters['cursor'] == null
                  ? 'First result'
                  : 'More results',
            },
          ],
          if (o.queryParameters['cursor'] == null)
            'next_cursor': 'signed+cursor',
        });
      case '/api/v1/search':
        return response({
          'items': [
            {
              'id': 'p',
              'short_code': code,
              'school': 'east',
              'kind': 'wiki',
              'name': 'Search result',
            },
          ],
          'next_cursor': '',
        });
      case path:
        return response(article());
      case '$base/pages/$other':
        return response({
          ...article(),
          'short_code': other,
          'revision': {...version, 'title': 'Second article'},
        });
      case '$path/backlinks':
        return response({
          'items': [
            {...entry, 'short_code': other, 'title': 'Backlink'},
          ],
        });
      case '$path/history':
        return response({
          'items': [
            {...version, 'author': null, 'checked': true},
          ],
        });
      case '$path/reports':
        return response({'id': 'report'});
      case '/api/v1/favorites/folders':
        return response({
          'items': [
            {
              'id': 'folder',
              'name': 'Default',
              'is_default': true,
              'revision': 1,
              'sort_order': 1,
            },
          ],
        });
      case '/api/v1/favorites/items':
        return response({
          'items': o.queryParameters['target_ids'] != null
              ? [if (saved) favorite(true)]
              : [favorite(true), favorite(false)],
        });
      case '/api/v1/favorites/targets/set':
        saved = true;
        return response(favorite(true));
      case '/api/v1/favorites/targets/remove':
        saved = false;
        return response({'affected': 1});
      case '/api/v1/notifications/accessible/read':
      case '/api/v1/notifications/unread-count':
        return response({
          'count': 0,
          'by_box': {
            'interaction': 0,
            'review': 0,
            'system': 0,
            'verification': 0,
          },
        });
      case '/api/v1/notifications/preferences':
        return response({
          'revision': 1,
          'like_enabled': true,
          'reply_enabled': true,
        });
      case '/api/v1/notifications':
        return response({
          'items': [
            for (final status in ['accessible', 'owner_only', 'unavailable'])
              {
                'id': status,
                'title_key': 'wiki.report_resolved',
                'target_kind': 'wiki_page',
                'target_status': status,
                'target_title': status == 'accessible'
                    ? 'Notification article'
                    : 'secret',
                'target_id': 'p',
                'target_code': code,
                'params': {'school': 'east'},
                'created_at': now,
                'updated_at': now,
                'kind': 'business',
                'source_module': 'wiki',
                'box': 'review',
                'read_at': null,
                'reason_code': '',
                'actor_count': 1,
              },
          ],
        });
      default:
        return response({'items': <Object>[]});
    }
  }

  Future<GoRouter> mount(
    WidgetTester tester,
    String location, {
    List<StuHelperNativeExtension> extensions = const [],
  }) async {
    final s = controller(Transport(handle))..language(en);
    s.http.access = 'access';
    await tester.runAsync(s.recheck);
    expect(routes['wiki']!.allows(s), false);
    s.capabilities = ['wiki', 'search', 'favorites', 'notifications'];
    final navigation = NativeRouter(s, extensions);
    final router = navigation.router;
    addTearDown(navigation.dispose);
    await tester.pumpWidget(
      AppScope(
        session: s,
        extensions: extensions,
        child: MaterialApp.router(
          routerConfig: router,
          locale: en,
          supportedLocales: dictionaries.keys,
          localizationsDelegates: delegates,
        ),
      ),
    );
    await tester.pumpAndSettle();
    router.go(location);
    await tester.pumpAndSettle();
    return router;
  }
}

void main() {
  testWidgets(
    'virtualizes semantic blocks and refines an off-screen anchor after rotation',
    (tester) async {
      final api = ReaderApi();
      final nodes = <Map<String, Object?>>[
        {'index': 0, 'parent_index': -1, 'type': 'document'},
      ];
      for (var i = 0; i < 200; i++) {
        final n = nodes.length;
        if (i == 150) {
          nodes.add({'index': n, 'parent_index': 0, 'type': 'blockquote'});
        }
        final heading = nodes.length;
        nodes.add({
          'index': heading,
          'parent_index': i == 150 ? n : 0,
          'type': 'heading',
          'level': 2,
          'anchor': 'section$i',
        });
        nodes.add({
          'index': heading + 1,
          'parent_index': heading,
          'type': 'text',
          'text': 'Section $i',
        });
      }
      api.overrides[path] = () => response({...article(), 'nodes': nodes});
      await api.mount(
        tester,
        '/wikiPage?school=east&code=$code&anchor=section150',
      );
      final reader = tester.widget<WikiReader>(find.byType(WikiReader));
      final node = reader.document.headings['section150']!;
      expect(reader.document.headingBlocks[node.index], 150);
      expect(reader.document.index.blocks, hasLength(200));
      void verify() {
        expect(find.text('Section 150'), findsOneWidget);
        expect(
          tester.getTopLeft(find.text('Section 150')).dy,
          inInclusiveRange(50, 185),
        );
        expect(find.text('Section 0', skipOffstage: false), findsNothing);
        expect(find.text('Section 199', skipOffstage: false), findsNothing);
        expect(
          find
              .textContaining('Section ', skipOffstage: false)
              .evaluate()
              .length,
          lessThan(45),
        );
      }

      verify();
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.binding.setSurfaceSize(const Size(420, 800));
      await tester.pumpAndSettle();
      verify();
      final position = Scrollable.of(tester.element(find.text('Section 150')))
          .position;
      final anchorOffset = position.pixels;
      await tester.drag(
        find.byType(CustomScrollView).first,
        const Offset(0, -700),
      );
      await tester.pumpAndSettle();
      final afterDrag = position.pixels;
      expect(afterDrag, greaterThan(anchorOffset + 400));
      await tester.binding.setSurfaceSize(const Size(800, 420));
      await tester.pumpAndSettle();
      expect(position.pixels, closeTo(afterDrag, 32));
      expect(api.requests.where((r) => r.uri.path == path), hasLength(1));
    },
  );

  test('validates external schemes, exact manifest identity and bounded parent chains', () {
    for (final raw in [
      'javascript:alert(1)',
      'data:text/html,bad',
      '//example.org',
      'file:///tmp',
      'mailto:a@b.c%0d%0aBCC:foo',
      'https://user:pass@example.org',
      'https://a b',
      'http:\\bad',
    ]) {
      expect(checkedExternal(raw), isNull, reason: raw);
    }
    for (final raw in [
      'http://example.org',
      'https://example.org',
      'mailto:user@example.org',
    ]) {
      expect(checkedExternal(raw), isNotNull);
    }
    for (final url in [
      imagePath.replaceFirst('east', 'west'),
      imagePath.replaceFirst(code, other),
      imagePath.replaceFirst(rev, asset),
      imagePath.replaceFirst(asset, rev),
      '$imagePath?x',
      'https://example.org$imagePath',
    ]) {
      expect(
        revisionImage(WikiPage.fromJson(article(full: true, url: url)), asset),
        isNull,
      );
    }
    expect(revisionImage(WikiPage.fromJson(article()), asset), isNull);
    expect(
      () => WikiDocument(
        WikiPage.fromJson({
          ...article(),
          'nodes': [
            {'type': 'document', 'index': 0, 'parent_index': 0},
          ],
        }),
      ),
      throwsFormatException,
    );
  });

  testWidgets(
    'renders all 22 kinds, levels, nested images, AutoLink, redaction, table alignment and breaks',
    (tester) async {
      final s = controller(Transport((o) => response({}, status: 500)));
      await tester.binding.setSurfaceSize(const Size(800, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final doc = WikiDocument(WikiPage.fromJson(article(full: true)));
      expect(
        doc.page.nodes.map((n) => n.type).toSet(),
        WikiNodeType.values.toSet(),
      );
      final anchors = {for (final key in doc.headings.keys) key: GlobalKey()};
      final visited = <(String, String)>[];
      await tester.pumpWidget(
        shell(
          s,
          WikiAstRenderer(
            document: doc,
            anchors: anchors,
            follow: (a, b) => visited.add((a, b)),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        anchors.values.where((k) => k.currentContext != null),
        hasLength(6),
      );
      expect(find.byType(RevisionImage), findsNWidgets(2));
      expect(find.text('4.'), findsOneWidget);
      expect(find.text('5.'), findsOneWidget);
      expect(find.text('•'), findsOneWidget);
      expect(find.text('nested'), findsOneWidget);
      expect(find.textContaining('☑ before'), findsOneWidget);
      expect(find.textContaining('after'), findsOneWidget);
      expect(find.textContaining('secret'), findsNothing);
      expect(find.textContaining(tr('wiki.unavailable')), findsOneWidget);
      expect(find.text('Mail'), findsOneWidget);
      expect(find.text('AutoLink'), findsOneWidget);
      expect(find.byType(Table), findsOneWidget);
      expect(
        tester.widget<Text>(find.text('one\ntwo')).textAlign,
        TextAlign.center,
      );
      expect(
        tester.widget<Text>(find.text('Header')).textAlign,
        TextAlign.right,
      );
      expect(find.byType(Divider), findsOneWidget);
      expect(find.textContaining('let n=0'), findsOneWidget);
      await tap(tester, find.text('Destination'));
      expect(visited, [(other, 'section2')]);
      await tap(tester, find.text('AutoLink'));
      expect(find.text('https://example.org'), findsOneWidget);
      s.clearSensitive();
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.text('https://example.org'), findsNothing);
      expect(find.byType(WikiAstRenderer), findsOneWidget);
    },
  );

  for (final (location, endpoint, title) in [
    ('/wikiPage?school=east&code=$code', path, 'Article'),
    ('/wiki?school=east', '$base/tree', 'Tree page'),
  ]) {
    testWidgets(
      'changing language preserves $endpoint after a 401 during initial load',
      (tester) async {
        final api = ReaderApi();
        final router = await api.mount(tester, '/');
        final session = tester.element(find.byType(MaterialApp)).session;
        await session.vault.write('rotation');
        api.overrides['/api/v1/auth/tokens/refresh'] = () =>
            response(tokens('rotated'));
        api.overrides[endpoint] = () {
          api.overrides.remove(endpoint);
          return response({}, status: 401);
        };
        router.go(location);
        await tester.pumpAndSettle();
        expect(session.http.access, 'rotated');
        expect(find.text(title), findsOneWidget);
        final reader = endpoint == path
            ? tester.state(find.byType(WikiReader))
            : null;
        final reads = api.requests.where((o) => o.uri.path == endpoint).length;
        session.language(const Locale('zh', 'CN'));
        await tester.pumpAndSettle();
        expect(
          api.requests.where((o) => o.uri.path == endpoint),
          hasLength(reads),
        );
        if (reader != null) {
          expect(tester.state(find.byType(WikiReader)), same(reader));
        }
      },
    );

    testWidgets(
      'first 403 on $endpoint preserves eligibility details and extension retry',
      (tester) async {
        final api = ReaderApi();
        final recheck = Completer<ResponseBody>();
        var checks = 0;
        api.overrides['/api/v1/auth/session'] = () =>
            ++checks == 2 ? recheck.future : response(principal());
        api.overrides[endpoint] = () => ResponseBody.fromString(
          '{"code":"eligibility_required"}',
          403,
          headers: {
            'content-type': ['application/json'],
            'X-Eligibility-Missing': ['school_verification'],
          },
        );
        final extension = StuHelperNativeExtension(
          id: 'test.content.enter',
          errorActionBuilder: (context, error, retry) {
            final missing = problemMeta(error)?.eligibilityMissing;
            if (statusOf(error) != 403 ||
                missing?.single != 'school_verification') {
              return const SizedBox.shrink();
            }
            return FilledButton(
              onPressed: retry,
              child: const Text('Verify school'),
            );
          },
        );
        await api.mount(tester, location, extensions: [extension]);
        // Force a frame between the initial sensitive clear and the Dio error.
        expect(checks, 2);
        expect(find.text(title), findsNothing);
        recheck.complete(response(principal()));
        await tester.pumpAndSettle();
        expect(find.text(tr('error.eligibility_required')), findsOneWidget);
        expect(find.text('Verify school'), findsOneWidget);
        expect(find.text(tr('common.retry')), findsOneWidget);
        expect(api.requests.where((o) => o.uri.path == endpoint), hasLength(1));
        api.overrides.remove(endpoint);
        await tap(tester, find.text('Verify school'));
        expect(find.text(title), findsOneWidget);
        expect(api.requests.where((o) => o.uri.path == endpoint), hasLength(2));
      },
    );

    testWidgets('memory pressure pauses $location until an explicit retry', (
      tester,
    ) async {
      final api = ReaderApi();
      await api.mount(tester, location);
      final session = tester.element(find.text(title)).session;
      session.didHaveMemoryPressure();
      await tester.pumpAndSettle();
      expect(find.text(title, skipOffstage: false), findsNothing);
      expect(find.text(tr('wiki.paused')), findsOneWidget);
      expect(find.text(tr('error.forbidden')), findsNothing);
      expect(api.requests.where((o) => o.uri.path == endpoint), hasLength(1));
      await tap(tester, find.text(tr('common.retry')));
      expect(find.text(title), findsOneWidget);
    });

    testWidgets(
      'backgrounding $location clears content without an automatic reload',
      (tester) async {
        final api = ReaderApi();
        await api.mount(tester, location);
        final session = tester.element(find.text(title)).session;
        session.didChangeAppLifecycleState(AppLifecycleState.paused);
        await tester.pump();
        expect(find.text(title, skipOffstage: false), findsNothing);
        expect(find.text(tr('wiki.paused')), findsOneWidget);
        expect(find.text(tr('error.forbidden')), findsNothing);
        session.didChangeAppLifecycleState(AppLifecycleState.resumed);
        await tester.pumpAndSettle();
        expect(find.text(tr('common.retry')), findsOneWidget);
        expect(api.requests.where((o) => o.uri.path == endpoint), hasLength(1));
        expect(find.text(tr('wiki.paused')), findsOneWidget);
        await tap(tester, find.text(tr('common.retry')));
        expect(find.text(title), findsOneWidget);
      },
    );
  }

  testWidgets(
    'keeps a reader on language change and revalidates after session refresh',
    (tester) async {
      final api = ReaderApi();
      await tester.binding.setSurfaceSize(const Size(800, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      api.overrides[path] = () => response(article(full: true));
      api.overrides[imagePath] = () => binary();
      await api.mount(tester, '/wikiPage?school=east&code=$code');
      final session = tester.element(find.text('Article')).session;
      final reader = tester.state(find.byType(WikiReader));
      session.language(const Locale('zh', 'CN'));
      await tester.pumpAndSettle();
      expect(tester.state(find.byType(WikiReader)), same(reader));
      expect(find.byType(ShScopedImage), findsNWidgets(2));
      expect(api.requests.where((o) => o.uri.path == path), hasLength(1));
      await session.vault.write('rotation');
      api.overrides['/api/v1/auth/tokens/refresh'] = () =>
          response(tokens('rotated'));
      var attempts = 0;
      api.overrides['/api/v1/schools'] = () =>
          ++attempts == 1 ? response({}, status: 401) : response([]);
      final refresh = session.api.listSchools();
      await tester.pumpAndSettle();
      expect(attempts, 2);
      await refresh;
      expect(find.text('Article'), findsOneWidget);
      expect(api.requests.where((o) => o.uri.path == path), hasLength(2));
    },
  );

  testWidgets('renders a local computation error as internal', (tester) async {
    final s = controller(Transport((_) => response({})));
    await tester.pumpWidget(
      shell(
        s,
        Load(() async => throw StateError('local'), (_, _) => const SizedBox()),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text(tr('error.internal')), findsOneWidget);
    expect(find.text(tr('error.network')), findsNothing);
  });

  testWidgets('uses section labels from a lazily built unfiltered directory', (
    tester,
  ) async {
    final api = ReaderApi();
    api.overrides['$base/tree'] = () => response({
      'sections': [
        {
          'id': 's',
          'names': {'zh-CN': 'Directory label'},
          'slug': 'guide',
          'nav_group': '',
          'sort_order': 1,
          'page_count': 100,
        },
      ],
      'pages': [
        for (var i = 0; i < 100; i++)
          {...entry, 'id': 'page$i', 'title': 'Row $i', 'sort_order': i},
      ],
    });
    await api.mount(tester, '/wiki?school=east');
    expect(find.text('Directory label'), findsWidgets);
    expect(find.text('Row 0'), findsOneWidget);
    expect(find.text('Row 99', skipOffstage: false), findsNothing);
    expect(api.requests.where((o) => o.uri.path == '$base/tree'), hasLength(1));
    expect(api.requests.any((o) => o.uri.path == '$base/sections'), isFalse);
  });

  testWidgets(
    'leaving before a Wiki response cancels its read and prevents a late ETag',
    (tester) async {
      final api = ReaderApi();
      final responseGate = Completer<ResponseBody>();
      api.overrides[path] = () => responseGate.future;
      final router = await api.mount(tester, '/wiki?school=east');
      final session = tester.element(find.text('Tree page')).session;
      router.go('/wikiPage?school=east&code=$code');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      final request = api.requests.singleWhere((o) => o.uri.path == path);
      router.go('/wiki?school=east');
      await tester.pumpAndSettle();
      expect(request.cancelToken!.isCancelled, isTrue);
      final size = session.http.cacheSize;
      responseGate.complete(response(article(), tag: '"late"'));
      await tester.pumpAndSettle();
      expect(session.http.cacheSize, size);
      expect(find.byType(WikiReader, skipOffstage: false), findsNothing);
    },
  );

  testWidgets(
    'an opaque overlay retains the reader but releases private images',
    (tester) async {
      final api = ReaderApi();
      await tester.binding.setSurfaceSize(const Size(800, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      api.overrides[path] = () => response(article(full: true));
      api.overrides[imagePath] = () => binary();
      await api.mount(tester, '/wikiPage?school=east&code=$code');
      final reader = find.byType(WikiReader, skipOffstage: false);
      final state = tester.state(reader);
      final navigator = Navigator.of(tester.element(reader));
      expect(find.byType(ShScopedImage), findsNWidgets(2));
      final covered = navigator.push<void>(
        MaterialPageRoute<void>(builder: (_) => const Scaffold()),
      );
      await tester.pumpAndSettle();
      expect(tester.state(reader), same(state));
      expect(find.byType(RevisionImage, skipOffstage: false), findsNothing);
      expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
      navigator.pop();
      await tester.pumpAndSettle();
      await covered;
      expect(tester.state(reader), same(state));
      expect(find.byType(ShScopedImage), findsNWidgets(2));
      expect(api.requests.where((o) => o.uri.path == path), hasLength(1));
      expect(api.requests.where((o) => o.uri.path == imagePath), hasLength(4));
    },
  );

  testWidgets('covering a reader disposes its article and images offstage', (
    tester,
  ) async {
    PaintingBinding.instance.imageCache.clear();
    final api = ReaderApi();
    await tester.binding.setSurfaceSize(const Size(800, 2000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    api.overrides[path] = () => response(article(full: true));
    api.overrides[imagePath] = () => binary();
    await api.mount(tester, '/wikiPage?school=east&code=$code');
    expect(find.byType(ShScopedImage), findsNWidgets(2));
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
    await tap(tester, find.text('Destination'));
    expect(find.text('Heading 2'), findsOneWidget);
    expect(find.text('Second article', skipOffstage: false), findsOneWidget);
    expect(find.text('Article', skipOffstage: false), findsNothing);
    expect(find.byType(WikiReader, skipOffstage: false), findsOneWidget);
    expect(find.byType(RevisionImage, skipOffstage: false), findsNothing);
    expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
  });

  testWidgets(
    'a history 403 unloads the article and images until manual retry',
    (tester) async {
      PaintingBinding.instance.imageCache.clear();
      final api = ReaderApi();
      await tester.binding.setSurfaceSize(const Size(800, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      api.overrides[path] = () => response(article(full: true));
      api.overrides[imagePath] = () => binary();
      final denied = Completer<ResponseBody>();
      api.overrides['$path/history'] = () => denied.future;
      await api.mount(tester, '/wikiPage?school=east&code=$code');
      expect(find.byType(ShScopedImage), findsNWidgets(2));
      expect(PaintingBinding.instance.imageCache.currentSize, 0);
      await tester.tap(find.text(tr('wiki.history')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      expect(api.requests.any((o) => o.uri.path == '$path/history'), isTrue);
      expect(find.text('Article'), findsOneWidget);
      denied.complete(response({'code': 'forbidden'}, status: 403));
      await tester.pump(const Duration(milliseconds: 10));
      expect(find.byType(WikiReader, skipOffstage: false), findsNothing);
      expect(find.byType(RevisionImage, skipOffstage: false), findsNothing);
      expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
      expect(find.text('Article', skipOffstage: false), findsNothing);
      expect(PaintingBinding.instance.imageCache.currentSize, 0);
      await tester.pumpAndSettle();
      expect(find.text(tr('error.forbidden')), findsOneWidget);
      expect(find.text(tr('common.retry')), findsOneWidget);
      expect(api.requests.where((o) => o.uri.path == path), hasLength(1));
      await tap(tester, find.text(tr('common.retry')));
      expect(find.text('Article'), findsOneWidget);
      expect(api.requests.where((o) => o.uri.path == path), hasLength(2));
    },
  );

  for (final (width, height, expected) in [
    (40, 40, const Size(40, 40)),
    (640, 320, const Size(280, 140)),
  ]) {
    testWidgets(
      'bounds inline Wiki image ${width}x$height without enlarging it',
      (tester) async {
        final png = (await tester.runAsync(() async {
          final sample = await createTestImage(
            width: width,
            height: height,
            cache: false,
          );
          try {
            final data = await sample.toByteData(
              format: ui.ImageByteFormat.png,
            );
            return data!.buffer.asUint8List();
          } finally {
            sample.dispose();
          }
        }))!;
        final s = controller(
          Transport(
            (_) => ResponseBody.fromBytes(
              png,
              200,
              headers: {
                'content-type': ['image/png'],
                'cache-control': ['no-store'],
              },
            ),
          ),
        );
        final figure = WikiImage.fromJson({
          ...image.toJson(),
          'size_bytes': png.length,
        });
        await tester.pumpWidget(
          shell(
            s,
            MediaQuery(
              data: const MediaQueryData(devicePixelRatio: 1),
              child: Center(
                child: SizedBox(
                  width: 280,
                  child: Text.rich(
                    TextSpan(
                      children: [
                        WidgetSpan(child: RevisionImage(figure, 'Figure')),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        await tester.runAsync(
          () => Future<void>.delayed(const Duration(milliseconds: 60)),
        );
        await tester.pumpAndSettle();
        final raw = find.byType(RawImage);
        expect(tester.getSize(raw), expected);
        final decoded = tester.widget<RawImage>(raw).image!;
        expect(decoded.width, expected.width);
        expect(decoded.height, expected.height);
      },
    );
  }

  testWidgets('a zero-width Wiki image skips decoding', (tester) async {
    final s = controller(Transport((_) => binary()));
    await tester.pumpWidget(
      shell(
        s,
        Center(
          child: SizedBox(width: 0, child: RevisionImage(image, 'Figure')),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ShScopedImage), findsNothing);
  });

  testWidgets('a failed decode releases its image and can be retried', (
    tester,
  ) async {
    PaintingBinding.instance.imageCache.clear();
    var count = 0;
    final s = controller(Transport((o) => binary(corrupt: ++count == 1)));
    await tester.pumpWidget(shell(s, RevisionImage(image, '')));
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 60)),
    );
    await tester.pumpAndSettle();
    expect(find.text(tr('wiki.imageFailed')), findsOneWidget);
    expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
    expect(count, 1);
    await tap(tester, find.text(tr('common.retry')));
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 60)),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ShScopedImage), findsOneWidget);
    expect(find.byType(RawImage), findsOneWidget);
    expect(find.text(tr('wiki.imageFailed')), findsNothing);
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
    expect(count, 2);
  });

  testWidgets(
    'downloads in memory, retries and evicts its own provider on dispose',
    (tester) async {
      PaintingBinding.instance.imageCache.clear();
      var count = 0;
      final s = controller(
        Transport((o) {
          expect(o.uri.path, imagePath);
          expect(o.headers['Cache-Control'], 'no-store');
          expect(o.headers['Authorization'], 'Bearer access');
          return ++count == 1 ? response({}, status: 500) : binary();
        }),
      );
      s.http.access = 'access';
      await tester.pumpWidget(
        shell(
          s,
          Center(
            child: SizedBox(width: 280, child: RevisionImage(image, 'Figure')),
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tap(tester, find.text(tr('common.retry')));
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 60)),
      );
      await tester.pumpAndSettle();
      expect(find.byType(ShScopedImage), findsOneWidget);
      expect(
        tester.widget<ShScopedImage>(find.byType(ShScopedImage)).maxDecodeWidth,
        280,
      );
      expect(find.byType(RawImage), findsOneWidget);
      expect(s.http.cacheSize, 0);
      expect(PaintingBinding.instance.imageCache.currentSize, 0);
      await tester.pumpWidget(const SizedBox());
      expect(PaintingBinding.instance.imageCache.currentSize, 0);
    },
  );

  for (final status in [401, 403]) {
    testWidgets(
      'terminal $status clears mounted Wiki bytes and removes cached images',
      (tester) async {
        PaintingBinding.instance.imageCache.clear();
        final s = controller(
          Transport(
            (o) => o.uri.path == imagePath
                ? binary()
                : response({}, status: status),
          ),
        );
        await tester.pumpWidget(shell(s, RevisionImage(image, 'Figure')));
        await tester.runAsync(
          () => Future<void>.delayed(const Duration(milliseconds: 60)),
        );
        await tester.pumpAndSettle();
        expect(find.byType(ShScopedImage), findsOneWidget);
        expect(PaintingBinding.instance.imageCache.currentSize, 0);
        final denied = expectLater(
          s.api.getSchoolWikiPage(school: 'east', shortCode: code),
          throwsA(anything),
        );
        await tester.pumpAndSettle();
        await denied;
        expect(find.byType(ShScopedImage), findsNothing);
        expect(find.byType(RawImage), findsNothing);
        expect(PaintingBinding.instance.imageCache.currentSize, 0);
        expect(s.sensitive.value, greaterThan(0));
      },
    );
  }

  for (final status in [401, 403]) {
    testWidgets('binary $status cancels the image and runs session handling', (
      tester,
    ) async {
      var checks = 0;
      final s = controller(
        Transport((o) {
          if (o.uri.path == '/api/v1/auth/session') {
            checks++;
            return response(principal());
          }
          return response({}, status: status);
        }),
      );
      s.http.access = 'access';
      await tester.runAsync(s.recheck);
      await tester.pumpWidget(shell(s, RevisionImage(image, 'Figure')));
      await tester.pumpAndSettle();
      expect(find.byType(Image), findsNothing);
      expect(s.sensitive.value, greaterThan(0));
      if (status == 403) {
        expect(checks, 2);
        expect(s.user, isNotNull);
      } else {
        expect(s.user, isNull);
      }
    });
  }

  testWidgets('cancels late image callbacks on account change and disposal', (
    tester,
  ) async {
    for (final change in [false, true]) {
      final completer = Completer<ResponseBody>();
      late RequestOptions request;
      final s = controller(
        Transport((o) {
          request = o;
          return completer.future;
        }),
      );
      await tester.pumpWidget(shell(s, RevisionImage(image, 'Figure')));
      await tester.pump(const Duration(milliseconds: 20));
      if (change) {
        s.http.clear();
      } else {
        await tester.pumpWidget(const SizedBox());
      }
      expect(request.cancelToken?.isCancelled, true);
      completer.complete(binary());
      await tester.pumpAndSettle();
      expect(find.byType(Image), findsNothing);
      await tester.pumpWidget(const SizedBox());
    }
  });

  for (final source in ['wiki', 'search', 'favorites', 'notifications']) {
    testWidgets(
      'opens $source into the school-scoped reader without hidden titles',
      (tester) async {
        final api = ReaderApi();
        await api.mount(tester, '/$source?school=east');
        expect(find.textContaining('secret'), findsNothing);
        if (source == 'wiki') {
          expect(
            tester.getTopLeft(find.text('Tree page')).dy,
            lessThan(tester.getTopLeft(find.text('Child')).dy),
          );
          expect(
            tester.getTopLeft(find.text('Child')).dx,
            greaterThan(tester.getTopLeft(find.text('Tree page')).dx),
          );
          // The directory and recent entries are both lazy slivers.
          await tester.scrollUntilVisible(
            find.text('Recently published'),
            160,
            scrollable: find.byType(Scrollable).first,
          );
          expect(find.text('Recently published'), findsOneWidget);
          await tester.scrollUntilVisible(
            find.text('Tree page'),
            -160,
            scrollable: find.byType(Scrollable).first,
          );
        }
        if (source == 'search') {
          await tester.enterText(find.byType(TextField), 'guide');
          await tester.testTextInput.receiveAction(TextInputAction.search);
          await tester.pumpAndSettle();
        }
        final label = switch (source) {
          'wiki' => 'Tree page',
          'search' => 'Search result',
          'favorites' => 'Saved article',
          _ => 'Notification article',
        };
        await tap(tester, find.textContaining(label));
        if (source == 'notifications') {
          expect(
            api.requests.any(
              (r) => r.uri.path == '/api/v1/notifications/accessible/read',
            ),
            isTrue,
          );
        }
        expect(
          GoRouterState.of(tester.element(find.byType(WikiAstRenderer)))
              .uri
              .path,
          '/wikiPage',
        );
        expect(find.text('Article'), findsOneWidget);
        expect(api.requests.any((r) => r.uri.path == path), isTrue);
        expect(find.textContaining('secret'), findsNothing);
      },
    );
  }
  testWidgets(
    'paginates school search and navigates from the signed cursor result',
    (tester) async {
      final api = ReaderApi();
      await api.mount(tester, '/wiki?school=east');
      await tester.enterText(find.byType(TextFormField), 'guide');
      await tap(tester, find.widgetWithText(FilledButton, tr('common.search')));
      expect(find.text(tr('common.loadMore')), findsNothing);
      final request = api.requests.lastWhere(
        (r) => r.uri.path == '$base/search',
      );
      expect(request.queryParameters['q'], 'guide');
      expect(request.queryParameters['cursor'], 'signed+cursor');
      await tap(tester, find.text('More results'));
      expect(find.text('Article'), findsOneWidget);
    },
  );
  testWidgets(
    'jumps by TOC, reads history, toggles favorite and reports this revision',
    (tester) async {
      final api = ReaderApi();
      await api.mount(tester, '/wikiPage?school=east&code=$code');
      await tap(tester, find.text(tr('wiki.toc')));
      await tap(tester, find.text('Heading 5').last);
      expect(tester.getTopLeft(find.text('Heading 5')).dy, lessThan(200));
      await tester.ensureVisible(
        find.text(tr('wiki.history'), skipOffstage: false),
      );
      await tester.pumpAndSettle();
      await tap(tester, find.text(tr('wiki.history')));
      expect(find.textContaining('Updated'), findsOneWidget);
      expect(find.textContaining('\u2066+4 −2\u2069'), findsOneWidget);
      expect(
        find.textContaining(tr('academic.author.anonymous')),
        findsOneWidget,
      );
      await tap(tester, find.text(tr('favorites.add')));
      await tap(tester, find.text(tr('favorites.remove')));
      await tap(tester, find.text(tr('wiki.report')));
      await tap(
        tester,
        find.byType(DropdownButtonFormField<ViolationCategory>),
      );
      final category = ViolationCategory.values.first.value;
      await tap(
        tester,
        find.text(tr('violation.categories.$category.name')).last,
      );
      await tester.enterText(find.byType(TextField), '  Correction  ');
      await tester.pumpAndSettle();
      await tap(tester, find.text(tr('common.submit')));
      final writes = api.requests.where((r) => r.method == 'POST').toList();
      expect(writes, hasLength(3));
      expect(
        writes.map((o) => o.headers['Idempotency-Key']).toSet(),
        hasLength(3),
      );
      expect(writes.last.uri.path, '$path/reports');
      expect(writes.last.data, {
        'category': category,
        'reason': 'Correction',
        'revision_id': rev,
      });
      expect(find.text(tr('academic.review.reportSent')), findsOneWidget);
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        find.text('Backlink'),
        360,
        scrollable: find.byType(Scrollable).first,
      );
      await tap(tester, find.text('Backlink'));
      expect(find.text('Second article'), findsOneWidget);
    },
  );
}
