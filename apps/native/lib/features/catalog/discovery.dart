import '../../core/ui.dart';
import 'catalog.dart';

String searchText(String input) =>
    String.fromCharCodes(input.trim().runes.take(200));

class CatalogDirectory extends StatefulWidget {
  const CatalogDirectory({super.key, required this.teachers, this.query});
  final bool teachers;
  // The study tab supplies its shared search field. Standalone routes own theirs.
  final String? query;
  @override
  State<CatalogDirectory> createState() => _CatalogDirectoryState();
}

class _CatalogDirectoryState extends State<CatalogDirectory> {
  late String query = context.param('q');
  String sort = 'name',
      campus = '',
      department = '',
      category = '',
      nature = '';
  bool expanded = false;
  @override
  Widget build(BuildContext c) {
    final q = searchText(widget.query ?? query);
    final school = c.school;
    final teacher = widget.teachers;
    final filtered = [
      campus,
      department,
      category,
      nature,
    ].any((v) => v.isNotEmpty);
    final sorts = {
      'name': c.tr('browse.byName'),
      if (!teacher) 'code': c.tr('catalog.byCode'),
      'recent': c.tr('catalog.byRecent'),
      if (c.allowed('reviews')) ...{
        'reviews': c.tr('browse.mostReviews'),
        'recommend': c.tr('browse.mostRecommended'),
      },
    };
    final activeSort = sorts.containsKey(sort) ? sort : 'name';
    return slivers([
      if (widget.query == null)
        box(
          ShSearchField(initial: q, onSubmit: (v) => setState(() => query = v)),
        ),
      box(
        Row(
          children: [
            IconButton(
              tooltip: c.tr('common.filters'),
              isSelected: expanded || filtered,
              icon: const Icon(Icons.filter_list),
              onPressed: () => setState(() => expanded = !expanded),
            ),
            Expanded(
              child: widget.query == null
                  ? Choice(
                      c.tr('browse.sort'),
                      activeSort,
                      sorts,
                      (v) => setState(() => sort = v),
                    )
                  : ShPillBar(
                      sorts,
                      activeSort,
                      (v) => setState(() => sort = v),
                    ),
            ),
          ],
        ),
      ),
      if (expanded)
        box(
          Load(
            () async {
              final data = await c.session.api.getSchool(school: school);
              if (data.slug != school) throw const FormatException();
              return data;
            },
            (data, _) => StackList([
              if (data.campuses.isNotEmpty)
                Choice(c.tr('catalog.campus'), campus, {
                  '': c.tr('catalog.allCampuses'),
                  for (final item in data.campuses) item.slug: item.name,
                }, (v) => setState(() => campus = v)),
              if (data.departments.isNotEmpty)
                Choice(c.tr('academic.directory.department'), department, {
                  '': c.tr('common.all'),
                  for (final item in data.departments) item.id: item.name,
                }, (v) => setState(() => department = v)),
              if (!teacher && data.categories.isNotEmpty)
                Choice(c.tr('academic.directory.category'), category, {
                  '': c.tr('common.all'),
                  for (final item in data.categories) item.id: item.name,
                }, (v) => setState(() => category = v)),
              if (!teacher && data.natures.isNotEmpty)
                Choice(c.tr('academic.directory.nature'), nature, {
                  '': c.tr('common.all'),
                  for (final item in data.natures) item.id: item.name,
                }, (v) => setState(() => nature = v)),
            ]),
            key: ValueKey(school),
          ),
        ),
      if (filtered)
        box(
          TextButton(
            onPressed: () =>
                setState(() => campus = department = category = nature = ''),
            child: Text(c.tr('common.clearFilters')),
          ),
        ),
      KeyedSubtree(
        key: ValueKey((
          school,
          q,
          teacher,
          activeSort,
          campus,
          department,
          category,
          nature,
        )),
        child: directoryRows(
          c,
          teachers: teacher,
          query: q,
          sort: activeSort,
          campus: campus.isEmpty ? null : campus,
          department: department.isEmpty ? null : department,
          category: category.isEmpty ? null : category,
          nature: nature.isEmpty ? null : nature,
        ),
      ),
    ]);
  }
}

class CatalogSearch extends StatefulWidget {
  const CatalogSearch({super.key});
  @override
  State<CatalogSearch> createState() => _CatalogSearchState();
}

