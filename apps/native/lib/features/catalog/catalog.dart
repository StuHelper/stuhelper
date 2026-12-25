import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../reviews/reviews.dart';

void openTarget(BuildContext c, String kind, String code, String school) {
  final page = switch (kind) {
    'school' => 'campus',
    'course' || 'teacher' => 'subject',
    'resource' => 'resource',
    'review' => 'review',
    'post' => 'post',
    'group' => 'group',
    _ => null,
  };
  if (page != null) {
    c.visit(page, {'school': school, 'kind': kind, 'code': code});
  }
}

Widget catalog(BuildContext c, {bool teachers = false}) {
  final api = c.session.api;
  return Filtered(
    (q) => teachers
        ? Pages<TeacherItem>(
            (cursor) async {
              final page = await api.listSchoolTeachers(
                school: c.school,
                q: q.isEmpty ? null : q,
                cursor: cursor,
              );
              return (items: page.items, next: page.nextCursor);
            },
            (t, _) => Tile(
              t.name,
              caption: '${t.shortCode} · ${t.title}',
              onTap: () => openTarget(c, 'teacher', t.shortCode, c.school),
            ),
          )
        : Pages<CourseItem>(
            (cursor) async {
              final page = await api.listSchoolCourses(
                school: c.school,
                q: q.isEmpty ? null : q,
                cursor: cursor,
              );
              return (items: page.items, next: page.nextCursor);
            },
            (t, _) => Tile(
              t.name,
              caption: [
                t.shortCode,
                t.courseCode,
                ...t.teachers.map((e) => e.name),
              ].join(' · '),
              onTap: () => openTarget(c, 'course', t.shortCode, c.school),
            ),
          ),
  );
}

Widget search(BuildContext c) => Filtered(
  (q) => q.isEmpty
      ? StackList([
          Text(c.tr('search.typeToSearch')),
          if (c.school.isNotEmpty)
            Load(
              () => c.session.api.listPopularSearch(
                school: c.school,
                kind: ListPopularSearchKind.course,
              ),
              (pop, _) => StackList([
                Text(
                  c.tr('search.popular.title'),
                  style: Theme.of(c).textTheme.titleMedium,
                ),
                for (final item in pop.items)
                  Tile(
                    item.name,
                    caption: [item.code, item.subtitle]
                        .where((s) => s.isNotEmpty)
                        .join(' · '),
                    onTap: () =>
                        openTarget(c, item.kind.value, item.shortCode, c.school),
                  ),
              ]),
            ),
        ])
      : StackList([
          if (RegExp(r'^[1-9]\d{9}$').hasMatch(q))
            Wrap(
              children: [
                for (final kind in [
                  'course',
                  'teacher',
                  'post',
                  'resource',
                  'review',
                ])
                  TextButton(
                    onPressed: () => openTarget(c, kind, q, c.school),
                    child: Text(
                      kind == 'review'
                          ? c.tr('browse.reviews')
                          : c.tr('search.kinds.$kind'),
                    ),
                  ),
              ],
            ),
          Pages<SearchHit>(
            (cursor) async {
              final page = await c.session.api.searchCatalog(
                q: q,
                cursor: cursor,
              );
              return (items: page.items, next: page.nextCursor);
            },
            (t, _) => Tile(
              t.name,
              caption: [t.school, t.shortCode ?? '', t.title ?? ''].join(' '),
              onTap: () =>
                  openTarget(c, t.kind.value, t.shortCode ?? '', t.school),
            ),
          ),
        ]),
);

Widget subject(BuildContext c) {
  final kind = c.param('kind'), code = c.param('code'), api = c.session.api;
  Widget content(
    String name,
    String id,
    String school,
    String description,
    List<Widget> links,
  ) => StackList([
    Tile(
      name,
      caption: '$code\n$description',
      actions: [favorite(c, kind, id)],
    ),
    ...links,
    FilledButton(
      onPressed: () =>
          c.visit('editor', {'school': school, 'kind': kind, 'id': id}),
      child: Text(c.tr('academic.launcher.write')),
    ),
    reviewList(c, school: school, kind: kind, id: id),
  ]);
  if (kind == 'teacher') {
    return Load(
      () => api.getTeacherByShortCode(shortCode: code),
      (data, _) => content(
        data.teacher.name,
        data.teacher.id,
        data.school.slug,
        [
          data.department?.name,
          data.teacher.title,
          data.teacher.bio,
        ].whereType<String>().join(' · '),
        [
          for (final course in data.courses)
            ListTile(
              title: Text(course.name),
              onTap: () =>
                  openTarget(c, 'course', course.shortCode, data.school.slug),
            ),
        ],
      ),
    );
  }
  return Load(
    () => api.getCourseByShortCode(shortCode: code),
    (data, _) => content(
      data.course.name,
      data.course.id,
      data.school.slug,
      [
        data.course.courseCode,
        data.category?.name,
        data.department?.name,
        data.course.description,
      ].whereType<String>().join(' · '),
      [
        Load(
          () => api.listCourseTeacherNotes(
            school: data.school.slug,
            shortCode: data.course.shortCode,
          ),
          (notes, _) => notes.items.isEmpty
              ? const SizedBox.shrink()
              : StackList([
                  Text(
                    c.tr('academic.teacherNotes.title'),
                    style: Theme.of(c).textTheme.titleMedium,
                  ),
                  for (final note in notes.items)
                    Tile(
                      note.teacherName,
                      caption: [
                        note.assessment,
                        note.referencesText,
                        note.officeHours,
                      ].where((s) => s.isNotEmpty).join('\n'),
                    ),
                ]),
        ),
        for (final teacher in data.teachers)
          ListTile(
            title: Text(teacher.name),
            onTap: () =>
                openTarget(c, 'teacher', teacher.shortCode, data.school.slug),
          ),
      ],
    ),
  );
}
