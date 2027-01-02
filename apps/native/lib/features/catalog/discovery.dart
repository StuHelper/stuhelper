import '../../core/ui.dart';
import 'catalog.dart';
import 'recent_courses.dart';

String searchText(String input) =>
    String.fromCharCodes(input.trim().runes.take(200));

Widget directoryLink(
  BuildContext c,
  BuildContext sheet,
  String name,
  ShIconName icon, [
  Map<String, String> params = const {},
]) => ShCompactRow(
  name == 'recentCourses' ? c.tr('browse.recentlyViewed') : c.title(name),
  icon: icon,
  onTap: () {
    Navigator.pop(sheet);
    if (c.mounted) c.visit(name, params);
  },
);

List<Widget> studyLinks(BuildContext c, BuildContext sheet) => [
  if (c.enabled('compare') && c.enabled('courses'))
    directoryLink(c, sheet, 'compare', ShIconName.arrowLeftRight),
  if (c.enabled('schedule'))
    directoryLink(c, sheet, 'schedule', ShIconName.calendarDays),
  if (c.allowed('notifications'))
    directoryLink(c, sheet, 'notifications', ShIconName.bell),
  if (c.enabled('recentCourses'))
    directoryLink(c, sheet, 'recentCourses', ShIconName.history),
  if (c.enabled('wiki')) directoryLink(c, sheet, 'wiki', ShIconName.bookOpen),
];

