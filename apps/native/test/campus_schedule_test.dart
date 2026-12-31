import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/class_day.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/campus/visits.dart';
import 'package:timezone/timezone.dart' as tz;

import 'fixture.dart';
import 'mobile_fixture.dart';
import 'transport.dart';

const _term = {
  'school_id': 'east',
  'id': 'a',
  'code': 'A',
  'name': 'Spring',
  'status': 'active',
  'revision': 1,
  'starts_on': '2099-01-05',
  'ends_on': '2099-06-30',
};
const _enrollment = {
  'id': 'manual',
  'course_id': 'course-0',
  'course_short_code': '1234567890',
  'course_code': 'M101',
  'course_name': 'Analysis',
  'class_name': 'Section A',
  'class_code': 'A',
  'school': 'east',
  'school_id': 'east',
  'term_id': 'a',
  'term_name': 'Spring',
  'teachers': [
    {'id': 't', 'name': 'Ada', 'short_code': '2234567890'},
  ],
  'teacher_ids': ['t'],
  'external_ref': '',
  'source': 'manual',
  'created_at': sampleTime,
  'updated_at': sampleTime,
};

class _Campus extends MobileFixture {
  _Campus({super.guest});
  bool removed = false;
  bool refuse = false, failDay = false;

  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    ResponseBody ok(Object? data, {int status = 200}) {
      calls.add(o);
      return response(data, status: status, cache: 'no-store');
    }

    if (failDay && path.endsWith('/next-class-day')) return ok({}, status: 503);
    if (path.endsWith('/terms')) return ok([_term]);
    if (path.endsWith('/schools/east')) {
      return ok({
        ...testSchool('east'),
        'natures': <Object>[],
        'categories': <Object>[],
        'departments': [
          {
            'id': 'math',
            'code': 'M',
            'name': 'Mathematics',
            'revision': 1,
            'status': 'active',
            'created_at': sampleTime,
            'updated_at': sampleTime,
          },
        ],
      });
    }
    if (path.endsWith('/me/schedule')) {
      if (refuse) return ok({'code': 'forbidden'}, status: 403);
      return ok({
        'timetable': {
          'school_id': 'east',
          'term_id': 'a',
          'week_one_start': '2099-01-05',
          'timezone': 'Asia/Shanghai',
          'revision': 1,
          'periods': [
            {'number': 1, 'start': '08:10', 'end': '08:55'},
            {'number': 2, 'start': '09:00', 'end': '09:50'},
          ],
        },
        'items': [
          for (final id in ['manual', 'sync', 'tbd'])
            if (id != 'manual' || !removed)
              {
                'course_name': 'Course $id',
                'course_code': 'M101',
                'course_short_code': '1234567890',
                'class_name': 'Section A',
                'enrollment': {
                  ..._enrollment,
                  'id': id,
                  if (id != 'manual') 'source': 'synced',
                },
                'meetings': [
                  {
                    'id': 'meeting-$id',
                    'revision': 1,
                    'location': 'Lab',
                    'weekday': 7,
                    'weeks': [1, 17],
                    'start_period': id == 'sync' ? 2 : 1,
                    'end_period': id == 'tbd' ? 999999 : 2,
                    'time_text': '',
                  },
                ],
              },
        ],
      });
    }
    if (path.endsWith('/offerings')) {
      return ok([
        {
          'id': 'offering',
          'course_id': 'course-0',
          'school_id': 'east',
          'status': 'active',
          'revision': 1,
          'external_ref': '',
          'term_id': 'a',
          'term_code': 'A',
          'term_name': 'Spring',
          'term_starts_on': '2099-01-05',
          'term_ends_on': '2099-06-30',
          'classes': [
            {
              'id': 'class-A',
              'class_code': 'A',
              'name': 'Lab section',
              'revision': 1,
              'status': 'active',
              'external_ref': '',
              'term_course_id': 'offering',
              'schedules': <Object>[],
              'teachers': [
                {
                  'name': 'Ada',
                  'role': 'instructor',
                  'short_code': '2234567890',
                  'id': 't',
                },
              ],
            },
          ],
        },
      ]);
    }
    if (path.endsWith('/enrollments')) return ok(_enrollment);
    if (path.endsWith('/enrollments/manual')) {
      removed = true;
      return ok(null, status: 204);
    }
    return super.handle(o);
  }

  Iterable<RequestOptions> requests(String suffix) =>
      calls.where((o) => o.uri.path.endsWith(suffix));

  Future<void> open(WidgetTester t, String route) async {
    await mount(t);
    router(t).go(route);
    await t.pumpAndSettle();
  }
}

String label(
  WidgetTester t,
  String key, [
  Map<String, Object?> args = const {},
]) => t.element(find.byType(ShPageScaffold).first).tr(key, args);

