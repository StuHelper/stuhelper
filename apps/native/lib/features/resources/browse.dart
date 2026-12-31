part of 'resources.dart';

String _name(BuildContext c, Map<String, String> names) =>
    names[c.session.http.locale] ?? names['en-US'] ?? names['zh-CN'] ?? '';

Map<String, String> categories(BuildContext c, Meta meta) => {
  for (final row in meta.categories)
    if (row.id != null && row.status == TaxonomyItemStatus.active)
      row.id!: _name(c, row.names),
};

Map<String, String> directoryOptions(
  BuildContext c,
  List<TaxonomyItem> rows,
  String course,
) {
  final children = <String, List<TaxonomyItem>>{};
  for (final row in rows) {
    if (row.id == null ||
        row.status != TaxonomyItemStatus.active ||
        (row.courseId != null && row.courseId != course)) {
      continue;
    }
    (children[row.parentId ?? ''] ??= []).add(row);
  }
  final result = <String, String>{};
  final stack = [('', '')];
  while (stack.isNotEmpty) {
    final (id, prefix) = stack.removeLast();
    if (result.containsKey(id)) continue;
    if (id.isNotEmpty) result[id] = prefix;
    for (final row in children[id]?.reversed ?? const <TaxonomyItem>[]) {
      if (row.id!.isEmpty) continue;
      stack.add((
        row.id!,
        [if (prefix.isNotEmpty) prefix, _name(c, row.names)].join(' / '),
      ));
    }
  }
  return result;
}

