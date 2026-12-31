import '../../core/ui.dart';
import '../reviews/reviews.dart';
import '../resources/resources.dart' as resources show categories, resourceRows;
import 'catalog.dart';
import 'discovery.dart';

const categories = ['courses', 'resources', 'teachers', 'reviews'];
bool studyEnabled(BuildContext c) => categories.any(c.enabled);
Widget study(BuildContext c) => const _Study();

class _Study extends StatefulWidget {
  const _Study();
  @override
  State<_Study> createState() => _StudyState();
}

class _StudyState extends State<_Study> {
  String? selected;
  final seen = <String>{};
  final queries = <String, String>{};
  final revisions = <String, int>{};
  String reviewSort = 'recent', reviewKind = '', resourceCategory = '';
  Future<void> filter(BuildContext c, String name, String query) async {
    final reviews = name == 'reviews';
    var value = reviews ? reviewKind : resourceCategory;
    final school = c.school;
    final applied = await ShFilterSheet.open(
      c,
      reset: () => value = '',
      builder: (sheet, set) => Column(
        children: [
          if (reviews)
            ShSelectRow(c.tr('study.reviews'), value, {
              '': c.tr('common.all'),
              for (final kind in [
                ListReviewsKind.course,
                ListReviewsKind.mentor,
              ])
                kind.value: c.tr('academic.kind.${kind.value}'),
            }, (v) => set(() => value = v))
          else ...[
            Load(
              () => c.session.api.resourceMeta(school: school),
              (meta, _) => ShSelectRow(c.tr('resources.category'), value, {
                '': c.tr('common.all'),
                ...resources.categories(c, meta),
              }, (v) => set(() => value = v)),
            ),
            directoryLink(c, sheet, 'resources', ShIconName.slidersHorizontal, {
              'school': school,
              if (query.isNotEmpty) 'q': query,
            }),
          ],
          ...studyLinks(c, sheet),
        ],
      ),
    );
    if (mounted && applied) {
      setState(() {
        if (reviews) {
          reviewKind = value;
        } else {
          resourceCategory = value;
        }
      });
    }
  }

  BrowseResourcesSort resourceSort = BrowseResourcesSort.recent;

  @override
  Widget build(BuildContext c) {
    final tabs = {
      for (final name in categories)
        if (c.enabled(name))
          name: switch (name) {
            'resources' => c.tr('browse.resourcesShort'),
            'reviews' => c.tr('study.reviews'),
            _ => c.title(name),
          },
    };
    if (tabs.isEmpty) {
      return ShPageScaffold(
        title: c.title('study'),
        root: 'study',
        slivers: [box(ShEmptyState(c.tr('notFound.disabled')))],
      );
    }
    final active = tabs.containsKey(selected) ? selected! : tabs.keys.first;
    seen.add(active);
    return IndexedStack(
      index: tabs.keys.toList().indexOf(active),
      children: [
        for (final name in tabs.keys)
          if (seen.contains(name))
            TickerMode(
              enabled: name == active,
              child: _page(c, name, tabs, name == active),
            )
          else
            const SizedBox.shrink(),
      ],
    );
  }

  Widget _page(
    BuildContext c,
    String name,
    Map<String, String> tabs,
    bool active,
  ) {
    final q = queries[name] ?? '';
    void search(String value) {
      if ((!c.session.member || c.school.isEmpty) &&
          value.isNotEmpty &&
          !shortCodePattern.hasMatch(value)) {
        setState(() => queries[name] = value);
        c.visit(c.enabled('search') ? 'search' : name, {'q': value});
        return;
      }
      if (shortCodePattern.hasMatch(value)) {
        openTarget(
          c,
          switch (name) {
            'teachers' => 'teacher',
            'resources' => 'resource',
            'reviews' => 'review',
            _ => 'course',
          },
          value,
          c.school,
        );
      } else if (name == 'reviews' && value.isNotEmpty && c.enabled('search')) {
        c.visit('search', {'q': value, 'kind': 'review'});
      } else {
        setState(() => queries[name] = value);
      }
    }

    final tabsBar = ShTabBar(
      tabs,
      name,
      (v) => setState(() => selected = v),
      large: true,
    );
    final field = ShSearchField(
      hint: c.tr('study.search'),
      initial: q,
      onSubmit: search,
    );
    final member = c.session.member && c.school.isNotEmpty;
    final directory = name == 'courses' || name == 'teachers';
    final reviews = name == 'reviews';
    final sort = reviews ? reviewSort : resourceSort.value;
    final sorts = reviews
        ? reviewSorts(c)
        : {'recent': c.tr('resources.recent'), 'title': c.tr('resources.name')};
    return ShPageScaffold(
      key: ValueKey(name),
      active: active,
      root: 'study',
      title: c.title('study'),
      onRefresh: () async {
        setState(() => revisions[name] = (revisions[name] ?? 0) + 1);
      },
      slivers: [
        if (!member) ...[
          PinnedHeaderSliver(
            child: DirectoryHeader(
              tabs: tabsBar,
              field: field,
              sort: '',
              sorts: const {},
              onSort: (_) {},
              open: () => c.visit(name),
            ),
          ),
          box(accessPrompt(c, name)),
        ] else if (directory)
          CatalogDirectory(
            teachers: name == 'teachers',
            query: q,
            searchField: field,
            tabs: tabsBar,
            revision: revisions[name] ?? 0,
          )
        else ...[
          PinnedHeaderSliver(
            child: DirectoryHeader(
              field: field,
              tabs: tabsBar,
              sort: sort,
              sorts: sorts,
              onSort: (v) => setState(() {
                if (reviews) {
                  reviewSort = v;
                } else {
                  resourceSort = BrowseResourcesSort.fromJson(v);
                }
              }),
              open: () => filter(c, name, q),
              count: (reviews ? reviewKind : resourceCategory).isEmpty ? 0 : 1,
            ),
          ),
          KeyedSubtree(
            key: ValueKey((
              name,
              q,
              revisions[name],
              sort,
              reviews ? reviewKind : resourceCategory,
            )),
            child: reviews
                ? reviewList(
                    c,
                    school: c.school,
                    showFilters: false,
                    initialSort: reviewSort,
                    filterKind: reviewKind.isEmpty
                        ? null
                        : ListReviewsKind.fromJson(reviewKind),
                  )
                : resources.resourceRows(
                    c,
                    query: q,
                    sort: resourceSort,
                    category: resourceCategory.isEmpty
                        ? null
                        : resourceCategory,
                  ),
          ),
        ],
      ],
    );
  }
}