class DirectoryHeader extends StatelessWidget {
  const DirectoryHeader({
    super.key,
    required this.field,
    this.tabs,
    required this.sort,
    required this.sorts,
    required this.onSort,
    required this.open,
    this.count = 0,
    this.total,
  });
  final Widget field;
  final Widget? tabs;
  final String sort;
  final Map<String, String> sorts;
  final ValueChanged<String> onSort;
  final VoidCallback open;
  final int count;
  final int? total;
  @override
  Widget build(BuildContext c) {
    final narrow = MediaQuery.sizeOf(c).width < 390;
    final compare = tabs != null && c.enabled('compare') && c.enabled('courses')
        ? ShNavButton(
            const ShIcon(ShIconName.arrowLeftRight, size: 17),
            c.title('compare'),
            () => c.visit('compare'),
          )
        : null;
    return Material(
      color: c.surface,
      child: Column(
        children: [
          if (tabs != null)
            ShNav(
              tabs!,
              hairline: false,
              leading: c.enabled('schedule')
                  ? MediaQuery.sizeOf(c).width < 410 ||
                            c.tr('mobile.timetable').runes.length > 4
                        ? IconButton(
                            key: const ValueKey('study-schedule-pill'),
                            tooltip: c.tr('mobile.timetable'),
                            style: IconButton.styleFrom(
                              backgroundColor: c.soft,
                              foregroundColor: c.accent,
                              minimumSize: const Size.square(44),
                            ),
                            onPressed: () => c.visit('schedule'),
                            icon: const ShIcon(
                              ShIconName.calendarDays,
                              size: 18,
                            ),
                          )
                        : TextButton(
                            key: const ValueKey('study-schedule-pill'),
                            onPressed: () => c.visit('schedule'),
                            style: TextButton.styleFrom(
                              backgroundColor: c.soft,
                              foregroundColor: c.accent,
                              minimumSize: const Size.square(44),
                              padding: const EdgeInsets.symmetric(
                                horizontal: 6,
                                vertical: 3,
                              ),
                              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                            ),
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              spacing: 3,
                              children: [
                                const ShIcon(ShIconName.calendarDays, size: 12),
                                Flexible(
                                  child: Text(
                                    c.tr('mobile.timetable'),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(
                                      fontSize: 11.5,
                                      fontWeight: FontWeight.w500,
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          )
                  : null,
              actions: [
                if (!narrow && compare != null) compare,
                ShFilterButton(count, open, compact: true),
              ],
            ),
          Padding(
            padding: EdgeInsets.fromLTRB(
              tabs == null ? 0 : 12,
              5,
              tabs == null ? 0 : 12,
              0,
            ),
            child: Row(
              spacing: 5,
              children: [
                Expanded(child: field),
                if (narrow && compare != null) compare,
                if (tabs == null) ShFilterButton(count, open, compact: true),
              ],
            ),
          ),
          if (sorts.isNotEmpty && MediaQuery.viewInsetsOf(c).bottom == 0)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10),
              child: Row(
                spacing: 10,
                children: [
                  Expanded(
                    child: ShFilterChipBar(
                      {
                        if (sorts.containsKey('reviews'))
                          'reviews': c.tr('mobile.popular'),
                        if (sorts.containsKey('recommend'))
                          'recommend': c.tr('mobile.byRating'),
                        for (final item in sorts.entries)
                          if (!{'reviews', 'recommend'}.contains(item.key))
                            item.key: item.value,
                      },
                      sort,
                      onSort,
                      sort: true,
                    ),
                  ),
                  if (total != null)
                    Text(
                      '$total',
                      style: TextStyle(
                        color: c.tokens.label2,
                        fontSize: 11.5,
                        fontFeatures: tabular,
                      ),
                    ),
                ],
              ),
            ),
          const ShHairline(),
        ],
      ),
    );
  }
}

class CatalogDirectory extends StatefulWidget {
  const CatalogDirectory({
    super.key,
    required this.teachers,
    this.query,
    this.searchField,
    this.tabs,
    this.revision = 0,
  });
  final Widget? searchField, tabs;
  final int revision;
  final bool teachers;
  // The study tab supplies its shared search field. Standalone routes own theirs.
  final String? query;
  @override
  State<CatalogDirectory> createState() => _CatalogDirectoryState();
}

class _CatalogDirectoryState extends State<CatalogDirectory> {
  late String query = context.param('q');
  int? total;
  Object? countScope;
  Department? department;
  late String sort = widget.tabs == null ? 'name' : 'reviews',
      campus = '',
      category = '',
      nature = '';

  @override
  Widget build(BuildContext c) {
    final q = String.fromCharCodes(
      (widget.query ?? query).trim().runes.take(128),
    );
    final school = c.school;
    final teacher = widget.teachers;
    final filtered = [
      campus,
      department?.id ?? '',
      category,
      nature,
    ].where((v) => v.isNotEmpty).length;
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
    Future<void> open() async {
      var nextCampus = campus,
          nextDepartment = department,
          nextCategory = category,
          nextNature = nature;
      final applied = await ShFilterSheet.open(
        c,
        reset: () {
          nextCampus = nextCategory = nextNature = '';
          nextDepartment = null;
        },
        builder: (sheet, set) => Column(
          children: [
            Load(
              () async {
                final data = await c.session.api.getSchool(school: school);
                if (data.slug != school) throw const FormatException();
                return data;
              },
              (data, _) => Column(
                children: [
                  if (data.campuses.isNotEmpty)
                    ShSelectRow(c.tr('catalog.campus'), nextCampus, {
                      '': c.tr('catalog.allCampuses'),
                      for (final item in data.campuses) item.slug: item.name,
                    }, (v) => set(() => nextCampus = v)),
                  if (data.departments.isNotEmpty)
                    ShSelectRow(
                      c.tr('academic.directory.department'),
                      nextDepartment?.id ?? '',
                      {
                        '': c.tr('common.all'),
                        for (final item in data.departments) item.id: item.name,
                      },
                      (v) => set(
                        () => nextDepartment = data.departments
                            .where((d) => d.id == v)
                            .firstOrNull,
                      ),
                    ),
                  if (!teacher && data.categories.isNotEmpty)
                    ShSelectRow(
                      c.tr('academic.directory.category'),
                      nextCategory,
                      {
                        '': c.tr('common.all'),
                        for (final item in data.categories)
                          if (item.filterHidden != true &&
                              (item.filterCategoryId == null ||
                                  item.id == item.filterCategoryId))
                            item.id:
                                item.localizedNames?[Localizations.localeOf(c)
                                    .toLanguageTag()] ??
                                item.name,
                      },
                      (v) => set(() => nextCategory = v),
                    ),
                  if (!teacher && data.natures.isNotEmpty)
                    ShSelectRow(c.tr('academic.directory.nature'), nextNature, {
                      '': c.tr('common.all'),
                      for (final item in data.natures) item.id: item.name,
                    }, (v) => set(() => nextNature = v)),
                ],
              ),
              key: ValueKey(school),
            ),
            if (widget.tabs != null) ...studyLinks(c, sheet),
          ],
        ),
      );
      if (mounted && applied) {
        setState(() {
          campus = nextCampus;
          department = nextDepartment;
          category = nextCategory;
          nature = nextNature;
        });
      }
    }

    final denialEpoch = c.session.denialEpoch;
    final scope = (
      school,
      q,
      teacher,
      activeSort,
      widget.revision,
      campus,
      department?.id,
      category,
      nature,
      denialEpoch,
    );
    if (scope != countScope) {
      countScope = scope;
      total = null;
    }
    return slivers([
      PinnedHeaderSliver(
        child: DirectoryHeader(
          field:
              widget.searchField ??
              ShSearchField(
                initial: q,
                onSubmit: (v) => setState(() => query = v),
              ),
          tabs: widget.tabs,
          sort: activeSort,
          sorts: sorts,
          onSort: (v) => setState(() => sort = v),
          open: open,
          count: filtered,
          total: total,
        ),
      ),
      if (filtered > 0)
        box(
          Wrap(
            spacing: 6,
            children: [
              if (campus.isNotEmpty)
                InputChip(
                  label: Text(c.tr('catalog.campus')),
                  onDeleted: () => setState(() => campus = ''),
                ),
              if (department case final selected?)
                InputChip(
                  label: Text(selected.name),
                  onDeleted: () => setState(() => department = null),
                ),
              if (category.isNotEmpty)
                InputChip(
                  label: Text(c.tr('resources.category')),
                  onDeleted: () => setState(() => category = ''),
                ),
              if (nature.isNotEmpty)
                InputChip(
                  label: Text(c.tr('academic.directory.nature')),
                  onDeleted: () => setState(() => nature = ''),
                ),
            ],
          ),
        ),
      KeyedSubtree(
        key: ValueKey((
          school,
          q,
          teacher,
          activeSort,
          widget.revision,
          campus,
          department?.id,
          category,
          nature,
        )),
        child: directoryRows(
          c,
          teachers: teacher,
          onTotal: (value) {
            if (mounted &&
                c.session.denialEpoch == denialEpoch &&
                scope == countScope &&
                total != value) {
              setState(() => total = value);
            }
          },
          query: q,
          sort: activeSort,
          campus: campus.isEmpty ? null : campus,
          department: department?.id,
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
              icon: const ShIcon(ShIconName.slidersHorizontal),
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
            RecentCoursesSection(
              school: scope,
              title: c.tr('compare.recentCourses'),
              item: (item) => Tile(
                item.name,
                caption: item.courseCode,
                onTap: () =>
                    openTarget(c, 'course', item.shortCode, item.school),
              ),
            ),
          ),
      ] else ...[
        if (shortCodePattern.hasMatch(q))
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