Future<void> tap(WidgetTester t, Finder target) async {
  if (target.evaluate().isEmpty) {
    await t.scrollUntilVisible(
      target,
      200,
      scrollable: find.byType(Scrollable).first,
      maxScrolls: 12,
    );
  }
  await Scrollable.ensureVisible(t.element(target), alignment: .5);
  await t.pumpAndSettle();
  await t.tap(target);
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
    'timetable initializes zones independently of a failed next class day',
    (t) async {
      final f = _Campus()..failDay = true;
      await f.mount(t);
      expect(tz.timeZoneDatabase.isInitialized, isFalse);
      f.router(t).go('/schedule');
      await t.pumpAndSettle();
      expect(f.requests('/me/schedule'), hasLength(1));
      expect(tz.timeZoneDatabase.isInitialized, isTrue);
      expect(find.text('Course manual'), findsOneWidget);
      final instant = DateTime.utc(2026, 6, 12);
      expect(classLocalTime(instant, 'Asia/Shanghai').hour, 8);
      for (final zone in ['', 'Invalid/Zone']) {
        final value = classLocalTime(instant, zone);
        expect(value, instant.toLocal());
        expect(value.isUtc, isFalse);
      }
    },
  );

  for (final width in [360.0, 390.0]) {
    testWidgets('all weekday buttons fit with Sunday selected at ${width}dp', (
      t,
    ) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(width, 800);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = _Campus();
      await f.mount(t, locale: const Locale('zh', 'CN'));
      f.router(t).go('/schedule');
      await t.pumpAndSettle();
      final bar = find.byWidgetPredicate(
        (w) => w is ShFilterChipBar && w.items.containsKey('7'),
      );
      final days = find.descendant(of: bar, matching: find.byType(TextButton));
      expect(days, findsNWidgets(8));
      void checkBounds() {
        final bounds = t.getRect(bar);
        for (var i = 0; i < 8; i++) {
          final rect = t.getRect(days.at(i));
          expect(rect.left, greaterThanOrEqualTo(bounds.left));
          expect(rect.right, lessThanOrEqualTo(bounds.right));
          expect(rect.top, t.getRect(days.first).top);
        }
      }

      checkBounds();
      await t.tap(days.last);
      await t.pumpAndSettle();
      expect(t.widget<ShFilterChipBar>(bar).value, '7');
      checkBounds();
    });
  }

  testWidgets(
    'covering a schedule keeps the selected week and loaded timetable',
    (t) async {
      final f = _Campus();
      await f.open(t, '/schedule');
      await tap(t, find.byTooltip(label(t, 'schedule.nextWeek')));
      final router = f.router(t);
      unawaited(router.push<void>('/settings'));
      await t.pumpAndSettle();
      router.pop();
      await t.pumpAndSettle();
      expect(find.text(label(t, 'schedule.week', {'week': 2})), findsOneWidget);
      expect(f.requests('/me/schedule'), hasLength(1));
    },
  );

  for (final branch in ['study', 'campus']) {
    testWidgets('legacy $branch link normalizes before switching schools', (
      t,
    ) async {
      final f = _Campus();
      await f.open(t, '/$branch/schedule');
      await tap(t, find.text('EAST University'));
      await tap(t, find.text('WEST University'));
      expect(f.router(t).state.uri.toString(), '/schedule?school=west');
      expect(find.byKey(ValueKey('tab-$branch')), findsNothing);
    });
  }

  testWidgets(
    'session visits are bounded, school scoped and discarded on denial',
    (t) async {
      final f = _Campus();
      await f.mount(t);
      for (var i = 0; i < 8; i++) {
        recordCampusVisit(
          f.session,
          school: 'east',
          kind: 'teacher',
          code: '${1234567890 + i}',
          title: 'Faculty $i',
        );
      }
      recordCampusVisit(
        f.session,
        school: 'east',
        kind: 'teacher',
        code: '1234567893',
        title: 'Updated',
      );
      expect(campusVisits(f.session, 'east'), hasLength(6));
      expect(campusVisits(f.session, 'east').first.title, 'Updated');
      expect(campusVisits(f.session, 'west'), isEmpty);
      f.session.clearSensitive();
      expect(campusVisits(f.session, 'east'), isEmpty);
      await t.pumpAndSettle();
    },
  );

  testWidgets(
    'guest can reach product details and only the fixed external sites',
    (t) async {
      final f = _Campus(guest: true)..capabilities.remove('open_platform');
      await f.mount(t);
      expect(f.requests('/schools/east'), isEmpty);
      await tap(t, find.text(label(t, 'mobile.allTools')));
      await tap(t, find.text(label(t, 'nav.products')));
      expect(find.text(label(t, 'portal.campus.lead')), findsOneWidget);
      for (final (name, host) in [
        ('API', 'newapi.stuhelper.com'),
        ('Store', 'store.stuhelper.org'),
      ]) {
        await tap(t, find.text(name));
        await tap(t, find.text(label(t, 'portal.visit', {'host': host})));
        expect(
          (f.session.browser as TestBrowser).opened,
          Uri.parse('https://$host'),
        );
      }
      await tap(t, find.text(label(t, 'nav.platform')));
      expect(find.text(label(t, 'portal.platform.action')), findsNothing);
      expect(f.requests('/courses'), isEmpty);
    },
  );

  testWidgets(
    'directory loads only on demand and uses the selected school and department',
    (t) async {
      final f = _Campus();
      await f.mount(t);
      expect(f.requests('/schools/east'), isEmpty);
      await tap(t, find.text(label(t, 'mobile.directory')));
      expect(f.requests('/schools/east'), hasLength(1));
      await tap(t, find.text('Mathematics'));
      expect(
        f
            .requests('/schools/east/courses')
            .last
            .uri
            .queryParameters['department_id'],
        'math',
      );
      await t.enterText(find.byType(TextField), 'Calculus');
      await t.testTextInput.receiveAction(TextInputAction.search);
      await t.pumpAndSettle();
      expect(
        f.requests('/courses').last.uri.queryParameters,
        containsPair('q', 'Calculus'),
      );
    },
  );

  testWidgets(
    'week grid preserves overlaps and unscheduled courses, list confirms only manual drops',
    (t) async {
      final f = _Campus();
      await f.open(t, '/schedule');
      expect(find.text(label(t, 'schedule.week', {'week': 1})), findsOneWidget);
      expect(find.text('08:10–09:50'), findsOneWidget);
      expect(find.text('Course manual'), findsOneWidget);
      expect(find.text('Course sync'), findsOneWidget);
      expect(find.text(label(t, 'schedule.unscheduled')), findsOneWidget);
      await tap(t, find.byTooltip(label(t, 'schedule.nextWeek')));
      expect(find.text(label(t, 'schedule.noLessonsThisWeek')), findsOneWidget);
      await tap(t, find.text(label(t, 'schedule.week', {'week': 2})));
      await tap(t, find.text(label(t, 'schedule.week', {'week': 17})));
      expect(find.text('Course sync'), findsOneWidget);
      await tap(t, find.text(label(t, 'schedule.currentWeek')));
      expect(f.requests('/me/schedule'), hasLength(1));
      await tap(t, find.text(label(t, 'schedule.viewList')));
      expect(find.textContaining('Ada'), findsNWidgets(3));
      final drop = find.text(label(t, 'schedule.drop'));
      expect(drop, findsOneWidget);
      await tap(t, drop);
      expect(
        find.text(label(t, 'schedule.dropConfirm', {'name': 'Course manual'})),
        findsOneWidget,
      );
      await tap(t, find.text(label(t, 'common.cancel')));
      expect(f.removed, isFalse);
      await tap(t, drop);
      await tap(t, find.text(label(t, 'common.confirm')));
      expect(f.removed, isTrue);
      expect(find.text('Course manual'), findsNothing);
      expect(f.requests('/me/schedule'), hasLength(2));
    },
  );

  testWidgets(
    'manual class selection posts the selected offering instructors and reloads the day',
    (t) async {
      final f = _Campus();
      await f.open(t, '/schedule');
      final before = f.requests('/next-class-day').length;
      await tap(t, find.text(label(t, 'schedule.addCourse')));
      await tap(t, find.text(label(t, 'schedule.pickClass')).first);
      expect(
        f.requests('/offerings').single.uri.queryParameters['term_id'],
        'a',
      );
      await tap(t, find.text('Lab section'));
      await tap(t, find.text(label(t, 'schedule.enroll')).first);
      expect(f.requests('/enrollments').single.data, {
        'school': 'east',
        'term_id': 'a',
        'course_id': 'course-0',
        'class_id': 'class-A',
        'teacher_ids': ['t'],
      });
      expect(f.requests('/next-class-day').length, greaterThan(before));
    },
  );

  testWidgets(
    'small RTL timetable hides on background and revalidates on resume',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 700);
      t.platformDispatcher.textScaleFactorTestValue = 1.5;
      addTearDown(() {
        t.view.resetDevicePixelRatio();
        t.view.resetPhysicalSize();
        t.platformDispatcher.clearTextScaleFactorTestValue();
      });
      final f = _Campus();
      await f.mount(t, locale: const Locale('ar', 'EG'), mode: ThemeMode.dark);
      f.router(t).go('/schedule');
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      expect(find.text('Course manual'), findsOneWidget);
      f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pumpAndSettle();
      expect(find.text('Course manual'), findsNothing);
      f.session.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(f.requests('/me/schedule'), hasLength(2));
    },
  );

  testWidgets('changing school enters a fresh schedule URI', (t) async {
    final f = _Campus();
    await f.open(t, '/schedule');
    await tap(t, find.text('EAST University'));
    await tap(t, find.text('WEST University'));
    expect(f.router(t).state.uri.toString(), '/schedule?school=west');
    expect(
      f.requests('/me/schedule').last.uri.queryParameters['school'],
      'west',
    );
  });

  testWidgets('denied schedule never exposes export or management actions', (
    t,
  ) async {
    final f = _Campus()..refuse = true;
    await f.open(t, '/schedule');
    expect(find.text(label(t, 'schedule.exportIcs')), findsNothing);
    expect(find.text(label(t, 'schedule.addCourse')), findsNothing);
    expect(f.requests('/me/schedule'), hasLength(1));
  });
}
