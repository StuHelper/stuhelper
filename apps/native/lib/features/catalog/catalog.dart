import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../reviews/reviews.dart';
import 'compare.dart';
import 'teacher_actions.dart';

String? targetPage(String kind) => switch (kind) {
  'school' => 'campus',
  'course' || 'teacher' => 'subject',
  'resource' => 'resource',
  'review' => 'review',
  'post' => 'post',
  'group' => 'group',
  'wiki' || 'wiki_page' => 'wikiPage',
  _ => null,
};

void openTarget(BuildContext c, String kind, String code, String school) {
  final page = targetPage(kind);
  if (page == 'wikiPage' && (school.isEmpty || !RegExp(r'^[1-9]\d{9}$').hasMatch(code))) return;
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
                    caption: [
                      item.code,
                      item.subtitle,
                    ].where((s) => s.isNotEmpty).join(' · '),
                    onTap: () => openTarget(
                      c,
                      item.kind.value,
                      item.shortCode,
                      c.school,
                    ),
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
                  if (c.school.isNotEmpty && c.session.capabilities.contains('wiki')) 'wiki',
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
              caption: [
                if (t.kind == SearchHitKind.wiki) c.tr('search.kinds.wiki'),
                t.school,
                t.shortCode ?? '',
                t.title ?? '',
              ].join(' '),
              onTap: () => openTarget(c, t.kind.value, t.shortCode ?? '', t.school),
            ),
          ),
        ]),
);

String _stripTags(String? html) => (html ?? '')
    .replaceAll(RegExp(r'<[^>]+>'), ' ')
    .replaceAll(RegExp(r'\s+'), ' ')
    .trim();

// Homepage notifications carry a teacher UUID, not a public short code.
// Without a projected school let the member choose the directory to search.
Widget teacherHomepage(BuildContext c) {
  final api = c.session.api, school = c.school, id = c.param('id');
  if (id.isEmpty) return Text(c.tr('error.not_found'));
  Widget chooseSchool() => Load(
    api.listSchools,
    (schools, _) => StackList([
      Text(c.tr('catalog.school')),
      for (final item in schools ?? const <SchoolSummary>[])
        ListTile(
          title: Text(item.name),
          onTap: () => c.pushReplacement(
            c.route('teacherHomepage', {'id': id, 'school': item.slug}),
          ),
        ),
    ]),
  );
  if (school.isEmpty) return chooseSchool();
  return Load(() => api.listSchoolTeachers(school: school, id: id), (page, _) {
    final teacher = page.items.where((t) => t.id == id).firstOrNull;
    if (teacher == null) {
      return StackList([Text(c.tr('error.not_found')), chooseSchool()]);
    }
    return StackList([
      Text(teacher.name),
      _teacherHomepageCard(c, school, teacher.shortCode),
    ]);
  });
}

