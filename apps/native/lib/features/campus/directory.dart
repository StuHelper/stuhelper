import 'package:intl/intl.dart';

import '../../core/router.dart' show routePath;
import '../../core/ui.dart';
import '../catalog/catalog.dart';

// Changing the global school disposes all its scoped routes. Re-enter the
// requested page through the router so its URI and its request epoch agree.
Widget campusSchoolChoice(BuildContext c, String route) {
  final s = c.session;
  final school = s.currentSchool;
  return ShCard(
    ShCompactRow(
      school?.name ?? c.tr('home.chooseSchool'),
      icon: ShIconName.graduationCap,
      caption: school?.shortName ?? '',
      onTap: () async {
        final router = GoRouter.of(c);
        final path = routePath(c, route);
        final before = s.schoolEpoch;
        final account = s.sessionEpoch;
        await ShSchoolPickerSheet.open(c);
        if (s.sessionEpoch == account &&
            s.member &&
            s.foreground.value &&
            s.schoolEpoch != before &&
            s.http.school.isNotEmpty) {
          router.go(
            Uri(
              path: path,
              queryParameters: {'school': s.http.school},
            ).toString(),
          );
        }
      },
      trailing: const ShIcon(ShIconName.chevronDown),
    ),
    inset: 0,
  );
}

Widget campusDirectory(BuildContext c) {
  final school = c.school;
  final s = c.session;
  return ValueListenableBuilder(
    valueListenable: s.foreground,
    builder: (c, active, _) => active && s.member
        ? Load.sliver(() async {
            final structure = await s.api.getSchool(school: school);
            if (structure.slug != school) throw const FormatException();
            return structure;
          }, (data, _) => _Directory(data))
        : box(const SizedBox.shrink()),
  );
}

class _Directory extends StatefulWidget {
  const _Directory(this.data);
  final Structure data;
  @override
  State<_Directory> createState() => _DirectoryState();
}

class _DirectoryState extends State<_Directory> {
  String department = '';
  String query = '';
  @override
  Widget build(BuildContext c) {
    final data = widget.data;
    final school = data.slug;
    final format = NumberFormat.decimalPattern(
      Localizations.localeOf(c).toString(),
    );
    final recent = department.isEmpty && query.isEmpty;
    return slivers([
      box(campusSchoolChoice(c, 'campusDirectory')),
      if (data.description.isNotEmpty) box(ShCard(Text(data.description))),
      box(
        ShCard(
          Column(
            children: [
              for (final (route, icon) in const [
                ('courses', ShIconName.bookOpen),
                ('teachers', ShIconName.graduationCap),
                ('schedule', ShIconName.calendarDays),
                ('recentCourses', ShIconName.history),
              ])
                if (c.allowed(route)) c.routeRow(route, icon),
            ],
          ),
          inset: 0,
        ),
      ),
      box(
        ShSearchField(
          hint: c.tr('browse.searchCourseHint'),
          onSubmit: (v) =>
              setState(() => query = String.fromCharCodes(v.runes.take(128))),
        ),
      ),
      if (data.departments.isNotEmpty)
        box(
          Semantics(
            label: c.tr('academic.directory.college'),
            child: ShPillBar(
              {
                '': c.tr('browse.allDepartments'),
                for (final row in data.departments)
                  if (row.id.isNotEmpty) row.id: row.name,
              },
              department,
              (v) => setState(() => department = v),
            ),
          ),
        ),
      box(ShSectionHeader(c.tr(recent ? 'catalog.recent' : 'nav.courses'))),
      Pages<CourseItem>(
        key: ValueKey((school, department, query)),
        (cursor) async {
          final page = await c.session.api.listSchoolCourses(
            school: school,
            q: query.isEmpty ? null : query,
            departmentId: department.isEmpty ? null : department,
            cursor: cursor,
            sort: recent
                ? ListSchoolCoursesSort.recent
                : ListSchoolCoursesSort.name2,
            limit: 15,
          );
          return (items: page.items, next: page.nextCursor);
        },
        (row, _) => ShCard(
          ShCompactRow(
            row.name,
            caption: [
              row.courseCode,
              if (row.credits != null)
                c.tr('academic.subject.credits', {
                  'credits': format.format(row.credits),
                }),
              ...row.teachers.map((t) => t.name),
            ].where((s) => s.isNotEmpty).join(' · '),
            onTap: () => openTarget(c, 'course', row.shortCode, school),
          ),
          inset: 0,
        ),
        emptyKey: 'academic.directory.empty',
      ),
    ]);
  }
}
