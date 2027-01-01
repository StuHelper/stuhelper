import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/campus/visits.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

const _term = {
  'school_id': 'west',
  'id': 'term',
  'code': '26',
  'name': 'Spring',
  'status': 'active',
  'revision': 1,
  'starts_on': '2026-01-01',
  'ends_on': '2026-06-30',
};
const _teacher = {
  'id': 'teacher',
  'short_code': '2234567890',
  'name': 'A. Lin',
  'title': 'Professor',
  'avatar_url': '',
  'aliases': ['Lin A.'],
  'bio': '',
  'campus_id': null,
  'canonical_id': null,
  'department_id': null,
  'homepage_url': '',
  'created_at': sampleTime,
  'updated_at': sampleTime,
  'revision': 1,
  'status': 'active',
};
const scores = {
  'recommendation': 1.65,
  'quality': 3.75,
  'difficulty': 2,
  'workload': 3,
  'grading': 4,
};

class AcademicFixture extends MobileFixture {
  bool conflict = false;
  bool rotateSearch = false;
  StreamController<Uint8List>? pendingVisit;
  bool denyVisit = false;
  bool challengeVisit = false;
  bool rotateVisit = false;
  bool manageHomepage = false;
  bool hasRecent = false;
  @override
  ResponseBody handle(RequestOptions o) {
    final p = o.uri.path;
    ResponseBody ok(Object data, [int status = 200]) {
      calls.add(o);
      return response(data, status: status);
    }

    final summary = {
      'target_kind': 'teacher',
      'target_id': 'teacher',
      'review_count': 9,
      'rated_count': 8,
      'recommendation': 'recommended',
      'averages': scores,
      'distribution': {
        for (final d in scores.keys) d: [1, 2, 3, 1, 1],
      },
      'assessment_methods': <String, int>{},
      'terms': [
        {
          'term_id': 'term',
          'term_name': 'Spring',
          'review_count': 4,
          'averages': scores,
        },
      ],
    };
    if (p.endsWith('/schools/east')) {
      const common = {
        'created_at': sampleTime,
        'updated_at': sampleTime,
        'status': 'active',
        'revision': 1,
      };
      return ok({
        ...testSchool('east'),
        'departments': [
          {...common, 'id': 'd', 'code': 'D', 'name': 'Sciences'},
        ],
        'categories': [
          {...common, 'id': 'cat', 'name': 'Math', 'sort_order': 0},
        ],
        'natures': <Object>[],
      });
    }
    if (p.endsWith('/catalog/courses/1234567891')) {
      return ok({
        'school': testSchool('west')
          ..remove('campuses')
          ..remove('my_schedule_enabled'),
        'teachers': <Object>[],
        'course': course(0)
          ..remove('teachers')
          ..remove('teacher_ids')
          ..remove('review_count')
          ..remove('recommendation'),
      });
    }
    if (p.endsWith('/visit')) {
      if (rotateVisit) {
        rotateVisit = false;
        return ok({'code': 'unauthorized'}, 401);
      }
      if (denyVisit) {
        final denied = ok({'code': 'forbidden'}, 403);
        if (challengeVisit) {
          denied.headers['x-guard-challenge'] = ['mode=member;scope=write'];
        }
        return denied;
      }
      if (pendingVisit case final pending?) {
        calls.add(o);
        return ResponseBody(
          pending.stream,
          503,
          headers: {
            'content-type': ['application/json'],
          },
        );
      }
      return ok({'course_id': 'course-0'});
    }
    if (p.endsWith('/offerings') || p.endsWith('/enrollments')) {
      return ok(<Object>[]);
    }
    if (p.endsWith('/teacher-notes')) {
      return ok({'can_edit': false, 'items': <Object>[]});
    }
    if (p.contains('/catalog/teachers/')) {
      return ok({
        'school': testSchool('west')
          ..remove('campuses')
          ..remove('my_schedule_enabled'),
        'teacher': _teacher,
        'courses': [
          course(0)
            ..remove('teachers')
            ..remove('teacher_ids')
            ..remove('review_count')
            ..remove('recommendation'),
        ],
      });
    }
    if (p.endsWith('/media/uploads')) {
      return ok({
        'id': 'upload',
        'filename': 'portrait.png',
        'declared_size': 5,
        'uploaded_bytes': 5,
        'state': 'ready',
        'asset_id': 'photo-asset',
      });
    }
    if (p.endsWith('/homepage/requests')) {
      return o.method == 'POST'
          ? ok({'task_id': 'photo-receipt'})
          : ok(<Object>[]);
    }
    if (p.endsWith('/homepage')) {
      return ok({
        'teacher_id': 'teacher',
        'teacher_short_code': '2234567890',
        'can_manage': manageHomepage,
        'page_visibility': 'visible',
        'contacts_available': false,
        'contacts_revealed': false,
        'profile': {
          'name': 'Prof',
          'degree': 'PhD',
          'supervisors': ['masters', '博士生导师'],
          'extra_fields': [
            {'label': 'Specialty', 'value': 'Computing'},
          ],
          'sections': [
            {'title': 'Projects', 'html': '<p>Lab</p>'},
          ],
          'body_media': <Object>[],
        },
      });
    }
    if (p.endsWith('/teachers')) {
      return ok({
        'facets': {'departments': <Object>[], 'campuses': <Object>[]},
        'total': 1,
        'items': [
          {
            ..._teacher,
            'course_count': 1,
            'review_count': 9,
            'recommendation': 'recommended',
          },
        ],
        'next_cursor': '',
      });
    }
    if (p.endsWith('/summaries')) {
      return ok({
        'items': [summary],
      });
    }
    if (p.endsWith('/summary')) {
      return ok({
        ...summary,
        if (o.uri.queryParameters['term_id'] == 'term') ...{
          'review_count': 4,
          'rated_count': 4,
        },
      });
    }
    if (p.endsWith('/composer')) {
      return ok({
        'target_id': 'teacher',
        'eligible': true,
        'draft_ids': <Object>[],
        'entry_ids': <Object>[],
        'enrollment_verified': false,
        'enrollment_sync_active': false,
        'enrolled_teacher_ids': <Object>[],
        'teachers': <Object>[],
        'terms': [_term],
        'term_teacher_ids': {'term': <Object>[]},
      });
    }
    if (p.endsWith('/search') && rotateSearch) {
      rotateSearch = false;
      return ok({}, 401);
    }
    if (p.endsWith('/search') ||
        p.endsWith('/reviews') ||
        p.endsWith('/popular')) {
      return ok({'items': <Object>[], 'next_cursor': ''});
    }
    if (p.endsWith('/recent-courses')) {
      if (o.method == 'DELETE') {
        calls.add(o);
        hasRecent = false;
        return response(null, status: 204);
      }
      return ok([
        if (hasRecent)
          {
            'course_code': 'M101',
            'course_id': 'course-0',
            'department': 'Math',
            'english_name': '',
            'name': 'Linear Algebra',
            'school': 'west',
            'short_code': '1234567890',
            'visited_at': sampleTime,
          },
      ]);
    }
    if (p.endsWith('/review-votes')) {
      return ok({
        'items': [
          {'review_id': 'r', 'short_code': '1000000001', 'vote': 1},
        ],
      });
    }
    if (p.endsWith('/review-drafts/a')) {
      if (o.method == 'PATCH' && !conflict) {
        conflict = true;
        return ok({'code': 'conflict'}, 409);
      }
      return ok({
        'id': 'a',
        'school': 'west',
        'target_id': 'teacher',
        'target_kind': 'teacher',
        'target_name': 'Professor',
        'kind': 'mentor',
        'revision': conflict ? 2 : 1,
        'withdrawn': false,
        'created_at': sampleTime,
        'updated_at': sampleTime,
        'expires_at': '2031-01-01T00:00:00Z',
        'payload': {'title': 'T', 'body': conflict ? 'Remote' : 'Original'},
      });
    }
    return super.handle(o);
  }

