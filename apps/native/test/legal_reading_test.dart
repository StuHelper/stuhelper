import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/legal/reading.dart';
import 'package:stuhelper_native/main.dart';

import 'fixture.dart';
import 'transport.dart';

const en = Locale('en', 'US');
const slug = 'review-faq';
String tr(String key) => dictionaries[en]![key]!;

Map<String, Object?> document({
  int version = 1,
  String key = slug,
  String html = '<p>Read this</p>',
  bool required = true,
}) => {
  'slug': key,
  'version': 'v$version',
  'locale': 'en-US',
  'effective_date': '2026-12-01',
  'digest': '$version' * 64,
  'html': html,
  'requires_reading': required,
  'requires_consent': !required,
  'title': 'Document $version',
  'fallback': false,
  'kind': required ? 'help' : 'legal',
  'status': 'published',
};

Map<String, Object?> attempt(
  DateTime deadline, {
  int version = 1,
  bool confirmed = false,
}) => {
  'slug': slug,
  'version': 'v$version',
  'digest': '$version' * 64,
  'available_at': deadline.toUtc().toIso8601String(),
  'min_read_seconds': 20,
  'requires_reading': true,
  'require_reread': false,
  'confirmed': confirmed,
};

Future<void> openReader(WidgetTester tester, Transport transport) async {
  final session = controller(transport)..language(en);
  final router = GoRouter(
    routes: [
      GoRoute(path: '/', builder: (_, _) => const Text('Original page')),
      GoRoute(
        path: '/read',
        builder: (_, _) => Scaffold(
          body: LegalReading(slug: slug, clock: tester.binding.clock.now),
        ),
      ),
    ],
  );
  addTearDown(router.dispose);
  await tester.pumpWidget(
    AppScope(
      session: session,
      child: MaterialApp.router(
        routerConfig: router,
        locale: en,
        supportedLocales: dictionaries.keys,
        localizationsDelegates: const [
          StuHelperLocalizationsDelegate(),
          ...GlobalMaterialLocalizations.delegates,
        ],
      ),
    ),
  );
  await tester.pumpAndSettle();
  unawaited(router.push<void>('/read'));
  await tester.pumpAndSettle();
}