Widget _coursePicker(
  BuildContext c,
  String school,
  String? course,
  String? name,
  ValueChanged<CourseItem?> select, {
  bool optional = false,
}) {
  final api = c.session.api;
  return ListTile(
    title: Text(c.tr('academic.course')),
    subtitle: Text(
      name ?? course ?? c.tr(optional ? 'common.all' : 'common.choose'),
    ),
    trailing: const ShIcon(ShIconName.search),
    onTap: () => panel(
      c,
      c.tr('browse.searchCourses'),
      Filtered.form(
        (q) => ChoicePages<CourseItem>(
          key: ValueKey((school, q)),
          (cursor) async {
            final page = await api.listSchoolCourses(
              cursor: cursor,
              school: school,
              q: q.isEmpty ? null : String.fromCharCodes(q.runes.take(128)),
              limit: 20,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (items) => Builder(
            builder: (d) => StackList([
              if (optional)
                ListTile(
                  title: Text(d.tr('common.all')),
                  onTap: () {
                    select(null);
                    d.pop();
                  },
                ),
              if (items.isEmpty) Text(d.tr('common.noOptionMatch')),
              for (final item in items)
                ListTile(
                  title: Text(item.name),
                  subtitle: Text(item.courseCode),
                  selected: item.id == course,
                  onTap: () {
                    select(item);
                    d.pop();
                  },
                ),
            ]),
          ),
        ),
      ),
    ),
  );
}

Widget _directoryPicker(
  BuildContext c,
  String school,
  String course,
  String? directory,
  ValueChanged<String?> select, {
  bool optional = false,
}) {
  final api = c.session.api;
  return Load(
    key: ValueKey((school, course)),
    () => api.listPublicResourceDirectories(school: school, courseId: course),
    (rows, _) => Choice<String>(c.tr('resources.directory'), directory ?? '', {
      '': c.tr(optional ? 'common.all' : 'common.notSpecified'),
      ...directoryOptions(c, rows ?? [], course),
    }, (id) => select(id.isEmpty ? null : id)),
  );
}

Widget resources(BuildContext c) => _Browse(
  school: c.school,
  mine: c.param('mine') == '1',
  course: c.param('course'),
  directory: c.param('directory'),
  query: c.param('q'),
);

class _Browse extends StatefulWidget {
  const _Browse({
    required this.school,
    required this.mine,
    required this.course,
    required this.directory,
    required this.query,
  });
  final String school, course, directory, query;
  final bool mine;
  @override
  State<_Browse> createState() => _BrowseState();
}

class _BrowseState extends State<_Browse> {
  late final session = context.session;
  late bool mine = widget.mine;
  late String? course = widget.course.isEmpty ? null : widget.course;
  late String? directory = course == null || widget.directory.isEmpty
      ? null
      : widget.directory;
  String? courseName, category, field, value;
  late String query = widget.query;
  var sort = BrowseResourcesSort.recent;
  var selecting = false;
  var epoch = 0;
  var searchKey = 0;
  final chosen = <String, ResourceFile>{};
  @override
  void initState() {
    super.initState();
    session.mediaChanges.addListener(clear);
  }

  void clear() {
    if (mounted) {
      setState(() {
        chosen.clear();
        selecting = false;
      });
    }
  }

  @override
  void dispose() {
    session.mediaChanges.removeListener(clear);
    super.dispose();
  }

  void update(VoidCallback change) {
    setState(() {
      change();
      chosen.clear();
      epoch++;
    });
  }

  void selectCourse(CourseItem? row) => update(() {
    course = row?.id;
    courseName = row?.name;
    directory = null;
  });
  void reset() => update(() {
    course = courseName = directory = category = field = value = null;
    query = '';
    sort = BrowseResourcesSort.recent;
    searchKey++;
  });

  Widget filters(BuildContext c, Meta meta) {
    final current = meta.categories
        .where((item) => item.id == category)
        .firstOrNull;
    final fields =
        current?.fieldsSchema?.where((item) => item.filterable == true) ??
        const <AttributeField>[];
    final attribute = fields.where((row) => row.key == field).firstOrNull;
    final all = c.tr('common.all');
    final school = widget.school;
    return StackList([
      ShSearchField(
        key: ValueKey(searchKey),
        hint: c.tr('browse.searchResourcesHint'),
        initial: query,
        onSubmit: (q) => update(() => query = q),
      ),
      Wrap(
        alignment: WrapAlignment.spaceBetween,
        children: [
          if (meta.uploadEnabled && !session.closing)
            Run(c.tr('resources.new'), () async {
              await c.push<void>(
                c.route('upload', {
                  'school': school,
                  'course': ?course,
                  'directory': ?directory,
                }),
              );
              if (mounted) update(() {});
            }),
          TextButton(
            onPressed: () => setState(() {
              selecting = !selecting;
              chosen.clear();
            }),
            child: Text(
              c.tr(selecting ? 'common.cancel' : 'resources.batchDownload'),
            ),
          ),
          TextButton(
            onPressed: reset,
            child: Text(c.tr('common.clearFilters')),
          ),
        ],
      ),
      ExpansionTile(
        key: ValueKey((searchKey, 'filters')),
        initiallyExpanded: course != null || category != null,
        title: Text(c.tr('common.filters')),
        subtitle: Text(
          [
            c.tr(
              sort == BrowseResourcesSort.recent
                  ? 'resources.recent'
                  : 'resources.name',
            ),
            if (current != null) _name(c, current.names),
            ?value,
            ?courseName,
          ].join(' · '),
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
        ),
        children: [
          Choice(c.tr('browse.sort'), sort, {
            BrowseResourcesSort.recent: c.tr('resources.recent'),
            BrowseResourcesSort.title: c.tr('resources.name'),
          }, (s) => update(() => sort = s)),
          Choice<String>(
            c.tr('resources.category'),
            category ?? '',
            {'': all, ...categories(c, meta)},
            (id) => update(() {
              category = id.isEmpty ? null : id;
              field = value = null;
            }),
          ),
          if (fields.isNotEmpty)
            Choice<String>(
              c.tr('common.filters'),
              field ?? '',
              {
                '': all,
                for (final item in fields) item.key: _name(c, item.names),
              },
              (v) => update(() {
                field = v.isEmpty ? null : v;
                value = null;
              }),
            ),
          if (attribute != null)
            if (attribute.type == AttributeFieldType.choice)
              Choice<String>(_name(c, attribute.names), value ?? '', {
                '': all,
                for (final x in attribute.choices ?? <String>[]) x: x,
              }, (x) => update(() => value = x.isEmpty ? null : x))
            else
              ShSearchField(
                key: ValueKey((category, field)),
                hint: _name(c, attribute.names),
                initial: value ?? '',
                onSubmit: (x) => update(() => value = x.isEmpty ? null : x),
              ),
          if (course != null && courseName == null)
            Load(
              key: ValueKey(course),
              () => session.api.listSchoolCourses(
                school: school,
                id: course,
                limit: 1,
              ),
              (page, _) => _coursePicker(
                c,
                school,
                course,
                page.items.firstOrNull?.name,
                selectCourse,
                optional: true,
              ),
            )
          else
            _coursePicker(
              c,
              school,
              course,
              courseName,
              selectCourse,
              optional: true,
            ),
          if (course != null)
            _directoryPicker(
              c,
              school,
              course!,
              directory,
              (id) => update(() => directory = id),
              optional: true,
            ),
        ],
      ),
      if (chosen.isNotEmpty) ...[
        if (!fitsPackage(chosen.values)) Text(c.tr('resources.selectBatches')),
        Run.export(
          "${c.tr('resources.zip')} \u2066(${chosen.length}/50) · ${formatBytes(chosen.values.fold<int>(0, (n, file) => n + file.sizeBytes))}\u2069",
          !fitsPackage(chosen.values)
              ? null
              : (intent) => _package(c, school, chosen.values.toList(), intent),
          filled: true,
        ),
      ],
    ]);
  }

  @override
  Widget build(BuildContext c) {
    final api = session.api;
    return slivers([
      box(
        SwitchListTile(
          value: mine,
          onChanged: (v) => update(() {
            mine = v;
            selecting = false;
          }),
          title: Text(c.tr('resources.mine')),
        ),
      ),
      if (mine) ...[
        if (c.allowed('upload'))
          box(
            Run(c.tr('resources.new'), () async {
              await c.push<void>(c.route('upload', {'school': widget.school}));
              if (mounted) update(() {});
            }),
          ),
        resourceRows(c, mine: true, school: widget.school, epoch: epoch),
      ] else
        Load.sliver(() => api.resourceMeta(school: widget.school), (meta, _) {
          final group = meta.categories
              .where((item) => item.id == category)
              .firstOrNull
              ?.groupByField;
          return slivers([
            box(filters(c, meta)),
            resourceRows(
              c,
              school: widget.school,
              query: query,
              courseId: course,
              directoryId: directory,
              category: category,
              sort: sort,
              field: field,
              value: value,
              group: group,
              epoch: epoch,
              selected: selecting ? chosen : null,
              toggle: (file, on) => setState(() {
                if (on) {
                  chosen[file.id] = file;
                } else {
                  chosen.remove(file.id);
                }
              }),
              reset: () => update(() {}),
            ),
          ]);
        }),
    ]);
  }
}

class ResourceCard extends StatelessWidget {
  const ResourceCard(
    this.resource,
    this.open, {
    super.key,
    this.menu,
    this.favoriteButton,
    this.preview = false,
  });
  final Resource resource;
  final VoidCallback open;
  final Widget? menu, favoriteButton;
  final bool preview;
  @override
  Widget build(BuildContext c) {
    final v = resource.version;
    final total = v.files.fold<int>(0, (n, f) => n + f.sizeBytes);
    return InkWell(
      onTap: open,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        child: Row(
          spacing: 9,
          children: [
            ShFileThumb(v.files),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 0,
                children: [
                  Text(
                    v.title,
                    maxLines: preview ? 1 : 2,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(c).textTheme.titleMedium
                        ?.copyWith(fontSize: 13.5, height: 1.3),
                  ),
                  Text(
                    [
                      resource.courseName,
                      if (v.files.isNotEmpty)
                        '\u2066${formatBytes(total)}\u2069',
                      c.tr('resources.fileCount', {'count': v.files.length}),
                      if (!preview) ...[?resource.uploader, ...?v.tags],
                    ].where((s) => s.isNotEmpty).join(' · '),
                    style: Theme.of(c).textTheme.bodySmall?.copyWith(
                      fontFeatures: tabular,
                      fontSize: 11.5,
                      color: c.tokens.label2,
                    ),
                    maxLines: preview ? 1 : 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                ],
              ),
            ),
            if (preview)
              ShIcon(ShIconName.chevronRight, size: 14, color: c.tokens.label2),
            ?favoriteButton,
            ?menu,
          ],
        ),
      ),
    );
  }
}

