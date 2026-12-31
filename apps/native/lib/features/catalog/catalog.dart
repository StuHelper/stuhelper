import 'dart:async';

import '../../core/ui.dart';
import '../../core/class_day.dart';
import '../../api/binary.gen.dart';
import '../legal/reading.dart' show legalBody;
import '../campus/visits.dart';
import '../favorites/favorites.dart';
import '../reviews/reviews.dart';
import '../resources/resources.dart';
import 'compare.dart';
import 'discovery.dart';
import 'rating_display.dart';
import 'rating_radar.dart';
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
      (school.isEmpty || !shortCodePattern.hasMatch(code))) {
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

Widget catalog(BuildContext c, {bool teachers = false}) =>
    CatalogDirectory(teachers: teachers);

class CourseRating extends StatelessWidget {
  const CourseRating(
    this.count,
    this.tier, {
    super.key,
    this.compact = false,
    this.preview = false,
  });
  final int count;
  final String tier;
  final bool compact, preview;
  @override
  Widget build(BuildContext c) {
    final (key, tone) = switch (count > 0 ? tier : '') {
      'strongly_recommended' => ('browse.levelStrongly', ShTone.success),
      'recommended' => ('browse.levelRecommended', ShTone.warning),
      'average' => ('browse.levelAverage', ShTone.neutral),
      'not_recommended' => ('browse.levelNotRecommended', ShTone.danger),
      _ => (count == 0 ? 'browse.noReviews' : null, ShTone.neutral),
    };
    final reviews = c.tr('browse.reviewCount', {'p0': count});
    if (compact) {
      return Container(
        decoration: BoxDecoration(
          color: c.tokens.fill,
          borderRadius: BorderRadius.circular(30),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
        child: Text(
          [if (key != null) c.tr(key), if (count > 0) reviews].join(' · '),
          textAlign: TextAlign.center,
          style: TextStyle(
            fontSize: 10.5,
            fontWeight: FontWeight.w500,
            fontFeatures: tabular,
            color: count > 0 ? c.accent : c.secondary,
          ),
        ),
      );
    }
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        if (key != null) ShMicroTag(c.tr(key), tone: tone),
        if (count > 0 && !preview)
          Text(
            reviews,
            textAlign: TextAlign.end,
            style: TextStyle(
              color: c.tokens.label2,
              fontSize: 10.5,
              fontFeatures: tabular,
            ),
          ),
      ],
    );
  }
}

class _CourseRank extends StatelessWidget {
  const _CourseRank(this.rank);
  final int rank;
  @override
  Widget build(BuildContext c) => SizedBox(
    width: 18,
    child: Text(
      '$rank',
      textAlign: TextAlign.center,
      style: TextStyle(
        fontFeatures: tabular,
        fontWeight: rank <= 3 ? FontWeight.w600 : FontWeight.w500,
        color: rank <= 3 ? c.tokens.cFlame : c.tokens.label2,
      ),
    ),
  );
}

class CourseCard extends StatelessWidget {
  const CourseCard(
    this.course,
    this.department,
    this.open, {
    super.key,
    this.rank,
    this.category,
    this.preview = false,
  });
  final CourseItem course;
  final String? department, category;
  final VoidCallback open;
  final int? rank;
  final bool preview;
  @override
  Widget build(BuildContext c) {
    final x = course;
    final meta = TextStyle(
      color: c.tokens.label2,
      fontSize: 11.5,
      height: 1.25,
      fontFeatures: tabular,
    );
    final subtitle = [
      if (!preview && x.credits != null)
        c.tr('academic.subject.credits', {'credits': x.credits}),
      if (department?.isNotEmpty == true) department!,
      if (!preview) ...x.teachers.map((t) => t.name),
      if (preview && c.allowed('reviews'))
        c.tr('browse.reviewCount', {'p0': x.reviewCount}),
    ];
    return InkWell(
      onTap: open,
      child: Container(
        constraints: const BoxConstraints(minHeight: 46),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
        child: Row(
          spacing: 7,
          children: [
            if (rank != null) _CourseRank(rank!),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    spacing: 4,
                    children: [
                      Flexible(
                        child: Text(
                          x.name,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            fontSize: 13.5,
                            fontWeight: FontWeight.w500,
                            height: 1.3,
                          ),
                        ),
                      ),
                      if (category?.isNotEmpty == true)
                        ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: MediaQuery.sizeOf(c).width * .19,
                          ),
                          child: ShMicroTag(category!),
                        ),
                    ],
                  ),
                  Row(
                    children: [
                      if (x.courseCode.isNotEmpty)
                        Flexible(
                          child: Text(
                            x.courseCode,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            textDirection: TextDirection.ltr,
                            style: meta,
                          ),
                        ),
                      if (subtitle.isNotEmpty)
                        Flexible(
                          flex: 2,
                          child: Text(
                            [
                              if (x.courseCode.isNotEmpty) '',
                              ...subtitle,
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: meta,
                          ),
                        ),
                    ],
                  ),
                ],
              ),
            ),
            if (c.allowed('reviews'))
              ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: MediaQuery.sizeOf(c).width * .30,
                ),
                child: CourseRating(
                  x.reviewCount,
                  x.recommendation.value,
                  preview: preview,
                ),
              ),
            ShIcon(ShIconName.chevronRight, size: 13, color: c.tokens.label2),
          ],
        ),
      ),
    );
  }
}

