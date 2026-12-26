import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart' show ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/teacher_actions.dart';
import 'package:stuhelper_native/features/feedback/tickets.dart';
import 'package:stuhelper_native/features/notifications/inbox.dart';
import 'package:stuhelper_native/features/resources/resources.dart';
import 'package:stuhelper_native/platform/file_bridge.dart';

import 'transport.dart';

const stamp = '2026-06-12T10:00:00Z';
const id = '01944000-0000-7000-8000-000000000001';
final en = dictionaries[const Locale('en', 'US')]!;
String label(String key) => en[key] ?? key;

Future<void> mount(
  WidgetTester tester,
  SessionController s,
  String name, {
  WidgetBuilder? view,
  List<StuHelperNativeExtension> extensions = const [],
}) async {
  final router = GoRouter(
    initialLocation: '/$name?school=east',
    routes: [
      GoRoute(
        path: '/$name',
        builder: (c, _) => Scaffold(
          body: SingleChildScrollView(child: (view ?? routes[name]!.view)(c)),
        ),
      ),
      GoRoute(
        path: '/compare',
        builder: (c, state) => Text(state.uri.queryParameters['id']!),
      ),
    ],
  );
  addTearDown(router.dispose);
  await tester.pumpWidget(
    AppScope(
      session: s,
      extensions: extensions,
      child: MaterialApp.router(
        locale: const Locale('en', 'US'),
        supportedLocales: dictionaries.keys,
        localizationsDelegates: const [
          StuHelperLocalizationsDelegate(),
          ...GlobalMaterialLocalizations.delegates,
        ],
        routerConfig: router,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

class _Documents extends TemporaryFiles {
  final data = <int>[];
  @override
  Future<void> open(Stream<Uint8List> stream, String mime) async {
    await for (final chunk in stream) {
      data.addAll(chunk);
    }
  }
}

void main() {
  testWidgets(
    'an immediate receipt displays a selectable task ID and stays on the same page',
    (tester) async {
      final s = controller(
        Transport((_) => throw StateError('No request lookup')),
      );
      await mount(
        tester,
        s,
        'test',
        view: (c) => Run('Submit', () => showTaskReceipt(c, id)),
      );
      await tap(tester, find.text('Submit'));
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(
        tester.widget<SelectableText>(find.byType(SelectableText)).data,
        id,
      );
      await tap(tester, find.text(label('common.close')));
      expect(find.text('Submit'), findsOneWidget);
    },
  );

  testWidgets(
    'open notification title and future enum values survive the inbox and render a localized fallback',
    (tester) async {
      final n = NotificationPage.fromJson({
        'items': [
          {
            'id': id,
            'actor_count': 1,
            'created_at': stamp,
            'updated_at': stamp,
            'box': 'future',
            'kind': 'new',
            'source_module': 'example',
            'target_id': id,
            'target_kind': 'example',
            'target_code': 'untrusted',
            'target_title': 'Example',
            'target_status': 'future',
            'title_key': 'future.item',
            'read_at': null,
            'reason_code': '',
            'params': {'school': 'west'},
          },
        ],
      }).items.single;
      expect(n.toJson()['title_key'], 'future.item');
      final session = controller(Transport((_) => response({})));
      final ext = StuHelperNativeExtension(
        id: 'example',
        resolveNotification: (kind, targetId, school) {
          expect((kind, targetId, school), ('example', id, 'west'));
          return null;
        },
      );
      await mount(
        tester,
        session,
        'test',
        extensions: [ext],
        view: (c) {
          expect(notificationAction(c, n), isNull);
          expect(
            notificationAction(
              c,
              Notification.fromJson({
                ...n.toJson(),
                'target_status': 'accessible',
                'target_code': '',
              }),
            ),
            isNull,
          );
          return Text(notificationTitle(c, n));
        },
      );
      expect(find.text(label('notifications.title')), findsOneWidget);
      expect(find.textContaining('future.item'), findsNothing);
    },
  );

  testWidgets(
    'OAuth scope revocation uses the displayed grant and an explicit nonempty subset, full revocation omits scopes',
    (tester) async {
      final calls = <Uri>[];
      final session = controller(
        Transport((o) {
          if (o.method == 'DELETE') {
            calls.add(o.uri);
            return response(null, status: 204);
          }
          return response([
            {
              'app_id': 'app',
              'grant_id': id,
              'client_id': 'client',
              'app_state': 'active',
              'created_at': stamp,
              'updated_at': stamp,
              'description': 'Demo',
              'name': 'Test App',
              'homepage_url': '',
              'scopes': ['profile:read', 'catalog:read', 'schedule:read'],
            },
          ]);
        }),
      );
      await mount(tester, session, 'grants');
      expect(find.text('Test App'), findsOneWidget);
      await tap(tester, find.text('profile:read'));
      await tap(tester, find.text('catalog:read'));
      await tap(
        tester,
        find.text(label('openPlatform.authorizedApps.partial')),
      );
      expect(calls, isEmpty);
      await tap(tester, find.text(label('common.confirm')));
      expect(calls.single.path, '/api/v1/me/oauth-grants/app');
      expect(calls.single.queryParameters, {
        'grant_id': id,
        'scopes': 'profile:read,catalog:read',
      });
      await tap(tester, find.text(label('openPlatform.authorizedApps.revoke')));
      await tap(tester, find.text(label('common.confirm')));
      expect(calls.last.queryParameters, {'grant_id': id});
    },
  );

  testWidgets(
    'recent course links to compare and clear requires confirmation',
    (tester) async {
      var cleared = false;
      final session = controller(
        Transport((o) {
          expect(o.path, '/api/v1/me/recent-courses');
          if (o.method == 'DELETE') {
            cleared = true;
            return response(null, status: 204);
          }
          return response([
            if (!cleared)
              {
                'course_code': 'C1',
                'course_id': id,
                'credits': 2,
                'department': 'D',
                'english_name': 'Example',
                'name': 'Example',
                'school': 'west',
                'short_code': 'A1',
                'visited_at': stamp,
              },
          ]);
        }),
      );
      await mount(tester, session, 'recentCourses');
      await tap(tester, find.text(label('compare.open')));
      expect(find.text(id), findsOneWidget);
      GoRouter.of(tester.element(find.text(id))).pop();
      await tester.pumpAndSettle();
      await tap(tester, find.text(label('compare.clearRecent')));
      expect(cleared, isFalse);
      await tap(tester, find.text(label('common.confirm')));
      expect(cleared, isTrue);
      expect(find.text(label('common.empty')), findsOneWidget);
    },
  );

  for (final editable in [true, false]) {
    testWidgets(
      'teacher notes use course-specific edit permission ($editable)',
      (tester) async {
        Object? submitted;
        final session = controller(
          Transport((o) {
            expect(o.path, '/api/v1/schools/east/courses/C1/teacher-notes');
            if (o.method == 'PUT') {
              submitted = o.data is String
                  ? jsonDecode(o.data as String)
                  : o.data;
              return response({
                'id': id,
                'mine': true,
                'created_at': stamp,
                'updated_at': stamp,
                'revision': 1,
                'assessment': 'Presentation',
                'references_text': '',
                'office_hours': '',
                'teacher_id': 'teacher',
                'teacher_name': 'Test',
                'teacher_short_code': 'T1',
              });
            }
            return response({
              'can_edit': editable,
              if (editable) 'editable_teacher_id': 'teacher',
              'items': <Object>[],
            });
          }),
        );
        await mount(
          tester,
          session,
          'test',
          view: (c) => teacherNotes(c, 'east', 'C1'),
        );
        final edit = find.text(label('academic.teacherNotes.edit'));
        expect(edit, editable ? findsOneWidget : findsNothing);
        if (!editable) return;
        await tap(tester, edit);
        await tester.enterText(
          find.byType(TextFormField).first,
          'Presentation',
        );
        await tap(tester, find.text(label('common.save')));
        expect(submitted, {
          'assessment': 'Presentation',
          'references_text': '',
          'office_hours': '',
        });
      },
    );
  }

  testWidgets('review vote history follows the server cursor', (tester) async {
    final session = controller(
      Transport((o) {
        expect(o.path, '/api/v1/me/review-votes');
        final second = o.uri.queryParameters['cursor'] == 'second';
        return response({
          'items': [
            {
              'review_id': id,
              'short_code': second ? 'R2' : 'R1',
              'vote': second ? -1 : 1,
            },
          ],
          if (!second) 'next_cursor': 'second',
        });
      }),
    );
    await mount(tester, session, 'reviewVotes');
    expect(find.text('R1'), findsOneWidget);
    await tap(tester, find.text(label('common.loadMore')));
    expect(find.text('R2'), findsOneWidget);
    expect(find.text(label('common.loadMore')), findsNothing);
  });

  test('ticket reply lock, assessment and report vocabularies', () {
    expect(canReplyToTicket(MemberFeedbackDetailState.spam), isFalse);
    expect(canReplyToTicket(MemberFeedbackDetailState.resolved), isFalse);
    expect(canReplyToTicket(MemberFeedbackDetailState.processing), isTrue);
    expect(NewReviewAssessmentMethod.values, hasLength(5));
    expect(ViolationCategory.values, hasLength(24));
  });

  test('attachment reader requires a global grant and a stored file', () {
    FeedbackAttachment file(FeedbackAttachmentStatus status) =>
        FeedbackAttachment(
          createdAt: DateTime.utc(2026),
          filename: 'demo.txt',
          id: id,
          messageId: id,
          mimeType: 'text/plain',
          sizeBytes: 5,
          status: status,
        );
    final stored = file(FeedbackAttachmentStatus.stored);
    expect(canDownloadAttachment(principal(), stored), isFalse);
    expect(
      canDownloadAttachment(
        principal(
          grants: const [Grant(permission: 'feedback.read', school: 'east')],
        ),
        stored,
      ),
      isFalse,
    );
    final reader = principal(
      grants: const [Grant(permission: 'feedback.read')],
    );
    expect(canDownloadAttachment(reader, stored), isTrue);
    expect(
      canDownloadAttachment(reader, file(FeedbackAttachmentStatus.rejected)),
      isFalse,
    );
  });

  test('ZIP limits include exactly 50 files and exactly 2 GiB', () {
    ResourceFile file(int bytes) => ResourceFile(
      displayName: 'test',
      id: id,
      mimeType: 'text/plain',
      sha256: '',
      sizeBytes: bytes,
    );
    expect(fitsPackage(List.filled(50, file(1))), isTrue);
    expect(fitsPackage(List.filled(51, file(1))), isFalse);
    expect(fitsPackage([file(1 << 30), file(1 << 30)]), isTrue);
    expect(fitsPackage([file(1 << 30), file((1 << 30) + 1)]), isFalse);
  });

  test('single file redirect does not forward authorization or application headers', () async {
    final s = controller(
      Transport((o) {
        if (o.uri.host == 'localhost') {
          expect(o.headers['Authorization'], 'Bearer demo');
          return ResponseBody.fromString(
            '',
            307,
            headers: {
              'location': ['https://storage.example/doc?signature=sample'],
            },
          );
        }
        expect(o.uri.host, 'storage.example');
        expect(
          o.headers.keys.map((k) => k.toLowerCase()),
          isNot(contains('authorization')),
        );
        expect(
          o.headers.keys.map((k) => k.toLowerCase()),
          isNot(contains('accept-language')),
        );
        expect(o.followRedirects, isFalse);
        return ResponseBody.fromString('hello', 200);
      }),
    );
    s.http.access = 'demo';
    final files = _Documents();
    await s.http.download(
      '/api/v1/resources/code/files/$id/download?ticket=sample',
      'text/plain',
      files,
    );
    expect(utf8.decode(files.data), 'hello');
  });
}
