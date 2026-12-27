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
        'school': testSchool('west')..remove('campuses'),
        'teachers': <Object>[],
        'course': course(0)
          ..remove('teachers')
          ..remove('teacher_ids')
          ..remove('review_count')
          ..remove('recommendation'),
      });
    }
    if (p.endsWith('/visit')) return ok({'course_id': 'course-0'});
    if (p.endsWith('/offerings') || p.endsWith('/enrollments')) {
      return ok(<Object>[]);
    }
    if (p.endsWith('/teacher-notes')) {
      return ok({'can_edit': false, 'items': <Object>[]});
    }
    if (p.contains('/catalog/teachers/')) {
      return ok({
        'school': testSchool('west')..remove('campuses'),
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
    if (p.endsWith('/homepage')) {
      return ok({
        'teacher_id': 'teacher',
        'teacher_short_code': '2234567890',
        'can_manage': false,
        'page_visibility': 'visible',
        'contacts_available': false,
        'contacts_revealed': false,
        'profile': {
          'name': 'Prof',
          'degree': 'PhD',
          'supervisors': ['masters'],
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
    if (p.endsWith('/summary')) return ok(summary);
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
    if (p.endsWith('/search') ||
        p.endsWith('/reviews') ||
        p.endsWith('/popular')) {
      return ok({'items': <Object>[], 'next_cursor': ''});
    }
    if (p.endsWith('/recent-courses')) return ok(<Object>[]);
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
Future<void> tap(WidgetTester t, Finder f) async {
  await t.ensureVisible(f.first);
  await t.pumpAndSettle();
  await t.tap(f.first);
  await t.pumpAndSettle();
}

void main() {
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
    await tap(t, find.byTooltip(tr(t, 'common.filters')));
    expect(f.requests('/schools/east'), hasLength(1));
    await tap(t, find.text(tr(t, 'common.all')).first);
    await tap(t, find.text('Sciences').last);
    expect(
      f.requests('/east/courses').last.uri.queryParameters['department_id'],
      'd',
    );
    await tap(t, find.text(tr(t, 'common.clearFilters')));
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
      expect(find.text(tr(t, 'browse.trendByTerm')), findsOneWidget);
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