class TeacherCard extends StatelessWidget {
  const TeacherCard(this.teacher, this.department, this.open, {super.key});
  final TeacherItem teacher;
  final String? department;
  final VoidCallback open;
  @override
  Widget build(BuildContext c) {
    final t = teacher;
    final subtitle = [
      ?department,
      t.title,
    ].where((s) => s.isNotEmpty).join(' · ');
    return ShCard(
      Column(
        mainAxisSize: MainAxisSize.min,
        spacing: 3,
        children: [
          ShAvatar(
            t.name,
            size: 46,
            gradient: ShGradients.avatar(t.id.isEmpty ? t.shortCode : t.id),
          ),
          Text(
            t.name,
            textAlign: TextAlign.center,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(fontWeight: FontWeight.w500, fontSize: 13.5),
          ),
          if (subtitle.isNotEmpty)
            Text(
              subtitle,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.center,
              style: TextStyle(fontSize: 10.5, color: c.tokens.label2),
            ),
          if (c.allowed('reviews'))
            CourseRating(t.reviewCount, t.recommendation.value, compact: true),
        ],
      ),
      radius: 12,
      gap: 7,
      inset: 10,
      onTap: open,
    );
  }
}

Widget directoryRows(
  BuildContext c, {
  required bool teachers,
  required String query,
  String sort = 'name',
  bool pick = false,
  ValueChanged<int>? onTotal,
  String? campus,
  String? department,
  String? category,
  String? nature,
}) {
  final api = c.session.api, school = c.school;
  void open(String kind, String code, String id) {
    if (pick) {
      c.pushReplacement(
        c.route('editor', {'kind': kind, 'id': id, 'school': school}),
      );
    } else {
      openTarget(c, kind, code, school);
    }
  }

  if (teachers) {
    final root =
        c.findAncestorWidgetOfExactType<ShPageScaffold>()?.root != null;
    return Pages<(TeacherItem, String?)>(
      (cursor) async {
        final page = await api.listSchoolTeachers(
          campus: campus,
          departmentId: department,
          school: school,
          cursor: cursor,
          q: query.isEmpty ? null : query,
          sort: ListSchoolTeachersSort.fromJson(sort),
        );
        if (cursor == null && c.mounted) onTotal?.call(page.total);
        final names = {for (final d in page.facets.departments) d.id: d.name};
        return (
          items: [for (final t in page.items) (t, names[t.departmentId])],
          next: page.nextCursor,
        );
      },
      columns: 2,
      gridPadding: root
          ? const EdgeInsets.fromLTRB(10, 7, 10, 0)
          : const EdgeInsets.only(top: 7),
      (row, _) => TeacherCard(
        row.$1,
        row.$2,
        () => open('teacher', row.$1.shortCode, row.$1.id),
      ),
    );
  }
  return Pages<(CourseItem, String?, String?)>(
    (cursor) async {
      final page = await api.listSchoolCourses(
        campus: campus,
        departmentId: department,
        categoryId: category,
        natureId: nature,
        school: school,
        cursor: cursor,
        q: query.isEmpty ? null : query,
        sort: ListSchoolCoursesSort.fromJson(sort),
      );
      if (cursor == null && c.mounted) onTotal?.call(page.total);
      final names = {for (final d in page.facets.departments) d.id: d.name};
      return (
        items: [
          for (final x in page.items)
            (
              x,
              names[x.departmentId],
              page.facets.categories
                  .where((d) => d.id == x.categoryId)
                  .firstOrNull
                  ?.name,
            ),
        ],
        next: page.nextCursor,
      );
    },
    grouped: true,
    ranked: sort != 'reviews'
        ? null
        : (index, tile) => Row(
            children: [
              Padding(
                padding: const EdgeInsetsDirectional.only(start: 10),
                child: _CourseRank(index + 1),
              ),
              Expanded(child: tile),
            ],
          ),
    (row, _) => CourseCard(
      category: row.$3,
      row.$1,
      row.$2,
      () => open('course', row.$1.shortCode, row.$1.id),
    ),
  );
}

