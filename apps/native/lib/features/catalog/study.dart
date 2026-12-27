import '../../core/ui.dart';
import '../reviews/reviews.dart';
import '../resources/resources.dart' show resourceRows;
import 'catalog.dart';

const categories = ['courses', 'teachers', 'resources', 'reviews'];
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
  final queries = <String, String>{}, sorts = <String, String>{};
  final revisions = <String, int>{};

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
            _page(c, name, tabs, name == active)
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
    final sort = sorts[name] ?? 'name';
    final directory = name == 'teachers' || name == 'courses';
    void search(String value) {
      if (RegExp(r'^[1-9]\d{9}$').hasMatch(value)) {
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
        c.visit('search', {'q': value});
      } else {
        setState(() => queries[name] = value);
      }
    }

    return ShPageScaffold(
      key: ValueKey(name),
      active: active,
      root: 'study',
      title: c.title('study'),
      onRefresh: () async {
        setState(() => revisions[name] = (revisions[name] ?? 0) + 1);
      },
      slivers: [
        box(
          ShSearchField(
            hint: c.tr('study.search'),
            initial: q,
            onSubmit: search,
          ),
        ),
        box(ShPillBar(tabs, name, (v) => setState(() => selected = v))),
        box(
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                if (c.enabled('recentCourses'))
                  TextButton.icon(
                    onPressed: () => c.visit('recentCourses'),
                    icon: const Icon(Icons.history, size: 18),
                    label: Text(c.tr('browse.recentlyViewed')),
                  ),
                if (c.enabled('wiki'))
                  TextButton.icon(
                    onPressed: () => c.visit('wiki'),
                    icon: const Icon(Icons.menu_book_outlined, size: 18),
                    label: Text(c.title('wiki')),
                  ),
                if (c.enabled('compare'))
                  TextButton.icon(
                    onPressed: () => c.visit('compare'),
                    icon: const Icon(Icons.compare_arrows, size: 18),
                    label: Text(c.title('compare')),
                  ),
              ],
            ),
          ),
        ),
        if (!c.session.member || c.school.isEmpty)
          box(accessPrompt(c, name))
        else ...[
          if (directory)
            box(
              ShPillBar(
                {
                  'name': c.tr('browse.byName'),
                  'reviews': c.tr('browse.mostReviews'),
                  'recommend': c.tr('browse.mostRecommended'),
                },
                sort,
                (v) => setState(() => sorts[name] = v),
              ),
            ),
          KeyedSubtree(
            key: ValueKey((name, q, sort, revisions[name])),
            child: switch (name) {
              'resources' => resourceRows(c, query: q),
              'reviews' => reviewList(c, school: c.school),
              _ => directoryRows(
                c,
                teachers: name == 'teachers',
                query: q,
                sort: sort,
              ),
            },
          ),
        ],
      ],
    );
  }
}