class _CatalogSearchState extends State<CatalogSearch> {
  late String q = searchText(context.param('q')), kind = context.param('kind');
  String school = '', campus = '', popular = 'course';
  bool showScope = false;
  @override
  Widget build(BuildContext c) {
    final api = c.session.api;
    final kinds = {
      '': c.tr('search.all'),
      for (final item in SearchHitKind.values)
        if (c.allowed(
          item == SearchHitKind.school ? 'courses' : targetPage(item.value)!,
        ))
          item.value: c.tr('search.kinds.${item.value}'),
    };
    final current = kinds.containsKey(kind) ? kind : '';
    final schools = c.session.schools;
    final campuses =
        schools.where((e) => e.slug == school).firstOrNull?.campuses ??
        const <Campus>[];
    final scope = school.isNotEmpty
        ? school
        : c.school.isNotEmpty
        ? c.school
        : schools.firstOrNull?.slug ?? '';
    final popularKinds = {
      for (final k in ListPopularSearchKind.values)
        if (kinds.containsKey(k.value)) k.value: kinds[k.value]!,
    };
    final tab = popularKinds.containsKey(popular)
        ? popular
        : popularKinds.keys.firstOrNull;
    return slivers([
      box(
        ShSearchField(
          initial: q,
          hint: c.tr('search.placeholderShort'),
          onSubmit: (s) => setState(() => q = searchText(s)),
        ),
      ),
      box(
        Row(
          children: [
            IconButton(
              icon: const Icon(Icons.filter_list),
              tooltip: c.tr('common.filters'),
              isSelected: showScope || school.isNotEmpty,
              onPressed: () => setState(() => showScope = !showScope),
            ),
            Expanded(
              child: ShPillBar(kinds, current, (v) => setState(() => kind = v)),
            ),
          ],
        ),
      ),
      if (showScope)
        box(
          StackList([
            Choice(
              c.tr('catalog.school'),
              school,
              {'': c.tr('search.all'), for (final s in schools) s.slug: s.name},
              (v) => setState(() {
                school = v;
                campus = '';
              }),
            ),
            if (campuses.isNotEmpty)
              Choice(c.tr('catalog.campus'), campus, {
                '': c.tr('catalog.allCampuses'),
                for (final item in campuses) item.slug: item.name,
              }, (v) => setState(() => campus = v)),
          ]),
        ),
      if (school.isNotEmpty || current.isNotEmpty)
        box(
          TextButton(
            child: Text(c.tr('common.clearFilters')),
            onPressed: () => setState(() => school = campus = kind = ''),
          ),
        ),
      if (q.isEmpty) ...[
        box(Text(c.tr('search.typeToSearch'))),
        if (scope.isNotEmpty && tab != null) ...[
          box(ShSectionHeader(c.tr('search.popular.title'))),
          box(ShPillBar(popularKinds, tab, (v) => setState(() => popular = v))),
          box(
            Load(
              () => api.listPopularSearch(
                school: scope,
                kind: ListPopularSearchKind.fromJson(tab),
                limit: 10,
              ),
              (pop, _) => StackList([
                if (pop.items.isEmpty) Text(c.tr('search.popular.empty')),
                for (final item in pop.items)
                  if (item.kind.value == tab)
                    Tile(
                      item.name,
                      caption: [
                        item.code,
                        item.subtitle,
                      ].where((v) => v.isNotEmpty).join(' · '),
                      onTap: () =>
                          openTarget(c, item.kind.value, item.shortCode, scope),
                    ),
              ]),
              key: ValueKey((scope, tab)),
            ),
          ),
        ],
        if (scope.isNotEmpty && c.allowed('recentCourses'))
          box(
            ExpansionTile(
              title: Text(c.tr('compare.recentCourses')),
              children: [
                Load(
                  () => api.listRecentCourses(school: scope, limit: 12),
                  (items, _) => StackList([
                    if (items == null || items.isEmpty)
                      Text(c.tr('common.empty')),
                    for (final item in items ?? const <RecentCourse>[])
                      if (item.school == scope)
                        Tile(
                          item.name,
                          caption: item.courseCode,
                          onTap: () => openTarget(
                            c,
                            'course',
                            item.shortCode,
                            item.school,
                          ),
                        ),
                  ]),
                  key: ValueKey(scope),
                ),
              ],
            ),
          ),
      ] else ...[
        if (RegExp(r'^[1-9]\d{9}$').hasMatch(q))
          box(
            Wrap(
              children: [
                for (final k in kinds.keys)
                  if (k.isNotEmpty &&
                      k != 'school' &&
                      (current.isEmpty || current == k) &&
                      (k != 'wiki' || scope.isNotEmpty))
                    TextButton(
                      onPressed: () => openTarget(c, k, q, scope),
                      child: Text(kinds[k]!),
                    ),
              ],
            ),
          ),
        Pages<SearchHit>(
          (cursor) async {
            final page = await api.searchCatalog(
              q: q,
              cursor: cursor,
              school: school.isEmpty ? null : school,
              campus: campus.isEmpty ? null : campus,
              kind: current.isEmpty
                  ? null
                  : SearchCatalogKind.fromJson(current),
            );
            return (
              items: page.items
                  .where((r) => kinds.containsKey(r.kind.value))
                  .toList(),
              next: page.nextCursor,
            );
          },
          (hit, _) => Tile(
            hit.name,
            caption: [
              kinds[hit.kind.value],
              hit.school,
              hit.shortCode,
              hit.code,
              if (hit.kind == SearchHitKind.post && hit.title != null)
                c.tr('community.${hit.title}')
              else
                hit.title,
              hit.department,
              hit.category,
              if (hit.credits != null)
                c.tr('academic.subject.credits', {'credits': hit.credits}),
            ].whereType<String>().where((v) => v.isNotEmpty).join(' · '),
            onTap: () =>
                openTarget(c, hit.kind.value, hit.shortCode ?? '', hit.school),
          ),
          key: ValueKey((q, current, school, campus)),
          emptyKey: 'search.noMatch',
        ),
      ],
    ]);
  }
}