// Reuse the same lazy, owner-viewport list for the course tab and the directory.
Widget resourceRows(
  BuildContext c, {
  String query = '',
  String? school,
  String? courseId,
  String? directoryId,
  String? category,
  String? field,
  String? value,
  String? group,
  BrowseResourcesSort? sort,
  bool mine = false,
  int epoch = 0,
  Map<String, ResourceFile>? selected,
  void Function(ResourceFile, bool)? toggle,
  VoidCallback? reset,
}) {
  final api = c.session.api, slug = school ?? c.school;
  final draftsOnly = mine && c.param('tab') == 'drafts';
  final pages = Pages<({String? heading, Resource row})>(
    (cursor) async {
      final page = mine
          ? await api.myResources(cursor: cursor)
          : await api.browseResources(
              school: slug,
              cursor: cursor,
              courseId: courseId,
              directoryId: directoryId,
              categoryId: category,
              q: query.isEmpty ? null : query,
              field: value == null ? null : field,
              value: value,
              sort: sort,
            );
      final groups = <String?, List<Resource>>{};
      for (final item in page.items) {
        if (mine ? !item.mine : item.school != slug) {
          throw const FormatException();
        }
        if (draftsOnly &&
            !const {'draft', 'rejected'}.contains(item.version.state)) {
          continue;
        }
        final key = group == null
            ? null
            : (item.version.attributes?[group]?.toString() ?? '');
        (groups[key] ??= []).add(item);
      }
      return (
        items: [
          for (final e in groups.entries)
            for (final (i, r) in e.value.indexed)
              (heading: i == 0 ? e.key : null, row: r),
        ],
        next: page.nextCursor,
      );
    },
    (entry, reload) {
      final r = entry.row, v = r.version;
      final refresh = reset ?? reload;
      final heading = entry.heading;
      Future<void> visit(bool owner) async {
        await c.push<void>(
          c.route('resource', {
            'code': r.shortCode,
            'school': r.school,
            if (owner) 'mine': '1',
          }),
        );
        if (c.mounted && mine) refresh();
      }

      if (!mine &&
          sort != null &&
          selected == null &&
          reset == null &&
          group == null) {
        return ResourceCard(
          r,
          () => visit(false),
          menu: moderationMenu(c, r, refresh),
          favoriteButton: c.allowed('favorites') && !c.session.closing
              ? favorite(c, 'resource', r.id, compact: true)
              : null,
        );
      }
      return StackList([
        if (heading != null)
          Text(
            heading.isEmpty ? c.tr('common.notProvided') : heading,
            style: Theme.of(c).textTheme.titleMedium,
          ),
        ShFeedRow(
          StackList([
            ResourceCard(
              r,
              () => visit(mine),
              menu: moderationMenu(c, r, refresh),
              favoriteButton:
                  !mine && c.allowed('favorites') && !c.session.closing
                  ? favorite(c, 'resource', r.id, compact: true)
                  : null,
            ),
            if (mine) ...[
              Text('${c.tr(_stateKey(r))} · ${v.versionNo}'),
              if (v.decisionReason?.isNotEmpty == true) Text(v.decisionReason!),
            ] else if (v.description?.isNotEmpty == true)
              Text(
                v.description!,
                maxLines: 3,
                overflow: TextOverflow.ellipsis,
              ),
            if (selected != null || mine || reset != null)
              for (final file in v.files)
                if (selected != null && _deliverable(r) && !_locked(r))
                  CheckboxListTile(
                    value: selected.containsKey(file.id),
                    title: Text(file.displayName),
                    subtitle: Text(
                      formatBytes(file.sizeBytes),
                      textDirection: TextDirection.ltr,
                      style: const TextStyle(fontFeatures: tabular),
                    ),
                    onChanged: (on) => toggle!(file, on == true),
                  )
                else
                  Text(
                    '${file.displayName} · \u2066${formatBytes(file.sizeBytes)}\u2069',
                    style: Theme.of(c).textTheme.bodySmall
                        ?.copyWith(fontFeatures: tabular),
                  ),
            if (mine)
              Wrap(
                children: [
                  if (r.state == 'published')
                    Run(c.tr('resources.published'), () => visit(false)),
                  ..._ownerActions(c, r, refresh, onDelete: refresh),
                ],
              ),
          ]),
        ),
      ]);
    },
    grouped:
        !mine &&
        sort != null &&
        selected == null &&
        reset == null &&
        group == null,
    indent: 55,
    key: ValueKey((
      mine,
      slug,
      category,
      query,
      courseId,
      directoryId,
      field,
      value,
      sort,
      epoch,
    )),
  );
  if (mine || sort != null) return pages;
  return slivers([
    box(
      TextButton.icon(
        onPressed: () => c.visit('resources', {
          'school': slug,
          'course': ?courseId,
          if (query.isNotEmpty) 'q': query,
        }),
        icon: const ShIcon(ShIconName.slidersHorizontal),
        label: Text("${c.tr('resources.title')} · ${c.tr('common.filters')}"),
      ),
    ),
    pages,
  ]);
}
