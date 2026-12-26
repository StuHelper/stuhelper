import '../../core/ui.dart';
import '../catalog/catalog.dart';

Widget nextClassDay(BuildContext c) => Load(
  () => c.session.api.getMyNextClassDay(school: c.school),
  (day, refresh) => Tile(
    c.tr('schedule.nextClassDay'),
    caption: day.state == NextClassDayState.available
        ? [
            '${day.date} · ${day.timeZone}',
            for (final lesson in day.items)
              [
                '${lesson.startPeriod}–${lesson.endPeriod}',
                lesson.courseName,
                lesson.location,
                ...lesson.teachers.map((t) => t.name),
              ].where((v) => v.isNotEmpty).join(' · '),
          ].join('\n')
        : c.tr(
            day.state == NextClassDayState.empty
                ? 'schedule.noUpcoming'
                : 'schedule.nextUnavailable',
          ),
    menu: IconButton(
      icon: const Icon(Icons.refresh),
      onPressed: refresh,
      tooltip: c.tr('common.refresh'),
    ),
  ),
);

Widget schedule(BuildContext c) => StackList([
  nextClassDay(c),
  for (final e in c.entries(MobileSlot.scheduleActions))
    ShCard(c.slotRow(e), inset: 0),
  _terms(c),
]);

Widget _terms(BuildContext c) {
  final api = c.session.api;
  final school = c.school;
  return Load(
    () async {
      final terms = await api.listTerms(school: school) ?? const <Term>[];
      return terms;
    },
    (terms, reloadTerms) {
      if (terms.isEmpty) {
        return StackList([Text(c.tr('schedule.empty'))]);
      }
      var selectedTerm = terms.first.id;
      var dayFilter = 0;
      return StatefulBuilder(
        builder: (context, set) => Load(
          key: ValueKey('$school:$selectedTerm'),
          () => api.getMySchedule(school: school, termId: selectedTerm),
          (resp, reloadSchedule) {
            final filtered = dayFilter == 0
                ? resp.items
                : resp.items
                      .where(
                        (item) =>
                            item.meetings.any((m) => m.weekday == dayFilter),
                      )
                      .toList();
            return StackList([
              Choice<String>(c.tr('schedule.term'), selectedTerm, {
                for (final term in terms) term.id: term.name,
              }, (v) => set(() => selectedTerm = v)),
              Choice<int>(c.tr('schedule.allDays'), dayFilter, {
                0: c.tr('schedule.allDays'),
                for (var d = 1; d <= 7; d++) d: '$d',
              }, (v) => set(() => dayFilter = v)),
              Wrap(
                spacing: 8,
                children: [
                  Run(c.tr('schedule.exportIcs'), () async {
                    await c.session.http.download(
                      '/api/v1/me/schedule/terms/$selectedTerm/calendar.ics',
                      'text/calendar',
                      c.session.files,
                    );
                    if (c.mounted) c.toast('schedule.exported');
                  }, filled: true),
                  if (!c.session.closing)
                    Run(c.tr('schedule.addCourse'), () async {
                      var query = '';
                      await panel(
                        c,
                        c.tr('schedule.addTitle'),
                        StatefulBuilder(
                          builder: (pCtx, setPanel) => StackList([
                            Input(
                              c.tr('schedule.searchCourse'),
                              (v) => setPanel(() => query = v),
                              initial: query,
                            ),
                            Load(
                              key: ValueKey('search:$query'),
                              () => api.listSchoolCourses(
                                school: school,
                                q: query.trim().isEmpty ? null : query.trim(),
                                limit: 10,
                              ),
                              (page, _) => StackList([
                                for (final course in page.items)
                                  Tile(
                                    course.name,
                                    caption: course.courseCode,
                                    actions: [
                                      Run(c.tr('schedule.enroll'), () async {
                                        await api.createMyEnrollment(
                                          idempotencyKey: nonce(),
                                          body: CreateManualEnrollmentBody(
                                            school: school,
                                            termId: selectedTerm,
                                            courseId: course.id,
                                          ),
                                        );
                                        if (pCtx.mounted) pCtx.pop();
                                        reloadSchedule();
                                      }, filled: true),
                                    ],
                                  ),
                              ]),
                            ),
                          ]),
                        ),
                      );
                    }),
                ],
              ),
              if (resp.timetable == null) Text(c.tr('schedule.noTimetable')),
              if (filtered.isEmpty)
                Text(c.tr('schedule.empty'))
              else
                for (final item in filtered)
                  Tile(
                    item.courseName,
                    caption: [
                      [
                        item.className,
                        c.tr('schedule.source.${item.enrollment.source.value}'),
                      ].where((s) => s.isNotEmpty).join(' · '),
                      for (final m in item.meetings)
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
        ),
      );
    },
  );
}