  Future<void> open(WidgetTester t, String path) async {
    await mount(t);
    router(t).go(path);
    await t.pumpAndSettle();
  }

  Iterable<RequestOptions> requests(String suffix) =>
      calls.where((o) => o.uri.path.endsWith(suffix));
}

String tr(WidgetTester t, String key) =>
    t.element(find.byType(ShPageScaffold).first).tr(key);
Future<void> tap(WidgetTester t, Finder f, {bool pending = false}) async {
  await t.ensureVisible(f.first);
  await t.pumpAndSettle();
  await t.tap(f.first);
  if (pending) {
    await t.pump();
  } else {
    await t.pumpAndSettle();
  }
}

void main() {
  testWidgets(
    'a negotiated 401 preserves selected comparisons and campus visits',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/compare?school=west&kind=teacher&id=teacher');
      expect(find.byType(InputChip), findsOneWidget);
      recordCampusVisit(
        f.session,
        school: 'west',
        kind: 'teacher',
        code: '2234567890',
        title: 'A. Lin',
      );
      final before = f.session.cacheEpoch;
      f.rotateSearch = true;
      final search = f.session.api.searchCatalog(q: 'rotate');
      await t.pumpAndSettle();
      await search;
      expect(f.session.cacheEpoch, before + 1);
      expect(campusVisits(f.session, 'west').single.title, 'A. Lin');
      expect(find.byType(InputChip), findsOneWidget);
      f.session.clearSensitive();
      await t.pumpAndSettle();
      expect(campusVisits(f.session, 'west'), isEmpty);
      expect(find.byType(InputChip), findsNothing);
    },
  );

  for (final fromCompare in [false, true]) {
    testWidgets(
      'clearing recent courses from ${fromCompare ? "compare" : "history"} preserves teacher visits',
      (t) async {
        final f = AcademicFixture()..hasRecent = true;
        await f.open(
          t,
          fromCompare ? '/compare?school=west&kind=course' : '/recentCourses',
        );
        for (final kind in ['teacher', 'course']) {
          recordCampusVisit(
            f.session,
            school: 'west',
            kind: kind,
            code: '1234567890',
            title: kind,
          );
        }
        if (fromCompare) {
          await tap(t, find.text(tr(t, 'compare.recentCourses')));
        }
        await tap(t, find.text(tr(t, 'compare.clearRecent')));
        await tap(t, find.text(tr(t, 'common.confirm')));
        expect(
          f.requests('/recent-courses').where((r) => r.method == 'DELETE'),
          hasLength(1),
        );
        expect(campusVisits(f.session, 'west').single.kind, 'teacher');
        expect(find.text(tr(t, 'compare.clearRecent')), findsNothing);
      },
    );
  }

  testWidgets('a slow visit receipt never delays or replaces course details', (
    t,
  ) async {
    final pending = StreamController<Uint8List>();
    final f = AcademicFixture()..pendingVisit = pending;
    await f.open(t, '/subject?kind=course&school=east&code=1234567891');
    expect(f.requests('/visit'), hasLength(1));
    expect(campusVisits(f.session, 'west').single.title, 'Linear Algebra');
    expect(find.text('Linear Algebra'), findsWidgets);
    pending.add(Uint8List.fromList('{}'.codeUnits));
    unawaited(pending.close());
    await t.pumpAndSettle();
    expect(find.text('Linear Algebra'), findsWidgets);
    expect(find.byType(ShErrorCard), findsNothing);
    expect(find.byType(SnackBar), findsNothing);
    expect(f.requests('/catalog/courses/1234567891'), hasLength(1));
  });

  for (final challenge in [false, true]) {
    testWidgets(
      'a forbidden visit preserves the course (challenge: $challenge)',
      (t) async {
        final f = AcademicFixture()
          ..denyVisit = true
          ..challengeVisit = challenge;
        var challenges = 0;
        await f.mount(
          t,
          extensions: [
            StuHelperNativeExtension(
              id: 'visit-test',
              onChallenge: (_, _) async {
                challenges++;
                return false;
              },
            ),
          ],
        );
        final before = f.session.denialEpoch;
        final checks = f.requests('/auth/session').length;
        f.router(t).go('/subject?kind=course&school=east&code=1234567891');
        await t.pumpAndSettle();
        final visit = f.requests('/visit').single;
        expect(visit.method, 'POST');
        expect(visit.path, endsWith('/west/courses/1234567890/visit'));
        expect(challenges, 0);
        expect(f.session.denialEpoch, before);
        expect(f.requests('/auth/session'), hasLength(checks));
        expect(find.text('Linear Algebra'), findsWidgets);
        expect(find.text(tr(t, 'common.retry')), findsNothing);
        expect(find.byType(ShErrorCard), findsNothing);
        f.router(t).go('/campus');
        await t.pumpAndSettle();
        expect(visit.cancelToken?.isCancelled, isTrue);
        expect(f.requests('/visit'), hasLength(1));
      },
    );
  }

  testWidgets('a visit still rotates an expired token and retries once', (
    t,
  ) async {
    final f = AcademicFixture()..rotateVisit = true;
    await f.mount(t);
    final refreshes = f.requests('/tokens/refresh').length;
    final before = f.session.denialEpoch;
    f.router(t).go('/subject?kind=course&school=east&code=1234567891');
    await t.pumpAndSettle();
    expect(f.requests('/tokens/refresh'), hasLength(refreshes + 1));
    expect(f.requests('/visit'), hasLength(2));
    expect(f.session.denialEpoch, before);
    expect(find.text('Linear Algebra'), findsWidgets);
    expect(find.text(tr(t, 'common.retry')), findsNothing);
  });

  testWidgets('leaving a course cancels a pending visit', (t) async {
    final pending = StreamController<Uint8List>();
    final f = AcademicFixture()..pendingVisit = pending;
    await f.open(t, '/subject?kind=course&school=east&code=1234567891');
    final visit = f.requests('/visit').single;
    expect(visit.cancelToken?.isCancelled, isFalse);
    f.router(t).go('/campus');
    await t.pumpAndSettle();
    expect(visit.cancelToken?.isCancelled, isTrue);
    unawaited(pending.close());
    await t.pumpAndSettle();
    expect(find.byType(ShErrorCard), findsNothing);
  });

  for (final path in [
    '/subject?school=east&kind=teacher&code=2234567890',
    '/teacherHomepage?school=west&id=teacher',
  ]) {
    testWidgets('teacher photo survives picking and submits once from $path', (
      t,
    ) async {
      final picker = PendingPicker();
      final f = AcademicFixture()
        ..manageHomepage = true
        ..picker = picker;
      await f.open(t, path);
      await tap(t, find.text(tr(t, 'teacherHomepage.manageSelf')));
      await t.enterText(
        find.descendant(
          of: find.widgetWithText(Input, tr(t, 'teacherHomepage.reason')),
          matching: find.byType(TextFormField),
        ),
        'Update photo',
      );
      await tap(
        t,
        find.text(tr(t, 'teacherHomepage.uploadPhoto')),
        pending: true,
      );
      expect(picker.requestedImage, isTrue);
      final s = f.session;
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      expect(s.foreground.value, isFalse);
      expect(s.inSystemPicker, isTrue);
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pump();
      await t.pump(const Duration(milliseconds: 100));
      expect(s.foreground.value, isTrue);
      picker.select();
      await t.pumpAndSettle();
      expect(find.text('portrait.png'), findsOneWidget);
      final upload = f.requests('/media/uploads').single;
      expect(upload.uri.queryParameters, {'school': 'west'});
      expect(upload.data, containsPair('purpose', 'teacher_homepage_image'));
      await tap(t, find.text(tr(t, 'teacherHomepage.submitRequest')));
      final submitted = f
          .requests('/homepage/requests')
          .where((o) => o.method == 'POST')
          .single;
      expect(
        submitted.path,
        endsWith('/west/teachers/2234567890/homepage/requests'),
      );
      expect(submitted.data, containsPair('photo_asset_id', 'photo-asset'));
      expect(submitted.data, containsPair('reason', 'Update photo'));
      expect(find.text('photo-receipt'), findsOneWidget);
      await tap(t, find.text(tr(t, 'common.close')));
      expect(find.text(tr(t, 'common.retry')), findsNothing);
      expect(find.text(tr(t, 'teacherHomepage.manageSelf')), findsOneWidget);
      expect(f.requests('/homepage'), hasLength(2));
    });
  }

  for (final denial in [true, false]) {
    testWidgets(
      'a teacher draft cannot survive ${denial ? "refusal" : "a school switch"}',
      (t) async {
        final picker = PendingPicker();
        final f = AcademicFixture()
          ..manageHomepage = true
          ..picker = picker;
        await f.open(t, '/teacherHomepage?school=west&id=teacher');
        await tap(t, find.text(tr(t, 'teacherHomepage.manageSelf')));
        await tap(
          t,
          find.text(tr(t, 'teacherHomepage.uploadPhoto')),
          pending: true,
        );
        picker.select();
        await t.pumpAndSettle();
        expect(find.text('portrait.png'), findsOneWidget);
        if (denial) {
          f.session.http.invalidateAuthorization();
        } else {
          f.session.http.changeSchool('west');
        }
        await t.pumpAndSettle();
        expect(find.text('portrait.png'), findsNothing);
        expect(find.text(tr(t, 'teacherHomepage.submitRequest')), findsNothing);
        expect(
          f.requests('/homepage/requests').where((o) => o.method == 'POST'),
          isEmpty,
        );
      },
    );
  }

  for (final (kind, requested, canonical, title) in [
    ('teacher', '2234567891', '2234567890', 'A. Lin'),
    ('course', '1234567891', '1234567890', 'Linear Algebra'),
  ]) {
    testWidgets('records the canonical $kind under the resolved school only', (
      t,
    ) async {
      final f = AcademicFixture();
      await f.open(t, '/subject?kind=$kind&school=east&code=$requested');
      expect(campusVisits(f.session, 'east'), isEmpty);
      expect(campusVisits(f.session, 'west'), [
        (school: 'west', kind: kind, code: canonical, title: title),
      ]);
    });
  }
  testWidgets('missing course cannot create a campus visit', (t) async {
    final f = AcademicFixture();
    await f.open(t, '/subject?kind=course&school=east&code=1000000001');
    expect(campusVisits(f.session, 'east'), isEmpty);
    expect(campusVisits(f.session, 'west'), isEmpty);
  });
  testWidgets('course filters are lazy, school scoped and clearable', (
    t,
  ) async {
    final f = AcademicFixture();
    await f.open(t, '/courses');
    expect(f.requests('/schools/east'), isEmpty);
    await tap(t, find.byType(ShFilterButton));
    expect(f.requests('/schools/east'), hasLength(1));
    await tap(t, find.text(tr(t, 'common.all')).first);
    await tap(t, find.text('Sciences').last);
    await tap(t, find.text(tr(t, 'common.applyFilters')));
    expect(find.widgetWithText(InputChip, 'Sciences'), findsOneWidget);
    expect(
      f.requests('/east/courses').last.uri.queryParameters['department_id'],
      'd',
    );
    await tap(t, find.byType(ShFilterButton));
    await tap(t, find.text(tr(t, 'common.clearFilters')));
    await tap(t, find.text(tr(t, 'common.applyFilters')));
    expect(find.byType(InputChip), findsNothing);
    expect(
      f
          .requests('/east/courses')
          .last
          .uri
          .queryParameters
          .containsKey('department_id'),
      isFalse,
    );
  });
  testWidgets('review operations stay hidden without the capability', (
    t,
  ) async {
    final f = AcademicFixture()..capabilities.remove('reviews');
    await f.open(t, '/subject?school=east&kind=teacher&code=2234567890');
    expect(f.requests('/west/reviews/summary'), isEmpty);
    expect(
      find.text(tr(t, 'academic.subject.teacherCourseReviews')),
      findsNothing,
    );
    expect(find.text(tr(t, 'compare.open')), findsNothing);
    expect(find.text(tr(t, 'academic.subject.writeMentor')), findsNothing);
  });
  testWidgets(
    'restoring a saved draft replaces the body without writing again',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/editor?school=east&draft=a');
      await tap(t, find.text(tr(t, 'academic.editor.saveDraft')));
      await tap(t, find.text(tr(t, 'academic.editor.loadLatest')));
      await tap(t, find.text(tr(t, 'academic.editor.useLatest')));
      expect(find.text('Remote'), findsOneWidget);
      expect(find.text('Original'), findsNothing);
      expect(
        f.requests('/review-drafts/a').where((r) => r.method == 'PATCH'),
        hasLength(1),
      );
    },
  );
  testWidgets(
    'teaching and mentor feeds follow resolved teacher school, including term filters',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/subject?school=east&kind=teacher&code=2234567890');
      expect(find.textContaining('Computing'), findsOneWidget);
      expect(find.textContaining('PhD'), findsOneWidget);
      expect(
        find.textContaining(
          "${tr(t, 'teacherHomepage.supervisors.masters')} · 博士生导师",
        ),
        findsOneWidget,
      );
      expect(find.textContaining('teacherHomepage.supervisors.'), findsNothing);
      await t.drag(find.byType(CustomScrollView), const Offset(0, -430));
      await t.pumpAndSettle();
      expect(find.text(tr(t, 'browse.trendByTerm')), findsOneWidget);
      t
          .widget<CustomScrollView>(find.byType(CustomScrollView))
          .controller!
          .jumpTo(0);
      await t.pumpAndSettle();
      await tap(t, find.text(tr(t, 'academic.subject.teacherCourseReviews')));
      expect(f.requests('/west/reviews/composer'), isEmpty);
      expect(f.requests('/west/reviews').last.uri.queryParameters, {
        'target_kind': 'course',
        'kind': 'course',
        'teacher_id': 'teacher',
        'sort': 'votes',
      });
      await tap(t, find.text(tr(t, 'common.all')).first);
      await tap(t, find.text('Spring').last);
      expect(
        f.requests('/west/reviews').last.uri.queryParameters['term_id'],
        'term',
      );
      await tap(t, find.text(tr(t, 'academic.replies.title')));
      expect(
        f.requests('/west/reviews').last.uri.queryParameters['sort'],
        'replies',
      );
      await tap(t, find.text(tr(t, 'academic.subject.mentorReviews')));
      expect(f.requests('/west/reviews').last.uri.queryParameters, {
        'kind': 'mentor',
        'target_kind': 'teacher',
        'target_id': 'teacher',
        'sort': 'votes',
      });
    },
  );
  testWidgets(
    'comparison switches between teachers and courses and compares term samples',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/compare?school=west&kind=teacher&id=teacher&name=Lin');
      expect(
        f
            .requests('/west/reviews/summaries')
            .single
            .uri
            .queryParameters['target_kind'],
        'teacher',
      );
      expect(find.textContaining('1.65'), findsNothing);
      await tap(t, find.text(tr(t, 'compare.rangeAll')));
      await tap(t, find.text('Spring').last);
      expect(
        find.text(
          t.element(find.byType(ShPageScaffold).first).tr(
            'academic.stats.reviews',
            {'count': 4},
          ),
        ),
        findsOneWidget,
      );
      await tap(t, find.text(tr(t, 'nav.courses')));
      expect(find.byType(DataTable), findsNothing);
      await tap(t, find.text(tr(t, 'nav.teachers')));
      expect(find.byType(DataTable), findsOneWidget);
    },
  );
  testWidgets(
    'search grants, filters, and Unicode truncation are applied before sending',
    (t) async {
      final f = AcademicFixture()..capabilities.remove('reviews');
      await f.open(
        t,
        '/search?q=${Uri.encodeComponent('𠮷' * 204)}&kind=teacher',
      );
      final params = f.requests('/search').last.uri.queryParameters;
      expect(params['q']!.runes.length, 200);
      expect(params['kind'], 'teacher');
      expect(find.text(tr(t, 'search.kinds.review')), findsNothing);
    },
  );
  testWidgets(
    'my votes expose the review and the specific withdrawal command',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/reviewVotes');
      expect(find.text(tr(t, 'search.votes.cancel')), findsOneWidget);
      expect(find.text('1000000001'), findsOneWidget);
      expect(find.textContaining(tr(t, 'search.votes.up')), findsOneWidget);
    },
  );
  testWidgets(
    'editor asks before discarding changed text but not restored text',
    (t) async {
      final f = AcademicFixture();
      await f.mount(t);
      unawaited(f.router(t).push<void>('/editor?school=east&draft=a'));
      await t.pumpAndSettle();
      final field = find.widgetWithText(TextFormField, 'Original');
      await t.enterText(field, 'Unsaved');
      await t.pump();
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.text(tr(t, 'common.leaveUnsaved')), findsOneWidget);
      await tap(t, find.text(tr(t, 'common.cancel')));
      await t.enterText(
        find.widgetWithText(TextFormField, 'Unsaved'),
        'Original',
      );
      await t.pump();
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.text(tr(t, 'common.leaveUnsaved')), findsNothing);
      expect(find.byType(TextFormField), findsNothing);
      expect(f.requests('/review-drafts/a').single.method, 'GET');
    },
  );

  testWidgets(
    'conflict shows server text and local text without auto-overwriting',
    (t) async {
      final f = AcademicFixture();
      await f.open(t, '/editor?school=east&draft=a');
      await tap(t, find.text(tr(t, 'academic.editor.saveDraft')));
      expect(find.text(tr(t, 'academic.editor.conflict')), findsOneWidget);
      await tap(t, find.text(tr(t, 'academic.editor.loadLatest')));
      expect(find.text('Original'), findsOneWidget);
      expect(find.text('Remote'), findsOneWidget);
      await tap(t, find.text(tr(t, 'academic.editor.keepMine')));
      await tap(t, find.text(tr(t, 'academic.editor.saveDraft')));
      final writes = f
          .requests('/review-drafts/a')
          .where((r) => r.method == 'PATCH')
          .toList();
      expect(writes.map((r) => r.data['expected_revision']), [1, 2]);
      expect(writes.last.data['payload']['body'], 'Original');
    },
  );
}
