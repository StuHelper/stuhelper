import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../reviews/reviews.dart';
import '../resources/resources.dart';
import 'compare.dart';
import 'rating_display.dart';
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
  if (kind == 'school') {
    _openSchool(c, school);
    return;
  }
  final page = targetPage(kind);
  if (page == 'wikiPage' &&
      (school.isEmpty || !RegExp(r'^[1-9]\d{9}$').hasMatch(code))) {
    return;
  }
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

String _directoryRating(BuildContext c, int count, String recommendation) {
  if (count == 0) return c.tr('browse.noReviews');
  final reviews = c.tr('browse.reviewCount', {'p0': count});
  final label = switch (recommendation) {
    'strongly_recommended' => 'browse.levelStrongly',
    'recommended' => 'browse.levelRecommended',
    'average' => 'browse.levelAverage',
    'not_recommended' => 'browse.levelNotRecommended',
    _ => null,
  };
  return label == null ? reviews : '${c.tr(label)} · $reviews';
}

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
              _directoryRating(c, t.reviewCount, t.recommendation.value),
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
          _directoryRating(c, x.reviewCount, x.recommendation.value),
          ...x.teachers.map((t) => t.name),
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
                    if (c.school.isNotEmpty && c.allowed('wikiPage')) 'wiki',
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
              caption: [
                if (t.kind == SearchHitKind.wiki) c.tr('search.kinds.wiki'),
                t.school,
                t.shortCode ?? '',
                t.title ?? '',
              ].join(' '),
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

// A standalone homepage lookup needs a school to resolve the teacher ID.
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
  final protect =
      c.findAncestorWidgetOfExactType<NativeRouteBody>()?.protectedContent ==
      true;
  Widget profileBody(Widget body) =>
      protect ? ProtectedContentScope(child: body) : body;
  var revealContacts = false;
  return StatefulBuilder(
    builder: (context, set) => Load(
      protectedContent: false,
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
              ScopedPreview(
                path: photo.url,
                mime: 'image/png',
                school: school,
                revision: (profile.fetchedAt, photo.width, photo.height),
                display: (bytes, scope) => ShScopedImage(
                  scope: scope,
                  bytes: bytes,
                  purpose: DeliveryPurpose.memoryOnly,
                  maxLongEdge: shMainstreamThumbnailLongEdgePx,
                  width: 120,
                  height: 150,
                  fit: BoxFit.contain,
                ),
              ),
            profileBody(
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
      if (data.offerings.isEmpty) return Text(c.tr('academic.offerings.empty'));
      final enrolledTerms = data.enrollments
          .where((e) => e.courseId == courseId)
          .map((e) => e.termId)
          .toSet();
      List<Widget> actions(TermOffering offering, [CourseClass? section]) {
        if (enrolledTerms.contains(offering.termId)) {
          return [Text(c.tr('academic.offerings.inSchedule'))];
        }
        if (c.session.closing) return const [];
        return [
          Run(c.tr('academic.offerings.addToSchedule'), () async {
            await api.createMyEnrollment(
              idempotencyKey: nonce(),
              body: CreateManualEnrollmentBody(
                school: school,
                termId: offering.termId,
                courseId: courseId,
                classId: section?.id,
                teacherIds: section?.teachers.map((t) => t.id).toList(),
              ),
            );
            if (!c.mounted) return;
            c.toast('academic.offerings.added');
            reload();
          }, filled: true),
        ];
      }

      return StackList([
        Text(
          c.tr('academic.offerings.title'),
          style: Theme.of(c).textTheme.titleMedium,
        ),
        for (final off in data.offerings)
          if (off.classes.isEmpty)
            Tile(off.termName, actions: actions(off))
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
                actions: actions(off, cls),
              ),
      ]);
    },
  );
}