Widget _teacherHomepageCard(BuildContext c, String school, String shortCode) {
  final api = c.session.api;
  var revealContacts = false;
  return StatefulBuilder(
    builder: (context, set) => Load(
      key: ValueKey('hp:$school:$shortCode:$revealContacts'),
      () => api.getTeacherHomepage(
        school: school,
        shortCode: shortCode,
        revealContacts: revealContacts ? true : null,
      ),
      (hp, reload) {
        final profile = hp.profile;
        if (!hp.canManage &&
            profile == null &&
            hp.pageVisibility ==
                TeacherHomepagePublicResponsePageVisibility.visible) {
          return const SizedBox.shrink();
        }
        return StackList([
          Text(
            c.tr('teacherHomepage.title'),
            style: Theme.of(c).textTheme.titleMedium,
          ),
          if (hp.pageVisibility ==
              TeacherHomepagePublicResponsePageVisibility.hidden)
            Text(c.tr('teacherHomepage.hiddenNotice'))
          else if (hp.pageVisibility ==
              TeacherHomepagePublicResponsePageVisibility.stopped)
            Text(c.tr('teacherHomepage.stoppedNotice'))
          else if (profile != null) ...[
            if (profile.photo case final photo?)
              Load(
                () => c.session.http.preview(photo.url, 'image/png'),
                (bytes, _) => Image.memory(
                  bytes,
                  width: 120,
                  height: 150,
                  fit: BoxFit.contain,
                ),
              ),
            Tile(
              profile.name ?? '',
              caption: [
                if (profile.unit != null && profile.unit!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.unit')}: ${profile.unit}',
                if (profile.position != null && profile.position!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.position')}: ${profile.position}',
                if (profile.discipline != null &&
                    profile.discipline!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.discipline')}: ${profile.discipline}',
                if (profile.email != null && profile.email!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.email')}: ${profile.email}',
                if (profile.phone != null && profile.phone!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.phone')}: ${profile.phone}',
                if (profile.officeLocation != null &&
                    profile.officeLocation!.isNotEmpty)
                  '${c.tr('teacherHomepage.fields.office_location')}: ${profile.officeLocation}',
                if (_stripTags(profile.biographyHtml).isNotEmpty)
                  _stripTags(profile.biographyHtml),
                if (_stripTags(profile.researchHtml).isNotEmpty)
                  _stripTags(profile.researchHtml),
              ].join('\n'),
              actions: [
                if (hp.contactsAvailable)
                  TextButton(
                    onPressed: () =>
                        set(() => revealContacts = !revealContacts),
                    child: Text(
                      c.tr(
                        revealContacts
                            ? 'teacherHomepage.hideContacts'
                            : 'teacherHomepage.revealContacts',
                      ),
                    ),
                  ),
              ],
            ),
          ],
          homepageActions(c, school, shortCode, hp, reload),
        ]);
      },
    ),
  );
}

Widget _courseOfferingsCard(
  BuildContext c,
  String school,
  String courseId,
  String shortCode,
) {
  final api = c.session.api;
  return Load(
    () async {
      final offerings =
          await api.listCourseOfferings(school: school, shortCode: shortCode) ??
          const <TermOffering>[];
      final enrollments =
          await api.listMyEnrollments(school: school) ??
          const <UserEnrollment>[];
      return (offerings: offerings, enrollments: enrollments);
    },
    (data, reload) {
      if (data.offerings.isEmpty) return const SizedBox.shrink();
      final enrolledTerms = data.enrollments
          .where((e) => e.courseId == courseId)
          .map((e) => e.termId)
          .toSet();
      return StackList([
        Text(
          c.tr('academic.offerings.title'),
          style: Theme.of(c).textTheme.titleMedium,
        ),
        for (final off in data.offerings)
          if (off.classes.isEmpty)
            Tile(
              off.termName,
              actions: [
                if (enrolledTerms.contains(off.termId))
                  Text(c.tr('academic.offerings.inSchedule'))
                else
                  Run(c.tr('academic.offerings.addToSchedule'), () async {
                    await api.createMyEnrollment(
                      idempotencyKey: nonce(),
                      body: CreateManualEnrollmentBody(
                        school: school,
                        termId: off.termId,
                        courseId: courseId,
                      ),
                    );
                    if (c.mounted) c.toast('academic.offerings.added');
                    reload();
                  }, filled: true),
              ],
            )
          else
            for (final cls in off.classes)
              Tile(
                '${off.termName} · ${cls.name}',
                caption: [
                  cls.teachers.map((t) => t.name).join(' · '),
                  for (final sc in cls.schedules)
                    [
                      sc.timeText,
                      sc.location,
                    ].where((s) => s.isNotEmpty).join(' · '),
                ].where((s) => s.isNotEmpty).join('\n'),
                actions: [
                  if (enrolledTerms.contains(off.termId))
                    Text(c.tr('academic.offerings.inSchedule'))
                  else
                    Run(c.tr('academic.offerings.addToSchedule'), () async {
                      await api.createMyEnrollment(
                        idempotencyKey: nonce(),
                        body: CreateManualEnrollmentBody(
                          school: school,
                          termId: off.termId,
                          courseId: courseId,
                          classId: cls.id,
                          teacherIds: cls.teachers.map((t) => t.id).toList(),
                        ),
                      );
                      if (c.mounted) c.toast('academic.offerings.added');
                      reload();
                    }, filled: true),
                ],
              ),
      ]);
    },
  );
}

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
          _teacherHomepageCard(c, data.school.slug, data.teacher.shortCode),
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
    () async {
      final data = await api.getCourseByShortCode(shortCode: code);
      if (c.mounted) {
        try {
          await api.recordCourseVisit(
            school: data.school.slug,
            shortCode: data.course.shortCode,
            idempotencyKey: nonce(),
          );
        } catch (_) {
          // Optional browsing history must not prevent viewing a course.
        }
      }
      return data;
    },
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
        _courseOfferingsCard(
          c,
          data.school.slug,
          data.course.id,
          data.course.shortCode,
        ),
        if (c.session.capabilities.contains('reviews')) ...[
          compareButton(c, data.school.slug, data.course.id, data.course.name),
          teacherNotes(c, data.school.slug, data.course.shortCode),
        ],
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
