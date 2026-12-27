import '../../core/ui.dart';
import 'catalog.dart';
import 'rating_display.dart';

Widget recentCourses(BuildContext c) => Load(
  c.session.api.listRecentCourses,
  (courses, reload) => StackList([
    if (courses == null || courses.isEmpty) Text(c.tr('common.empty')),
    for (final course in courses ?? const <RecentCourse>[])
      Tile(
        course.name,
        caption: [
          c.session.schools
                  .where((s) => s.slug == course.school)
                  .firstOrNull
                  ?.name ??
              c.tr('common.unknown'),
          course.courseCode,
          course.department,
          c.date(course.visitedAt),
        ].where((field) => field.isNotEmpty).join(' · '),
        onTap: () => openTarget(c, 'course', course.shortCode, course.school),
        actions: [
          compareButton(c, course.school, course.courseId, course.name),
        ],
      ),
    if (courses != null && courses.isNotEmpty)
      Align(
        alignment: AlignmentDirectional.centerEnd,
        child: Run(c.tr('compare.clearRecent'), () async {
          if (!await confirm(c, 'compare.clearRecentConfirm') || !c.mounted) {
            return;
          }
          await c.session.api.clearRecentCourses();
          reload();
        }),
      ),
  ]),
);

Widget compareButton(BuildContext c, String school, String id, String name) =>
    TextButton(
      onPressed: () =>
          c.visit('compare', {'school': school, 'id': id, 'name': name}),
      child: Text(c.tr('compare.add')),
    );

class CourseCompare extends StatefulWidget {
  const CourseCompare({super.key});
  @override
  State<CourseCompare> createState() => _CourseCompareState();
}

class _CourseCompareState extends State<CourseCompare> {
  String query = '';
  late final selected = <String, String>{
    if (context.param('id').isNotEmpty)
      context.param('id'): context.param('name'),
  };
  @override
  Widget build(BuildContext c) {
    final school = c.school, api = c.session.api, ids = selected.keys.join(',');
    return slivers([
      box(
        StackList([
          Text(c.tr('compare.mobileDescription')),
          ShSearchField(
            hint: c.tr('browse.searchCourseHint'),
            onSubmit: (value) => setState(() => query = value),
          ),
          if (selected.isEmpty)
            Text(c.tr('compare.mobileEmpty'))
          else
            Wrap(
              spacing: 6,
              children: [
                for (final item in selected.entries)
                  InputChip(
                    label: Text(item.value),
                    onDeleted: () => setState(() => selected.remove(item.key)),
                  ),
                TextButton(
                  onPressed: () => setState(selected.clear),
                  child: Text(c.tr('compare.clear')),
                ),
              ],
            ),
          if (selected.isNotEmpty)
            Load(
              () => api.getReviewSummaries(
                school: school,
                targetKind: GetReviewSummariesTargetKind.course,
                ids: ids,
              ),
              (data, _) {
                final summaries = {
                  for (final item in data.items) item.targetId: item,
                };
                final levels = {
                  for (final id in selected.keys)
                    id: ratingLevels(summaries[id]),
                };
                return SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: DataTable(
                    columns: [
                      DataColumn(label: Text(c.tr('compare.dimension'))),
                      for (final name in selected.values)
                        DataColumn(label: Text(name)),
                    ],
                    rows: [
                      DataRow(
                        cells: [
                          DataCell(Text(c.tr('compare.sampleCount'))),
                          for (final id in selected.keys)
                            DataCell(Text(reviewCountLabel(c, summaries[id]))),
                        ],
                      ),
                      if (levels.values.any((value) => value != null))
                        for (final dimension in ratingDimensions)
                          DataRow(
                            cells: [
                              DataCell(
                                Text(c.tr('academic.ratings.$dimension.label')),
                              ),
                              for (final id in selected.keys)
                                DataCell(
                                  Text(
                                    levels[id] == null
                                        ? '—'
                                        : c.tr(
                                            'academic.ratings.$dimension.level${levels[id]![dimension]}',
                                          ),
                                  ),
                                ),
                            ],
                          ),
                    ],
                  ),
                );
              },
              key: ValueKey(ids),
            ),
        ]),
      ),
      Pages<CourseItem>(
        key: ValueKey(query),
        (cursor) async {
          final page = await api.listSchoolCourses(
            school: school,
            q: query.isEmpty ? null : query,
            cursor: cursor,
          );
          return (items: page.items, next: page.nextCursor);
        },
        (course, _) => ListTile(
          title: Text(course.name),
          subtitle: Text(course.courseCode),
          trailing: TextButton(
            onPressed: selected.length >= 4 || selected.containsKey(course.id)
                ? null
                : () => setState(() => selected[course.id] = course.name),
            child: Text(
              c.tr(
                selected.containsKey(course.id)
                    ? 'compare.added'
                    : 'compare.add',
              ),
            ),
          ),
        ),
      ),
    ]);
  }
}