Widget search(BuildContext c) => const CatalogSearch();

String _stripTags(String? html) {
  if (html == null || html.trim().isEmpty) return '';
  try {
    return legalBody(html).toPlainText().trim();
  } on FormatException {
    return html.trim();
  }
}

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
  return Load(() => api.listSchoolTeachers(school: school, id: id), (
    page,
    reload,
  ) {
    final teacher = page.items.where((t) => t.id == id).firstOrNull;
    if (teacher == null) {
      return StackList([Text(c.tr('error.not_found')), chooseSchool()]);
    }
    return StackList([
      Text(teacher.name),
      _TeacherHomepageCard(school, teacher.shortCode, reload),
    ]);
  });
}

class _TeacherHomepageCard extends StatefulWidget {
  _TeacherHomepageCard(this.school, this.shortCode, this.reloadPage)
    : super(key: ValueKey((school, shortCode)));
  final String school, shortCode;
  final VoidCallback reloadPage;
  @override
  State<_TeacherHomepageCard> createState() => _TeacherHomepageCardState();
}

class _TeacherHomepageCardState extends State<_TeacherHomepageCard> {
  bool revealContacts = false;

  @override
  Widget build(BuildContext c) {
    final school = widget.school, shortCode = widget.shortCode;
    final reloadPage = widget.reloadPage;
    final api = c.session.api;
    return ValueListenableBuilder(
      valueListenable: c.session.foreground,
      builder: (ctx, foreground, _) {
        if (!foreground || !TickerMode.valuesOf(ctx).enabled) {
          return const SizedBox.shrink();
        }
        final protect =
            c
                .findAncestorWidgetOfExactType<NativeRouteBody>()
                ?.protectedContent ==
            true;
        Widget profileBody({required Widget child}) =>
            protect ? ProtectedContentScope(child: child) : child;
        String supervisorLabel(String value) => switch (value) {
          'doctoral' => c.tr('teacherHomepage.supervisors.doctoral'),
          'masters' => c.tr('teacherHomepage.supervisors.masters'),
          'postdoc' => c.tr('teacherHomepage.supervisors.postdoc'),
          _ => value,
        };
        return Load(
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
                if (profile.photo case final photo?
                    when photo.url ==
                        BinaryEndpoint.getTeacherHomepagePhoto.template
                            .replaceFirst('{school}', school)
                            .replaceFirst('{short_code}', shortCode))
                  ScopedPreview(
                    path: photo.url,
                    mime: 'image/png',
                    school: school,
                    revision: (profile.fetchedAt, photo.width, photo.height),
                    display: (bytes, scope) => ShScopedImage(
                      scope: scope,
                      bytes: bytes,
                      purpose: DeliveryPurpose.memoryOnly,
                      semanticLabel:
                          profile.name ?? c.tr('teacherHomepage.fields.photo'),
                      maxLongEdge: shMainstreamThumbnailLongEdgePx,
                      width: 120,
                      height: 150,
                      fit: BoxFit.contain,
                    ),
                  ),
                profileBody(
                  child: Tile(
                    profile.name ?? '',
                    caption: [
                      if (profile.fetchedAt case final fetched?)
                        c.tr('teacherHomepage.fetchedAt', {
                          'time': c.date(fetched),
                        }),
                      if (profile.unit != null && profile.unit!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.unit')}: ${profile.unit}',
                      if (profile.position != null &&
                          profile.position!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.position')}: ${profile.position}',
                      if (profile.discipline != null &&
                          profile.discipline!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.discipline')}: ${profile.discipline}',
                      for (final field in {
                        'education': profile.education,
                        'degree': profile.degree,
                        'hire_date': profile.hireDate,
                      }.entries)
                        if (field.value?.isNotEmpty == true)
                          "${c.tr('teacherHomepage.fields.${field.key}')} · ${field.value}",
                      for (final field in profile.extraFields)
                        '${field.label} · ${field.value}',
                      if (profile.supervisors.isNotEmpty)
                        "${c.tr('teacherHomepage.fields.supervisors')} · ${profile.supervisors.map(supervisorLabel).join(' · ')}",
                      if (hp.contactsAvailable && !hp.contactsRevealed)
                        c.tr('teacherHomepage.maskedHint'),
                      if (profile.email != null && profile.email!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.email')}: ${profile.email}',
                      if (profile.phone != null && profile.phone!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.phone')}: ${profile.phone}',
                      if (profile.officeLocation != null &&
                          profile.officeLocation!.isNotEmpty)
                        '${c.tr('teacherHomepage.fields.office_location')}: ${profile.officeLocation}',
                      if (_stripTags(profile.biographyHtml).isNotEmpty)
                        "${c.tr('teacherHomepage.fields.biography')}\n${_stripTags(profile.biographyHtml)}",
                      if (_stripTags(profile.researchHtml).isNotEmpty)
                        "${c.tr('teacherHomepage.fields.research')}\n${_stripTags(profile.researchHtml)}",
                      for (final sec in profile.sections)
                        if (_stripTags(sec.html).isNotEmpty)
                          '${sec.title}\n${_stripTags(sec.html)}',
                    ].join('\n'),
                    actions: [
                      if (profile.sourceUrl case final url? when url.isNotEmpty)
                        _homepageLink(c, url, c.tr('teacherHomepage.source')),
                      if (hp.contactsAvailable)
                        TextButton(
                          onPressed: () => setState(
                            () => revealContacts = !hp.contactsRevealed,
                          ),
                          child: Text(
                            c.tr(
                              hp.contactsRevealed
                                  ? 'teacherHomepage.hideContacts'
                                  : 'teacherHomepage.revealContacts',
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                for (final media in profile.bodyMedia)
                  if (media.assetUrl case final url?
                      when media.kind == HomepageBodyMediaItemKind.image &&
                          url.startsWith(
                            BinaryEndpoint.getTeacherHomepageBodyImage.template
                                .replaceFirst('{school}', school)
                                .replaceFirst('{short_code}', shortCode)
                                .replaceFirst('{asset_id}', ''),
                          ))
                    ExpansionTile(
                      title: Text(
                        media.title ?? c.tr('teacherHomepage.mediaTitle'),
                      ),
                      children: [
                        ScopedPreview(
                          path: url,
                          mime: 'image/png',
                          school: school,
                          revision: (profile.fetchedAt, media.id),
                          protectedContent: true,
                          display: (bytes, scope) => ShScopedImage(
                            bytes: bytes,
                            scope: scope,
                            semanticLabel: media.title,
                            purpose: DeliveryPurpose.memoryOnly,
                            maxLongEdge: shMainstreamInlineLongEdgePx,
                          ),
                        ),
                      ],
                    )
                  else if (media.linkUrl.isNotEmpty)
                    _homepageLink(
                      c,
                      media.linkUrl,
                      media.title ?? media.linkUrl,
                    ),
              ],
              homepageActions(c, school, shortCode, hp, () {
                // A picker pause can retire the card's Load. The page still
                // owns its retry callback and can read a fresh teacher.
                if (mounted) {
                  reload();
                } else {
                  reloadPage();
                }
              }),
            ]);
          },
        );
      },
    );
  }
}

Widget _homepageLink(BuildContext c, String url, String title) {
  final uri = checkedWebUri(url, allowFragment: true);
  if (uri == null) {
    return SelectableText(url);
  }
  return Run(title, () => c.session.browser.open(uri));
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
      void changed(String key) {
        if (!c.mounted) return;
        c.session.homeRefresh.value++;
        c.toast(key);
        reload();
      }

      List<Widget> actions(TermOffering offering, [CourseClass? section]) {
        final enrollment = data.enrollments
            .where(
              (e) =>
                  e.courseId == courseId &&
                  e.termId == offering.termId &&
                  e.classId == section?.id,
            )
            .firstOrNull;
        if (enrollment != null) {
          return [
            Text(c.tr('academic.offerings.inSchedule')),
            if (!c.session.closing &&
                enrollment.source == UserEnrollmentSource.manual)
              Run(c.tr('academic.offerings.removeFromSchedule'), () async {
                await api.deleteMyEnrollment(id: enrollment.id);
                changed('academic.offerings.removed');
              }),
          ];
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
            changed('academic.offerings.added');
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
                      meetingTime(c, sc),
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
      (data, reload) => _Subject(
        name: data.teacher.name,
        id: data.teacher.id,
        code: data.teacher.shortCode,
        school: data.school.slug,
        course: false,
        homepage: _TeacherHomepageCard(
          data.school.slug,
          data.teacher.shortCode,
          reload,
        ),
        courses: data.courses,
        facts: [
          if (data.redirectedFrom != null) c.tr('catalog.redirect'),
          data.school.name,
          if (data.teacher.homepageUrl.isNotEmpty) data.teacher.homepageUrl,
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
    () => api.getCourseByShortCode(shortCode: code),
    protectedContent: false,
    (data, _) => _Subject(
      name: data.course.name,
      id: data.course.id,
      code: data.course.shortCode,
      school: data.school.slug,
      course: true,
      facts: [
        if (data.redirectedFrom != null) c.tr('catalog.redirect'),
        data.school.name,
        if (data.course.formerNames.isNotEmpty)
          "${c.tr('academic.subject.formerNames')} · ${data.course.formerNames.join(' · ')}",
        if (data.course.formerCodes.isNotEmpty)
          "${c.tr('academic.subject.formerCodes')} · ${data.course.formerCodes.join(' · ')}",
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
    this.courses = const [],
    this.homepage,
  });

  final String name, id, code, school;
  final bool course;
  final List<String> facts;
  final List<Widget> links;
  final List<Course> courses;
  final Widget? homepage;

  @override
  State<_Subject> createState() => _SubjectState();
}

class _SubjectState extends State<_Subject> {
  int reviewRevision = 0;
  final detailActions = GlobalKey();
  PreviewCancellation? visit;

  @override
  void initState() {
    super.initState();
    final s = context.session;
    recordCampusVisit(
      s,
      school: widget.school,
      kind: widget.course ? 'course' : 'teacher',
      code: widget.code,
      title: widget.name,
    );
    if (widget.course && s.member && !s.closing && s.foreground.value) {
      final token = visit = PreviewCancellation();
      NativeRouteBody.run(
        context,
        () => s.api.recordCourseVisit(
          school: widget.school,
          shortCode: widget.code,
          idempotencyKey: nonce(),
          cancelToken: token.cancelToken,
          extra: const {bestEffortVisitExtraKey: true},
        ),
      ).ignore();
    }
  }

  @override
  void dispose() {
    visit?.cancel();
    super.dispose();
  }

  String tab = 'overview';
  bool taught = false;
  bool courseFilters = false;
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
    Future<void> writeReview() async {
      await c.push<void>(
        c.route('editor', {'id': id, 'kind': kind, 'school': school}),
      );
      if (mounted) setState(() => reviewRevision++);
    }

    final tabs = {
      'overview': c.tr('me.overview'),
      if (!course && c.allowed('reviews'))
        'teaching': c.tr('academic.subject.teacherCourseReviews'),
      if (c.allowed('reviews'))
        'reviews': c.tr(
          course ? 'study.reviews' : 'academic.subject.mentorReviews',
        ),
      if (course && c.allowed('resources'))
        'resources': c.tr('browse.resourcesShort'),
      'links': c.title(course ? 'teachers' : 'courses'),
    };
    return ShPageTitle(
      title: name,
      actions: [
        ShNavButton(
          const ShIcon(ShIconName.ellipsis),
          MaterialLocalizations.of(c).moreButtonTooltip,
          () {
            final anchor = detailActions.currentContext;
            if (anchor != null) {
              Scrollable.ensureVisible(
                anchor,
                alignment: .5,
                duration: const Duration(milliseconds: 180),
              );
            }
          },
        ),
      ],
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
                if (!c.session.closing && (course || c.allowed('editor')))
                  Run(
                    c.tr(
                      course
                          ? 'schedule.addCourse'
                          : 'academic.subject.writeMentor',
                    ),
                    course ? locateOfferings : writeReview,
                    filled: true,
                  ),
                Wrap(
                  key: detailActions,
                  children: [
                    if (course && c.allowed('editor'))
                      TextButton(
                        onPressed: writeReview,
                        child: Text(c.tr('compose.review')),
                      ),
                    if (c.allowed('compare'))
                      compareButton(
                        c,
                        school,
                        id,
                        name,
                        code: code,
                        kind: kind,
                      ),
                    if (c.allowed('favorites')) favorite(c, kind, id),
                  ],
                ),
              ],
            ),
          ),
        ),
        PinnedHeaderSliver(
          child: ColoredBox(
            color: c.surface,
            child: Row(
              children: [
                Expanded(
                  child: ShPillBar(tabs, tab, (v) => setState(() => tab = v)),
                ),
                if (course && tab == 'reviews' && c.allowed('reviews'))
                  IconButton(
                    tooltip: c.tr('common.filters'),
                    isSelected: courseFilters,
                    icon: const ShIcon(ShIconName.slidersHorizontal),
                    onPressed: () =>
                        setState(() => courseFilters = !courseFilters),
                  ),
              ],
            ),
          ),
        ),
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
          if (widget.homepage case final homepage?) box(homepage),
          if (course && c.allowed('reviews'))
            box(teacherNotes(c, school, code)),
          if (c.allowed('reviews')) box(_summary(c, school, kind, id)),
        ],
        if (c.allowed('reviews') && (tab == 'reviews' || tab == 'teaching'))
          KeyedSubtree(
            key: ValueKey(reviewRevision),
            child: reviewList(
              c,
              school: school,
              kind: kind,
              id: id,
              teaching: tab == 'teaching',
              showFilters: !course || courseFilters,
              courses: widget.courses,
            ),
          ),
        if (tabs.containsKey('resources') && tab == 'resources') ...[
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
        if (tab == 'links' && !course && !taught)
          box(
            TextButton(
              onPressed: () => setState(() => taught = true),
              child: Text(c.tr('academic.subject.findCourses')),
            ),
          ),
        if (tab == 'links')
          if (taught && !course)
            Pages<CourseItem>(
              (cursor) async {
                final page = await c.session.api.listSchoolCourses(
                  school: school,
                  teacherCode: code,
                  cursor: cursor,
                );
                return (items: page.items, next: page.nextCursor);
              },
              (item, _) => ProtectedContentScope(
                child: ShCompactRow(
                  item.name,
                  caption: item.courseCode,
                  onTap: () => openTarget(c, 'course', item.shortCode, school),
                ),
              ),
            )
          else if (widget.links.isEmpty)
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
  (summary, _) => _ratingCard(c, school, kind, id, summary, showTrends: true),
);

Widget _ratingCard(
  BuildContext c,
  String school,
  String kind,
  String id,
  ReviewSummary summary, {
  required bool showTrends,
}) {
  if (summary.targetId != id || summary.targetKind.value != kind) {
    return Text(c.tr('browse.notEnoughData'));
  }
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
        if (levels != null) RatingRadar([(label: '', values: levels)]),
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
        if (levels != null &&
            summary.distribution.recommendation.any((n) => n > 0))
          ExpansionTile(
            title: Text(c.tr('browse.recommendationDist')),
            children: [
              for (final (i, count)
                  in summary.distribution.recommendation.indexed
                      .toList()
                      .reversed)
                ShCompactRow(
                  c.tr('academic.ratings.recommendation.level${i + 1}'),
                  trailing: Text('$count'),
                ),
            ],
          ),
        if (showTrends && summary.terms.isNotEmpty) ...[
          ShSectionHeader(c.tr('browse.trendByTerm')),
          for (final term in summary.terms)
            _termCard(c, school, kind, id, summary, term),
        ],
      ],
    ),
  );
}

Widget _termCard(
  BuildContext c,
  String school,
  String kind,
  String id,
  ReviewSummary summary,
  ReviewTrend term,
) {
  // The trend has no per-term eligibility verdict. Keep it count-only
  // until the authoritative summary is requested by expanding this term.
  return ExpansionTile(
    title: Text(term.termName),
    subtitle: Text(c.tr('academic.stats.reviews', {'count': term.reviewCount})),
    children: [
      Load(
        () => c.session.api.getReviewSummary(
          school: school,
          targetKind: GetReviewSummaryTargetKind.fromJson(kind),
          targetId: id,
          termId: term.termId,
        ),
        (termStats, _) =>
            _ratingCard(c, school, kind, id, termStats, showTrends: false),
      ),
    ],
  );
}
