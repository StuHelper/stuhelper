import '../../core/pinned_grid.dart';
import '../../core/ui.dart';
import 'catalog.dart';
import 'rating_display.dart';
import 'rating_radar.dart';
import 'recent_courses.dart';

Widget recentCourses(BuildContext c) => RecentCoursesSection(
  canClear: true,
  item: (course) => Tile(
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
      if (c.allowed('compare'))
        compareButton(
          c,
          course.school,
          course.courseId,
          course.name,
          code: course.shortCode,
        ),
    ],
  ),
);

Widget compareButton(
  BuildContext c,
  String school,
  String id,
  String name, {
  String kind = 'course',
  required String code,
}) => TextButton(
  onPressed: () {
    final items = _selection(c.session, school, kind);
    if (!items.containsKey(id) && items.length >= 4) {
      c.toast('compare.description');
    } else {
      items[id] = (name: name, code: code);
    }
    c.visit('compare', {'school': school, 'id': id, 'kind': kind});
  },
  child: Text(c.tr(kind == 'teacher' ? 'compare.open' : 'compare.add')),
);

typedef _Subject = ({String name, String code});
typedef _Selection = Map<String, _Subject>;
final _comparisons = Expando<Map<(String, int, String, String), _Selection>>();

// Retain only directory entries. Summaries belong to the current page load.
_Selection _selection(SessionController session, String school, String kind) {
  var groups = _comparisons[session];
  if (groups == null) {
    groups = _comparisons[session] = {};
    session.sensitive.addListener(groups.clear);
  }
  final key = (session.http.principal, session.sessionEpoch, school, kind);
  return groups.putIfAbsent(key, () => {});
}

class CourseCompare extends StatefulWidget {
  const CourseCompare({super.key});
  @override
  State<CourseCompare> createState() => _CourseCompareState();
}

class _CourseCompareState extends State<CourseCompare> {
  late String kind = context.param('kind') == 'teacher' ? 'teacher' : 'course';
  String query = '';
  late final session = context.session;
  late final seed = context.param('id');
  late final seedGeneration = session.sensitive.value;
  bool seeded = false;
  late final resolveSeed =
      seed.isNotEmpty && !selected.containsKey(seed) && selected.length < 4;
  _Selection get selected => _selection(session, context.school, kind);

  // A deep link carries an id only. Resolve its name and code in the requested
  // school, and never replay the seed after clearing or invalidating the page.
  Future<void> _resolve() async {
    final school = context.school;
    if (seeded || seedGeneration != session.sensitive.value) return;
    final items = selected;
    _Subject? item;
    if (kind == 'teacher') {
      final page = await session.api.listSchoolTeachers(
        school: school,
        id: seed,
      );
      final row = page.items.where((r) => r.id == seed).firstOrNull;
      if (row != null) item = (name: row.name, code: row.shortCode);
    } else {
      final page = await session.api.listSchoolCourses(
        school: school,
        id: seed,
      );
      final row = page.items.where((r) => r.id == seed).firstOrNull;
      if (row != null) item = (name: row.name, code: row.shortCode);
    }
    seeded = true;
    if (mounted &&
        seedGeneration == session.sensitive.value &&
        item != null &&
        items.length < 4) {
      items[seed] = item;
    }
  }

  @override
  Widget build(BuildContext c) {
    if (!session.member || !c.allowed('courses') || !c.allowed('compare')) {
      return box(ShEmptyState(c.tr('notFound.disabled')));
    }
    if (resolveSeed) {
      return Load<void>.sliver(_resolve, (_, _) => _content());
    }
    return _content();
  }

  Widget _content() => ListenableBuilder(
    listenable: session.sensitive,
    builder: (c, _) {
      // A detail page can push a second comparison. Re-read the shared
      // selection when this route becomes current again.
      ModalRoute.isCurrentOf(c);
      return _picker(c);
    },
  );

