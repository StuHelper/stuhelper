import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../reviews/reviews.dart';
import 'compare.dart';
import '../resources/resources.dart';
import 'teacher_actions.dart';

String? targetPage(String kind) => switch (kind) {
  'school' => 'campus',
  'course' || 'teacher' => 'subject',
  'resource' => 'resource',
  'review' => 'review',
  'post' => 'post',
  'group' => 'group',
  _ => null,
};

void openTarget(BuildContext c, String kind, String code, String school) {
  if (kind == 'school') {
    _openSchool(c, school);
    return;
  }
  final page = targetPage(kind);
  if (page != null) {
    c.visit(page, {'school': school, 'kind': kind, 'code': code});
  }
}

Future<void> _openSchool(BuildContext c, String slug) async {
  final s = c.session;
  try {
    if (s.schools.isEmpty) await s.loadSchools();
    if (!c.mounted) return;
    await s.chooseSchool(slug);
    if (c.mounted) c.go('/campus');
  } catch (e) {
    if (c.mounted) c.toast(problemKey(e));
  }
}

Widget catalog(BuildContext c, {bool teachers = false}) => Filtered(
  (q) => directoryRows(c, teachers: teachers, query: q),
  initial: c.param('q'),
);

String _recommendation(BuildContext c, String key) => c.tr(switch (key) {
  'strongly_recommended' => 'browse.levelStrongly',
  'recommended' => 'browse.levelRecommended',
  'average' => 'browse.levelAverage',
  'not_recommended' => 'browse.levelNotRecommended',
  _ => 'browse.noReviews',
});

Widget directoryRows(
  BuildContext c, {
  required bool teachers,
  required String query,
  String sort = 'name',
  bool pick = false,
}) {
  final api = c.session.api, school = c.school;
  void open(String kind, String code, String id) {
    if (pick) {
      c.pushReplacement(c.route('editor', {'kind': kind, 'id': id}));
    } else {
      openTarget(c, kind, code, school);
    }
  }

  if (teachers) {
    return Pages<TeacherItem>(
      (cursor) async {
        final page = await api.listSchoolTeachers(
          school: school,
          cursor: cursor,
          q: query.isEmpty ? null : query,
          sort: ListSchoolTeachersSort.fromJson(sort),
        );
        return (items: page.items, next: page.nextCursor);
      },
      (t, _) => ShCard(
        Column(
          children: [
            CircleAvatar(
              backgroundColor: c.soft,
              foregroundColor: c.accent,
              child: Text(t.name.characters.first),
            ),
            const SizedBox(height: 6),
            Text(
              t.name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontWeight: FontWeight.bold),
            ),
            Text(t.title, maxLines: 1, overflow: TextOverflow.ellipsis),
            Text(
              [
                _recommendation(c, t.recommendation.value),
                c.tr('browse.reviewCount', {'p0': t.reviewCount}),
              ].join(' · '),
              textAlign: TextAlign.center,
              style: TextStyle(
                fontSize: ShSharedTokens.textSm,
                color: c.secondary,
              ),
            ),
          ],
        ),
        onTap: () => open('teacher', t.shortCode, t.id),
      ),
      columns: 2,
    );
  }
  return Pages<CourseItem>(
    (cursor) async {
      final page = await api.listSchoolCourses(
        school: school,
        cursor: cursor,
        q: query.isEmpty ? null : query,
        sort: ListSchoolCoursesSort.fromJson(sort),
      );
      return (items: page.items, next: page.nextCursor);
    },
    (x, _) => ShCard(
      ShCompactRow(
        x.name,
        caption: [
          x.courseCode,
          x.shortCode,
          ...x.teachers.map((t) => t.name),
          _recommendation(c, x.recommendation.value),
          c.tr('browse.reviewCount', {'p0': x.reviewCount}),
        ].where((v) => v.isNotEmpty).join(' · '),
        onTap: () => open('course', x.shortCode, x.id),
      ),
      inset: 0,
    ),
  );
}

