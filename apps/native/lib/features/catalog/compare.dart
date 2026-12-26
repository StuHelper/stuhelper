import '../../core/ui.dart';
import 'catalog.dart';

Widget recentCourses(BuildContext c) => Load(
  c.session.api.listRecentCourses,
  (courses, reload) => StackList([
    if (courses == null || courses.isEmpty)
      Text(c.tr('common.empty'))
    else
      Run(c.tr('compare.clearRecent'), () async {
        if (!await confirm(c, 'compare.clearRecentConfirm') || !c.mounted) {
          return;
        }
        await c.session.api.clearRecentCourses();
        reload();
      }),
    for (final course in courses ?? const <RecentCourse>[])
      Tile(
        course.name,
        caption: [
          course.school,
          course.courseCode,
          course.department,
          c.date(course.visitedAt),
        ].join(' · '),
        onTap: () => openTarget(c, 'course', course.shortCode, course.school),
        actions: [
          compareButton(c, course.school, course.courseId, course.name),
        ],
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
          Text(c.tr('compare.description')),
          Wrap(
            spacing: 6,
            children: [
              for (final item in selected.entries)
                InputChip(
                  label: Text(item.value),
                  onDeleted: () => setState(() => selected.remove(item.key)),
                ),
              if (selected.isNotEmpty)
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
                            DataCell(Text('${summaries[id]?.ratedCount ?? 0}')),
                        ],
                      ),
                      for (final dimension in const [
                        'quality',
                        'difficulty',
                        'grading',
                        'workload',
                        'recommendation',
                      ])
                        DataRow(
                          cells: [
                            DataCell(
                              Text(c.tr('academic.ratings.$dimension.label')),
                            ),
                            for (final id in selected.keys)
                              DataCell(
                                Text(
                                  (summaries[id]?.ratedCount ?? 0) == 0
                                      ? '—'
                                      : (summaries[id]!.averages
                                                    .toJson()[dimension]
                                                as num)
                                            .toStringAsFixed(2),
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
      Filtered(
        (query) => Pages<CourseItem>(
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
      ),
    ]);
  }
}