  Widget _picker(BuildContext c) {
    final selected = this.selected;
    final school = c.school, api = c.session.api, ids = selected.keys.join(',');
    final course = kind == 'course';
    Widget option(String id, String name, String code, String caption) =>
        ListTile(
          title: Text(name),
          subtitle: Text(caption),
          onTap: () => openTarget(c, kind, code, school),
          trailing: TextButton(
            onPressed: selected.length >= 4 || selected.containsKey(id)
                ? null
                : () => setState(() => selected[id] = (name: name, code: code)),
            child: Text(
              c.tr(selected.containsKey(id) ? 'compare.added' : 'compare.add'),
            ),
          ),
        );
    return slivers([
      box(
        StackList([
          ShPillBar(
            {'course': c.tr('nav.courses'), 'teacher': c.tr('nav.teachers')},
            kind,
            (v) {
              if (v == kind) return;
              setState(() {
                kind = v;
                query = '';
              });
            },
          ),
          Text(
            c.tr(course ? 'compare.mobileDescription' : 'compare.description'),
          ),
          ShSearchField(
            key: ValueKey(kind),
            hint: c.tr(
              course ? 'browse.searchCourseHint' : 'browse.searchTeacherName',
            ),
            onSubmit: (value) => setState(
              () => query = String.fromCharCodes(value.trim().runes.take(128)),
            ),
          ),
          if (selected.isEmpty)
            Text(c.tr(course ? 'compare.mobileEmpty' : 'compare.empty'))
          else ...[
            Wrap(
              spacing: 6,
              children: [
                for (final item in selected.entries)
                  InputChip(
                    label: Text(
                      item.value.name,
                      overflow: TextOverflow.ellipsis,
                    ),
                    onPressed: item.value.code.isEmpty
                        ? null
                        : () => openTarget(c, kind, item.value.code, school),
                    onDeleted: () => setState(() => selected.remove(item.key)),
                  ),
                TextButton(
                  onPressed: () => setState(selected.clear),
                  child: Text(c.tr('compare.clear')),
                ),
              ],
            ),
            Load(
              () => api.getReviewSummaries(
                school: school,
                targetKind: GetReviewSummariesTargetKind.fromJson(kind),
                ids: ids,
              ),
              (data, _) => _Table(selected, {
                for (final item in data.items)
                  if (item.targetKind.value == kind &&
                      selected.containsKey(item.targetId))
                    item.targetId: item,
              }),
              key: ValueKey((school, kind, ids)),
            ),
          ],
          if (course && c.allowed('recentCourses'))
            RecentCoursesSection(
              school: school,
              title: c.tr('compare.recentCourses'),
              canClear: true,
              item: (item) => option(
                item.courseId,
                item.name,
                item.shortCode,
                item.courseCode,
              ),
            ),
        ]),
      ),
      if (course)
        Pages<CourseItem>(
          (cursor) async {
            final page = await api.listSchoolCourses(
              school: school,
              q: query.isEmpty ? null : query,
              cursor: cursor,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (item, _) =>
              option(item.id, item.name, item.shortCode, item.courseCode),
          key: ValueKey(query),
        )
      else
        Pages<TeacherItem>(
          (cursor) async {
            final page = await api.listSchoolTeachers(
              school: school,
              q: query.isEmpty ? null : query,
              cursor: cursor,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (item, _) => option(item.id, item.name, item.shortCode, item.title),
          key: ValueKey(query),
        ),
    ]);
  }
}

class _Table extends StatefulWidget {
  const _Table(this.entries, this.summaries);
  final Map<String, _Subject> entries;
  final Map<String, ReviewSummary> summaries;
  @override
  State<_Table> createState() => _TableState();
}

class _TableState extends State<_Table> {
  String term = '';
  bool exact = false;

  @override
  Widget build(BuildContext c) {
    final entries = widget.entries, summaries = widget.summaries;
    final terms = {
      for (final s in summaries.values)
        for (final row in s.terms) row.termId: row.termName,
    };
    final range = terms.containsKey(term) ? term : '';
    if (range.isEmpty) return table(c, summaries, terms, range);
    final ids = entries.keys
        .where(
          (id) => summaries[id]?.terms.any((t) => t.termId == range) == true,
        )
        .toList();
    return Load(
      () async {
        final results = await Future.wait([
          for (final id in ids)
            c.session.api.getReviewSummary(
              school: c.school,
              targetKind: GetReviewSummaryTargetKind.fromJson(
                summaries[id]!.targetKind.value,
              ),
              targetId: id,
              termId: range,
            ),
        ]);
        return {
          for (final (i, row) in results.indexed)
            if (row.targetId == ids[i] &&
                row.targetKind == summaries[ids[i]]!.targetKind)
              row.targetId: row,
        };
      },
      (rows, _) => table(c, rows, terms, range),
      key: ValueKey((range, ids.join(','))),
    );
  }

  Widget table(
    BuildContext c,
    Map<String, ReviewSummary> summaries,
    Map<String, String> terms,
    String range,
  ) {
    final entries = widget.entries;
    final series = <String, RadarSeries>{};
    final counts = <String, String>{};
    for (final id in entries.keys) {
      final summary = summaries[id];
      counts[id] = reviewCountLabel(c, summary);
      final values = exact ? ratingScores(summary) : ratingLevels(summary);
      if (values != null) {
        series[id] = (label: entries[id]!.name, values: values);
      }
    }

    DataCell cell(String id, String label, String? value, {num? level}) {
      final text = Text(
        value ?? '—',
        semanticsLabel: [
          entries[id]!.name,
          label,
          value ?? c.tr('browse.notEnoughData'),
        ].join(' · '),
      );
      if (level == null) return DataCell(text);
      return DataCell(
        Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            text,
            const SizedBox(height: 4),
            SizedBox(
              width: 88,
              child: ExcludeSemantics(
                child: LinearProgressIndicator(value: level / 5),
              ),
            ),
          ],
        ),
      );
    }

    DataCell score(String id, String key) {
      final value = series[id]?.values[key];
      return cell(
        id,
        c.tr('academic.dimensions.$key'),
        value == null
            ? null
            : exact
            ? value.toStringAsFixed(2)
            : c.tr('academic.ratings.$key.level$value'),
        level: exact ? null : value,
      );
    }

    final sampleLabel = c.tr('compare.sampleCount');
    final scale = MediaQuery.textScalerOf(c).scale(14) / 14;
    Widget padded(Widget child) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 4),
      child: child,
    );
    final rows = [
      [
        Text(sampleLabel),
        for (final id in entries.keys) cell(id, sampleLabel, counts[id]).child,
      ],
      if (series.isNotEmpty)
        for (final key in ratingDimensions)
          [
            Text(c.tr('academic.dimensions.$key')),
            for (final id in entries.keys) score(id, key).child,
          ],
    ];
    return StackList([
      if (terms.isNotEmpty)
        Choice(c.tr('compare.range'), range, {
          '': c.tr('compare.rangeAll'),
          ...terms,
        }, (v) => setState(() => term = v)),
      if (series.isNotEmpty) ...[
        ShPillBar(
          {
            'levels': c.tr('academic.editor.sections.ratings'),
            'scores': c.tr('compare.tableTitle'),
          },
          exact ? 'scores' : 'levels',
          (value) => setState(() => exact = value == 'scores'),
        ),
        ShSectionHeader(c.tr('compare.radarTitle')),
        RatingRadar(series.values.toList()),
      ],
      if (entries.length > 1)
        ShPinnedGrid(
          axisWidth: 100 * scale,
          cellWidth: 148 * scale,
          rows: [
            [
              padded(Text(c.tr('compare.dimension'))),
              for (final item in entries.values)
                padded(
                  Text(item.name, style: Theme.of(c).textTheme.titleSmall),
                ),
            ],
            for (final row in rows) row.map(padded).toList(),
          ],
        )
      else
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: DataTable(
            horizontalMargin: ShSharedTokens.spaceCard,
            columnSpacing: ShSharedTokens.spaceSection,
            dataRowMaxHeight: double.infinity,
            columns: [
              DataColumn(label: Text(c.tr('compare.dimension'))),
              for (final item in entries.values)
                DataColumn(
                  label: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 180),
                    child: Text(
                      item.name,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                ),
            ],
            rows: [
              for (final row in rows)
                DataRow(cells: [for (final value in row) DataCell(value)]),
            ],
          ),
        ),
    ]);
  }
}