Widget search(BuildContext c) => Filtered(
  (q) => q.isEmpty
      ? box(
          StackList([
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
          ]),
        )
      : slivers([
          if (RegExp(r'^[1-9]\d{9}$').hasMatch(q))
            box(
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
  initial: c.param('q'),
  hint: c.tr('search.placeholderShort'),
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
                else if (!c.session.closing)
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
                  else if (!c.session.closing)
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
  ) {
    final course = kind == 'course';
    final tabs = {
      'overview': c.tr('me.overview'),
      if (c.allowed('reviews')) 'reviews': c.tr('study.reviews'),
      if (course && c.allowed('resources'))
        'resources': c.tr('browse.resourcesShort'),
      'links': c.title(course ? 'teachers' : 'courses'),
    };
    var tab = 'overview';
    return StatefulBuilder(
      builder: (_, set) => slivers([
        box(
          ShCard(
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(name, style: Theme.of(c).textTheme.titleLarge),
                Text(
                  [code, description].join(' · '),
                  style: TextStyle(color: c.secondary),
                ),
                Wrap(
                  children: [
                    if (course && !c.session.closing)
                      Run(
                        c.tr('schedule.enroll'),
                        () => panel(
                          c,
                          c.tr('academic.offerings.title'),
                          _courseOfferingsCard(c, school, id, code),
                        ),
                        filled: true,
                      ),
                    if (c.allowed('editor'))
                      TextButton(
                        onPressed: () => c.visit('editor', {
                          'id': id,
                          'kind': kind,
                          'school': school,
                        }),
                        child: Text(c.tr('compose.review')),
                      ),
                    if (course && c.allowed('compare'))
                      compareButton(c, school, id, name),
                    if (c.allowed('favorites')) favorite(c, kind, id),
                  ],
                ),
              ],
            ),
          ),
        ),
        box(ShPillBar(tabs, tab, (v) => set(() => tab = v))),
        if (tab == 'overview') ...[
          if (!course) box(_teacherHomepageCard(c, school, code)),
          if (course) box(_courseOfferingsCard(c, school, id, code)),
          if (course && c.allowed('reviews'))
            box(teacherNotes(c, school, code)),
          if (c.allowed('reviews')) box(_summary(c, school, kind, id)),
        ],
        if (tab == 'reviews') reviewList(c, school: school, kind: kind, id: id),
        if (tab == 'resources') ...[
          if (c.allowed('upload'))
            box(
              TextButton(
                onPressed: () =>
                    c.visit('upload', {'school': school, 'course': id}),
                child: Text(c.title('upload')),
              ),
            ),
          resourceRows(c, school: school, courseId: id),
        ],
        if (tab == 'links')
          box(
            links.isEmpty
                ? ShEmptyState(c.tr('common.empty'))
                : ShCard(Column(children: links), inset: 0),
          ),
      ]),
    );
  }

  if (kind == 'teacher') {
    return Load.sliver(
      () => api.getTeacherByShortCode(shortCode: code),
      (data, _) => content(
        data.teacher.name,
        data.teacher.id,
        data.school.slug,
        [
          data.department?.name,
          data.teacher.title,
          data.teacher.bio,
        ].whereType<String>().where((v) => v.isNotEmpty).join(' · '),
        [
          for (final x in data.courses)
            ShCompactRow(
              x.name,
              onTap: () =>
                  openTarget(c, 'course', x.shortCode, data.school.slug),
            ),
        ],
      ),
    );
  }
  return Load.sliver(
    () async {
      final data = await api.getCourseByShortCode(shortCode: code);
      if (c.mounted && !c.session.closing) {
        try {
          await api.recordCourseVisit(
            school: data.school.slug,
            shortCode: data.course.shortCode,
            idempotencyKey: nonce(),
          );
        } catch (e) {
          if (c.mounted) c.toast(problemKey(e));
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
        ...data.teachers.map((t) => t.name),
        data.course.description,
      ].whereType<String>().where((v) => v.isNotEmpty).join(' · '),
      [
        for (final x in data.teachers)
          ShCompactRow(
            x.name,
            onTap: () =>
                openTarget(c, 'teacher', x.shortCode, data.school.slug),
          ),
      ],
    ),
  );
}

Widget _summary(BuildContext c, String school, String kind, String id) => Load(
  () => c.session.api.getReviewSummary(
    school: school,
    targetKind: GetReviewSummaryTargetKind.fromJson(kind),
    targetId: id,
  ),
  (summary, _) => ShCard(
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (kind == 'course') ...[
          ShSectionHeader(c.tr('study.studentAssessment')),
          if (summary.assessmentMethods.isEmpty)
            Text(c.tr('browse.notEnoughData')),
          for (final method in summary.assessmentMethods.entries)
            ShCompactRow(
              c.tr('academic.assessment.methods.${method.key}'),
              trailing: Text('${method.value}'),
            ),
        ],
        ShSectionHeader(
          c.tr('academic.stats.reviews', {'count': summary.ratedCount}),
        ),
        if (summary.ratedCount > 0)
          for (final score in summary.averages.toJson().entries)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 5),
              child: Row(
                children: [
                  Expanded(
                    child: Text(c.tr('academic.ratings.${score.key}.label')),
                  ),
                  Expanded(
                    child: LinearProgressIndicator(
                      value: (score.value as num) / 5,
                      borderRadius: BorderRadius.circular(5),
                      minHeight: 6,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Text((score.value as num).toStringAsFixed(1)),
                ],
              ),
            ),
      ],
    ),
  ),
);