void main() {
  test(
    'displays published text, list order, table boundaries, links and entities',
    () {
      final content = legalBody(
        '<h2>Read &amp; keep</h2><ol><li>A<br>B</li><li>C</li></ol>'
        '<table><tr><td>D</td><td>E</td></tr></table>'
        '<a href="https://example.org/">Details</a>',
      ).toPlainText();
      expect(content, contains('Read & keep'));
      expect(content, contains('1. A\nB\n2. C'));
      expect(content, contains('D  │  E'));
      expect(content, contains('Details (https://example.org/)'));
    },
  );

  testWidgets(
    'short document reaches the end on layout but still waits for available_at',
    (tester) async {
      final now = tester.binding.clock.now;
      await openReader(
        tester,
        Transport((request) {
          if (request.uri.path.endsWith('/start')) {
            return response(attempt(now().add(const Duration(seconds: 20))));
          }
          return response(document());
        }),
      );
      expect(find.text('Document 1'), findsOneWidget);
      expect(find.text('Version v1'), findsOneWidget);
      expect(find.text('Effective date: 2026-12-01'), findsOneWidget);
      expect(find.text('Read this\n', findRichText: true), findsOneWidget);
      expect(find.text(tr('legal.readingGate.scrollHint')), findsNothing);
      final button = find.byType(FilledButton);
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      expect(find.textContaining('20s left'), findsOneWidget);
      await tester.pump(const Duration(seconds: 19));
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      await tester.pump(const Duration(seconds: 1));
      expect(tester.widget<FilledButton>(button).onPressed, isNotNull);
    },
  );

  testWidgets(
    '422 keeps the document and scroll, 409 reloads and requires a new scroll and deadline',
    (tester) async {
      final now = tester.binding.clock.now;
      var version = 1, reads = 0, starts = 0;
      final submissions = <Object?>[];
      await openReader(
        tester,
        Transport((request) {
          if (request.uri.path.contains('/documents/')) {
            reads++;
            expect(request.uri.queryParameters['locale'], 'en-US');
            return response(
              document(version: version, html: '<p>Long paragraph</p>' * 70),
            );
          }
          final body = request.data is String
              ? jsonDecode(request.data as String)
              : request.data;
          if (request.uri.path.endsWith('/start')) {
            expect(body, {'locale': 'en-US'});
            starts++;
            return response(
              attempt(
                now().add(Duration(seconds: starts == 2 ? 3 : 20)),
                version: version,
              ),
            );
          }
          expect(request.uri.path, endsWith('/$slug/confirm'));
          submissions.add(body);
          if (submissions.length == 1) {
            return response({'code': 'invalid'}, status: 422);
          }
          if (submissions.length == 2) {
            version++;
            return response({'code': 'conflict'}, status: 409);
          }
          return response(attempt(now(), version: version, confirmed: true));
        }),
      );
      final button = find.byType(FilledButton);
      final box = find.byType(SingleChildScrollView);
      await tester.pump(const Duration(seconds: 20));
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      await tester.drag(box, const Offset(0, -5000));
      await tester.pumpAndSettle();
      expect(tester.widget<FilledButton>(button).onPressed, isNotNull);
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(reads, 1);
      expect(find.text(tr('legal.readingGate.description')), findsOneWidget);
      expect(find.textContaining('3s left'), findsOneWidget);
      expect(find.text(tr('legal.readingGate.scrollHint')), findsNothing);
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      await tester.pump(const Duration(seconds: 3));
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(reads, 2);
      expect(starts, 3);
      expect(find.text('Document 2'), findsOneWidget);
      expect(find.text(tr('error.conflict')), findsOneWidget);
      expect(find.text(tr('legal.readingGate.scrollHint')), findsOneWidget);
      await tester.drag(box, const Offset(0, -5000));
      await tester.pumpAndSettle();
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      await tester.pump(const Duration(seconds: 20));
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(submissions.last, {
        'locale': 'en-US',
        'digest': '2' * 64,
        'version': 'v2',
        'scrolled_to_end': true,
      });
      expect(find.text('Original page'), findsOneWidget);
    },
  );

  testWidgets(
    '403 reading_required opens the response slug and consent_required allows terms before resuming',
    (tester) async {
      var consent = false, needsReading = true;
      var composerReads = 0, profileReads = 0;
      final browser = TestBrowser();
      final s = SessionController(
        schoolStore: MemorySchools(),
        vault: MemoryVault(),
        browser: browser,
        receiver: browser,
        adapter: Transport((o) {
          final path = o.uri.path;
          if (path.endsWith('/capabilities')) {
            return response({
              'enabled': ['auth.local', 'reviews', 'legal'],
              'version': 'test',
            });
          }
          if (path.endsWith('/tokens')) return response(tokens('test'));
          if (path.endsWith('/session')) {
            return response({
              ...principal().toJson(),
              'consent_required': consent,
            });
          }
          if (path.endsWith('/reviews/presentation')) {
            return response({
              'rating_texts': <String, String>{},
              'revision': 0,
              'global_revision': 0,
            });
          }
          if (path.endsWith('/reviews/composer')) {
            composerReads++;
            return response({
              'eligible': true,
              'target_id': 'course-1',
              'terms': <Object>[],
              'teachers': <Object>[],
              'term_teacher_ids': <String, List<String>>{},
              'draft_ids': <String>[],
              'entry_ids': <String>[],
              'enrolled_teacher_ids': <String>[],
              'enrollment_verified': false,
              'enrollment_sync_active': false,
            });
          }
          if (path.endsWith('/profile/me')) {
            profileReads++;
            if (needsReading) {
              final denial = response({
                'code': 'reading_required',
              }, status: 403);
              denial.headers['x-reading-slug'] = [slug];
              return denial;
            }
            consent = true;
            return response({'code': 'consent_required'}, status: 403);
          }
          if (path.endsWith('/documents/$slug')) return response(document());
          if (path.endsWith('/documents/terms')) {
            return response(
              document(
                key: 'terms',
                required: false,
                html: '<p>Terms text</p>',
              ),
            );
          }
          if (path.endsWith('/$slug/start')) {
            return response(attempt(DateTime.utc(2001)));
          }
          if (path.endsWith('/$slug/confirm')) {
            needsReading = false;
            return response(attempt(DateTime.utc(2001), confirmed: true));
          }
          if (path.endsWith('/consents')) {
            if (o.method == 'POST') consent = false;
            return response({
              'accepted': !consent,
              'document_key': 'terms',
              'version': 'v1',
              'documents': [
                {
                  'document_key': 'terms',
                  'title': 'Read terms',
                  'version': 'v1',
                  'accepted': !consent,
                  'digest': '1' * 64,
                  'effective_date': '2026-12-01',
                },
              ],
            });
          }
          return response([]);
        }),
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [sessionProvider.overrideWith(() => s)],
          child: const StuHelperApp(),
        ),
      );
      await tester.pumpAndSettle();
      s.language(en);
      final login = s.local('demo', 'example');
      await tester.pumpAndSettle();
      await login;
      await tester.pumpAndSettle();
      final router = GoRouter.of(tester.element(find.byType(Scaffold).first));
      const editor = '/editor?school=east&kind=course&id=course-1';
      router.go(editor);
      await tester.pumpAndSettle();
      final signed = find.byType(SwitchListTile);
      await tester.ensureVisible(signed);
      await tester.pumpAndSettle();
      await tester.tap(signed);
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(signed).value, isTrue);
      // A voluntary visit does not revoke the editor's authorization.
      unawaited(router.push<void>('/legalReading?slug=terms'));
      await tester.pumpAndSettle();
      expect(find.text('Terms text\n', findRichText: true), findsOneWidget);
      await tester.tap(find.text(tr('common.back')));
      await tester.pumpAndSettle();
      expect(router.state.uri.toString(), editor);
      expect(tester.widget<SwitchListTile>(signed).value, isTrue);
      expect(composerReads, 1);

      Future<void> denied() async {
        final denial = expectLater(
          s.api.myProfile(),
          throwsA(predicate<Object>((e) => statusOf(e) == 403)),
        );
        await tester.pumpAndSettle();
        await denial;
      }

      await denied();
      expect(find.byType(LegalReading), findsOneWidget);
      // Check the covered route as well as the visible reader.
      expect(find.byType(SwitchListTile, skipOffstage: false), findsNothing);
      expect((profileReads, composerReads), (1, 1));
      expect(find.text(tr('legal.readingGate.confirm')), findsOneWidget);
      await tester.tap(find.text(tr('legal.readingGate.confirm')));
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();
      expect(needsReading, isFalse);
      expect(s.readingRequired.value, isNull);
      expect(router.state.uri.toString(), editor);
      expect(signed, findsNothing);
      expect((profileReads, composerReads), (1, 1));
      await tester.tap(find.text(tr('common.retry')));
      await tester.pumpAndSettle();
      expect((profileReads, composerReads), (1, 2));
      expect(tester.widget<SwitchListTile>(signed).value, isFalse);
      await tester.ensureVisible(signed);
      await tester.pumpAndSettle();
      await tester.tap(signed);
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(signed).value, isTrue);

      router.go('/settings?school=east');
      await tester.pumpAndSettle();
      expect(router.state.uri.toString(), '/settings');
      await denied();
      expect(find.text('Read terms'), findsOneWidget);
      await tester.tap(find.text('Read terms'));
      await tester.pumpAndSettle();
      expect(find.text('Terms text\n', findRichText: true), findsOneWidget);
      await tester.tap(find.text(tr('common.back')));
      await tester.pumpAndSettle();
      await tester.tap(find.byType(Checkbox));
      await tester.pumpAndSettle();
      await tester.tap(find.text(tr('consent.submit')));
      await tester.pumpAndSettle();
      expect(consent, isFalse);
      expect(router.state.uri.toString(), '/settings');
    },
  );
}
