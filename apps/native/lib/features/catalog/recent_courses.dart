import '../../core/ui.dart';
import '../campus/visits.dart';

class RecentCoursesSection extends StatelessWidget {
  const RecentCoursesSection({
    super.key,
    this.school,
    this.title,
    this.canClear = false,
    required this.item,
  });

  final String? school, title;
  final bool canClear;
  final Widget Function(RecentCourse) item;

  @override
  Widget build(BuildContext c) {
    final session = c.session;
    final list = Load(
      () => session.api.listRecentCourses(
        school: school,
        limit: school == null ? null : 12,
      ),
      (data, reload) {
        final rows = (data ?? const <RecentCourse>[]).where(
          (r) => school == null || r.school == school,
        );
        return StackList([
          if (rows.isEmpty) Text(c.tr('common.empty')),
          for (final row in rows) item(row),
          if (canClear && rows.isNotEmpty)
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: Run(c.tr('compare.clearRecent'), () async {
                final generation = session.sensitive.value;
                if (!await confirm(c, 'compare.clearRecentConfirm') ||
                    !c.mounted ||
                    generation != session.sensitive.value) {
                  return;
                }
                await session.api.clearRecentCourses();
                clearCampusCourseVisits(session);
                reload();
              }),
            ),
        ]);
      },
      key: ValueKey(school),
    );
    return title == null
        ? list
        : ExpansionTile(title: Text(title!), children: [list]);
  }
}
