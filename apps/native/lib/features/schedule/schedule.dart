import 'package:intl/intl.dart';
import 'package:timezone/data/latest.dart' as data;
import 'package:timezone/timezone.dart' as tz;

import '../../core/ui.dart';
import '../catalog/catalog.dart';

String _dayCaption(BuildContext c, NextClassDay day) {
  if (day.state == NextClassDayState.empty) return c.tr('schedule.noUpcoming');
  if (day.state != NextClassDayState.available || day.date == null) {
    return c.tr('schedule.nextUnavailable');
  }
  final locale = Localizations.localeOf(c).toString();
  if (!tz.timeZoneDatabase.isInitialized) data.initializeTimeZones();
  final zone = tz.getLocation(day.timeZone);
  final clock = DateFormat.Hm(locale);
  String time(DateTime instant) =>
      clock.format(tz.TZDateTime.from(instant, zone));
  return [
    DateFormat.MMMEd(locale).format(DateTime.parse(day.date!)),
    for (final lesson in day.items)
      [
        '${time(lesson.startsAt)}–${time(lesson.endsAt)}',
        c.tr('schedule.periodsRange', {
          'start': lesson.startPeriod,
          'end': lesson.endPeriod,
        }),
        lesson.courseName,
        lesson.location,
        ...lesson.teachers.map((t) => t.name),
      ].where((v) => v.isNotEmpty).join(' · '),
  ].join('\n');
}

Widget schedule(BuildContext c) => Load(
  () => c.session.api.getMyNextClassDay(school: c.school),
  (day, refresh) => StackList([
    Tile(
      c.tr('schedule.nextClassDay'),
      caption: _dayCaption(c, day),
      menu: IconButton(
        icon: const Icon(Icons.refresh),
        onPressed: refresh,
        tooltip: c.tr('common.refresh'),
      ),
    ),
    for (final e in c.entries(MobileSlot.scheduleActions))
      ShCard(c.slotRow(e), inset: 0),
    _terms(c),
  ]),
);

Widget _terms(BuildContext c) {
  final api = c.session.api;
  final school = c.school;
  return Load(() => api.listTerms(school: school), (terms, _) {
    if (terms == null || terms.isEmpty) {
      return Text(c.tr('common.empty'));
    }
    return _Week(school, terms);
  });
}

class _Week extends StatefulWidget {
  const _Week(this.school, this.terms);
  final String school;
  final List<Term> terms;

  @override
  State<_Week> createState() => _WeekState();
}

class _WeekState extends State<_Week> {
  late String selectedTerm = widget.terms.first.id;
  int dayFilter = 0;

  @override
  Widget build(BuildContext c) {
    final school = widget.school;
    final api = c.session.api;
    return Load(
      key: ValueKey('$school:$selectedTerm'),
      () => api.getMySchedule(school: school, termId: selectedTerm),
      (resp, reloadSchedule) {
        final weekday = DateFormat.E(Localizations.localeOf(c).toString());
        final filtered = dayFilter == 0
            ? resp.items
            : resp.items
                  .where(
                    (item) => item.meetings.any((m) => m.weekday == dayFilter),
                  )
                  .toList();
        return StackList([
          Semantics(
            label: c.tr('schedule.term'),
            child: ShPillBar(
              {for (final term in widget.terms) term.id: term.name},
              selectedTerm,
              (v) => setState(() => selectedTerm = v),
            ),
          ),
          Semantics(
            label: c.tr('schedule.weekdayFilter'),
            child: ShPillBar(
              {
                '0': c.tr('schedule.allDays'),
                // 1 January 2024 was Monday. Keep ISO keys in every locale.
                for (var d = 1; d <= 7; d++)
                  '$d': weekday.format(DateTime.utc(2024, 1, d)),
              },
              '$dayFilter',
              (v) => setState(() => dayFilter = int.parse(v)),
            ),
          ),
          Wrap(
            spacing: 8,
            children: [
              if (resp.timetable != null)
                Run(c.tr('schedule.exportIcs'), () async {
                  await c.session.http.download(
                    '/api/v1/me/schedule/terms/$selectedTerm/calendar.ics',
                    'text/calendar',
                    c.session.files,
                  );
                  if (c.mounted) c.toast('schedule.exported');
                }, filled: true),
              if (!c.session.closing)
                Run(
                  c.tr('schedule.addCourse'),
                  () => _addCourse(c, school, selectedTerm, reloadSchedule),
                ),
            ],
          ),
          if (resp.timetable == null) Text(c.tr('schedule.noTimetable')),
          if (filtered.isEmpty)
            Text(c.tr(dayFilter == 0 ? 'schedule.empty' : 'common.empty'))
          else
            for (final item in filtered)
              Tile(
                item.courseName,
                key: ValueKey(item.enrollment.id),
                caption: [
                  [
                    item.className,
                    c.tr('schedule.source.${item.enrollment.source.value}'),
                  ].where((s) => s.isNotEmpty).join(' · '),
                  for (final m in item.meetings)
                    if (dayFilter == 0 || m.weekday == dayFilter)
                      [
                        m.timeText,
                        m.location,
                      ].where((s) => s.isNotEmpty).join(' · '),
                ].where((s) => s.isNotEmpty).join('\n'),
                onTap: () =>
                    openTarget(c, 'course', item.courseShortCode, school),
                actions: [
                  if (item.enrollment.source == UserEnrollmentSource.manual)
                    Run(c.tr('schedule.drop'), () async {
                      await api.deleteMyEnrollment(id: item.enrollment.id);
                      reloadSchedule();
                    }),
                ],
              ),
        ]);
      },
    );
  }
}

Future<void> _addCourse(
  BuildContext c,
  String school,
  String term,
  VoidCallback reload,
) {
  final session = c.session, api = session.api;
  final opened = session.sensitive.value;
  // A modal is outside the page's route body. Keep the opening school and
  // invalidate the entire picker together with the underlying schedule.
  return panel(
    c,
    c.tr('schedule.addTitle'),
    ValueListenableBuilder(
      valueListenable: session.sensitive,
      builder: (sheet, generation, child) => generation == opened
          ? child!
          : TextButton(
              onPressed: () => sheet.pop(),
              child: Text(sheet.tr('common.close')),
            ),
      child: NativeRouteBody(
        schoolScoped: true,
        sensitive: true,
        protectedContent: false,
        sliver: false,
        builder: (sheet) => Filtered.form(
          hint: sheet.tr('schedule.searchCourse'),
          (query) => Load(
            () => api.listSchoolCourses(
              school: school,
              q: query.isEmpty ? null : query,
              limit: 10,
            ),
            (page, _) => StackList([
              for (final course in page.items)
                Tile(
                  course.name,
                  caption: course.courseCode,
                  actions: [
                    Run(sheet.tr('schedule.enroll'), () async {
                      await api.createMyEnrollment(
                        idempotencyKey: nonce(),
                        body: CreateManualEnrollmentBody(
                          school: school,
                          termId: term,
                          courseId: course.id,
                        ),
                      );
                      if (!sheet.mounted || opened != session.sensitive.value) {
                        return;
                      }
                      sheet.pop();
                      reload();
                    }, filled: true),
                  ],
                ),
            ]),
          ),
        ),
      ),
    ),
  );
}