Widget subject(BuildContext c) {
  final kind = c.param('kind'), code = c.param('code'), api = c.session.api;
  if (kind != 'course' && kind != 'teacher') {
    return box(ShEmptyState(c.tr('error.not_found')));
  }
  if (kind == 'teacher') {
    return Load.sliver(
      () => api.getTeacherByShortCode(shortCode: code),
      protectedContent: false,
      (data, _) => _Subject(
        name: data.teacher.name,
        id: data.teacher.id,
        code: data.teacher.shortCode,
        school: data.school.slug,
        course: false,
        facts: [
          [
            data.teacher.shortCode,
            data.department?.name,
            data.teacher.title,
          ].whereType<String>().where((v) => v.isNotEmpty).join(' · '),
          if (data.campus case final campus?)
            '${c.tr('catalog.campus')} · ${campus.name}',
          if (data.teacher.aliases.isNotEmpty)
            '${c.tr('academic.subject.aliases')} · ${data.teacher.aliases.join(' · ')}',
          data.teacher.bio,
        ],
        links: [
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
    protectedContent: false,
    (data, _) => _Subject(
      name: data.course.name,
      id: data.course.id,
      code: data.course.shortCode,
      school: data.school.slug,
      course: true,
      facts: [
        [
          data.course.shortCode,
          data.course.courseCode,
          data.category?.name,
          data.department?.name,
        ].whereType<String>().where((v) => v.isNotEmpty).join(' · '),
        [
          if (data.course.credits case final credits?)
            c.tr('academic.subject.credits', {'credits': credits}),
          if (data.course.hours case final hours?)
            '${c.tr('academic.subject.hours')} · $hours',
        ].join(' · '),
        data.teachers.map((t) => t.name).join(' · '),
        if (data.campus case final campus?)
          '${c.tr('catalog.campus')} · ${campus.name}',
        if (data.nature case final nature?)
          '${c.tr('academic.directory.nature')} · ${nature.name}',
        if (data.course.englishName.isNotEmpty)
          '${c.tr('academic.subject.englishName')} · ${data.course.englishName}',
        if (data.course.aliases.isNotEmpty)
          '${c.tr('academic.subject.aliases')} · ${data.course.aliases.join(' · ')}',
        data.course.description,
      ],
      links: [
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

class _Subject extends StatefulWidget {
  const _Subject({
    required this.name,
    required this.id,
    required this.code,
    required this.school,
    required this.course,
    required this.facts,
    required this.links,
  });

  final String name, id, code, school;
  final bool course;
  final List<String> facts;
  final List<Widget> links;

  @override
  State<_Subject> createState() => _SubjectState();
}

class _SubjectState extends State<_Subject> {
  String tab = 'overview';
  final offerings = GlobalKey();

  Future<void> locateOfferings() async {
    if (tab != 'overview') {
      setState(() => tab = 'overview');
      await WidgetsBinding.instance.endOfFrame;
    }
    final anchor = offerings.currentContext;
    if (anchor != null && anchor.mounted) {
      await Scrollable.ensureVisible(
        anchor,
        duration: const Duration(milliseconds: 250),
        curve: ShSharedTokens.easeOut,
      );
    }
  }

  @override
  Widget build(BuildContext c) {
    final course = widget.course,
        school = widget.school,
        code = widget.code,
        id = widget.id,
        name = widget.name,
        kind = course ? 'course' : 'teacher';
    final tabs = {
      'overview': c.tr('me.overview'),
      if (c.allowed('reviews')) 'reviews': c.tr('study.reviews'),
      if (course && c.allowed('resources'))
        'resources': c.tr('browse.resourcesShort'),
      'links': c.title(course ? 'teachers' : 'courses'),
    };
    return ShPageTitle(
      title: name,
      child: slivers([
        box(
          ShCard(
            Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ProtectedContentScope(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(name, style: Theme.of(c).textTheme.titleLarge),
                      Text(
                        widget.facts.where((v) => v.isNotEmpty).join('\n'),
                        style: TextStyle(color: c.secondary),
                      ),
                    ],
                  ),
                ),
                Wrap(
                  children: [
                    if (course && !c.session.closing)
                      Run(
                        c.tr('schedule.enroll'),
                        locateOfferings,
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
        box(ShPillBar(tabs, tab, (v) => setState(() => tab = v))),
        if (course)
          SliverVisibility(
            visible: tab == 'overview',
            maintainState: true,
            sliver: box(
              KeyedSubtree(
                key: offerings,
                child: _courseOfferingsCard(c, school, id, code),
              ),
            ),
          ),
        if (tab == 'overview') ...[
          if (!course) box(_teacherHomepageCard(c, school, code)),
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
          if (widget.links.isEmpty)
            box(ShEmptyState(c.tr('common.empty')))
          else
            ProtectedContentScope.sliver(
              child: box(ShCard(Column(children: widget.links), inset: 0)),
            ),
      ]),
    );
  }
}

String reviewCountLabel(BuildContext c, ReviewSummary? summary) {
  if (summary == null) return c.tr('browse.notEnoughData');
  return summary.reviewCount == 0
      ? c.tr('browse.noReviews')
      : c.tr('academic.stats.reviews', {'count': summary.reviewCount});
}

Widget _summary(BuildContext c, String school, String kind, String id) => Load(
  () => c.session.api.getReviewSummary(
    school: school,
    targetKind: GetReviewSummaryTargetKind.fromJson(kind),
    targetId: id,
  ),
  (summary, _) {
    final levels = ratingLevels(summary);
    return ShCard(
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
          ShSectionHeader(reviewCountLabel(c, summary)),
          if (levels == null && summary.reviewCount > 0)
            Text(c.tr('academic.ratings.insufficient')),
          if (levels != null)
            for (final dimension in ratingDimensions)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 5),
                child: Row(
                  children: [
                    Expanded(
                      child: Text(c.tr('academic.ratings.$dimension.label')),
                    ),
                    Expanded(
                      child: LinearProgressIndicator(
                        value: levels[dimension]! / 5,
                        borderRadius: BorderRadius.circular(5),
                        minHeight: 6,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        c.tr(
                          'academic.ratings.$dimension.level${levels[dimension]}',
                        ),
                        textAlign: TextAlign.end,
                      ),
                    ),
                  ],
                ),
              ),
        ],
      ),
    );
  },
);
