part of 'schedule.dart';

Future<void> _addCourse(
  BuildContext c,
  String school,
  String term,
  VoidCallback reload,
) {
  final session = c.session;
  final opened = session.sensitive.value;
  // The sheet lives above the page. Discard the search results and the
  // selected class on the same school/session boundary as the timetable.
  return panel(
    c,
    c.tr('schedule.addTitle'),
    ValueListenableBuilder(
      valueListenable: session.sensitive,
      builder: (d, generation, child) => generation == opened
          ? child!
          : TextButton(
              onPressed: () => d.pop(),
              child: Text(d.tr('common.close')),
            ),
      child: NativeRouteBody(
        schoolScoped: true,
        sensitive: true,
        protectedContent: false,
        sliver: false,
        builder: (_) => _EnrollmentPicker(school, term, opened, reload),
      ),
    ),
  );
}

class _EnrollmentPicker extends StatefulWidget {
  const _EnrollmentPicker(this.school, this.term, this.generation, this.reload);
  final String school, term;
  final int generation;
  final VoidCallback reload;
  @override
  State<_EnrollmentPicker> createState() => _PickerState();
}

class _PickerState extends State<_EnrollmentPicker> {
  String query = '';
  CourseItem? picked;
  CourseClass? choice;
  bool writing = false;

  Future<void> enroll(CourseItem course, [CourseClass? section]) async {
    final s = context.session;
    bool current() =>
        mounted &&
        widget.generation == s.sensitive.value &&
        s.foreground.value &&
        s.member &&
        !s.closing &&
        widget.school == s.http.school;
    if (writing || !current()) return;
    writing = true;
    try {
      await s.api.createMyEnrollment(
        idempotencyKey: nonce(),
        body: CreateManualEnrollmentBody(
          school: widget.school,
          termId: widget.term,
          courseId: course.id,
          classId: section?.id,
          teacherIds: section?.teachers.map((t) => t.id).toList(),
        ),
      );
      if (!mounted || !current()) return;
      Navigator.pop(context);
      widget.reload();
    } finally {
      writing = false;
    }
  }

  @override
  Widget build(BuildContext c) {
    final selected = picked;
    final api = c.session.api;
    return StackList([
      if (selected == null) ...[
        ShSearchField(
          hint: c.tr('schedule.searchCourse'),
          initial: query,
          onSubmit: (v) {
            if (!writing) {
              setState(() => query = String.fromCharCodes(v.runes.take(128)));
            }
          },
        ),
        ChoicePages<CourseItem>(
          key: ValueKey(query),
          (cursor) async {
            final page = await api.listSchoolCourses(
              cursor: cursor,
              school: widget.school,
              q: query.isEmpty ? null : query,
              limit: 15,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (items) => StackList([
            if (items.isEmpty) Text(c.tr('browse.noMatchCourses')),
            for (final course in items)
              Tile(
                course.name,
                caption: course.courseCode,
                actions: [
                  TextButton(
                    onPressed: () {
                      if (!writing) setState(() => picked = course);
                    },
                    child: Text(c.tr('schedule.pickClass')),
                  ),
                  Run(
                    c.tr('schedule.enroll'),
                    () => enroll(course),
                    filled: true,
                  ),
                ],
              ),
          ]),
        ),
      ] else ...[
        Tile(
          selected.name,
          caption: selected.courseCode,
          actions: [
            TextButton(
              onPressed: () {
                if (writing) return;
                setState(() {
                  picked = null;
                  choice = null;
                });
              },
              child: Text(c.tr('common.back')),
            ),
          ],
        ),
        Text(c.tr('schedule.pickClass')),
        Load(
          () => api.listCourseOfferings(
            school: widget.school,
            shortCode: selected.shortCode,
            termId: widget.term,
          ),
          (offerings, _) {
            final classes = [
              for (final offering in offerings ?? const <TermOffering>[])
                if (offering.termId == widget.term &&
                    offering.courseId == selected.id)
                  ...offering.classes,
            ];
            Widget option(CourseClass? row) {
              final active = choice == row;
              return Semantics(
                selected: active,
                button: true,
                child: ShCard(
                  ShCompactRow(
                    row?.name ?? c.tr('schedule.noClass'),
                    caption: row == null
                        ? ''
                        : [
                            row.classCode,
                            ...row.teachers.map((t) => t.name),
                            for (final m in row.schedules)
                              [
                                meetingTime(c, m),
                                m.location,
                              ].where((v) => v.isNotEmpty).join(' · '),
                          ].where((v) => v.isNotEmpty).join(' · '),
                    icon: active ? ShIconName.check : null,
                    onTap: () {
                      if (!writing) setState(() => choice = row);
                    },
                  ),
                  inset: 0,
                  color: active ? c.soft : null,
                ),
              );
            }

            return StackList([
              option(null),
              for (final row in classes) option(row),
              Run(
                c.tr('schedule.enroll'),
                () => enroll(selected, choice),
                filled: true,
              ),
            ]);
          },
        ),
      ],
      TextButton(
        onPressed: () => Navigator.pop(c),
        child: Text(c.tr('common.cancel')),
      ),
    ]);
  }
}
