import '../../core/ui.dart';
import '../groups/groups.dart';
import 'posts.dart';

bool squareEnabled(BuildContext c) =>
    c.enabled('community') ||
    c.enabled('groups') ||
    c.entries(MobileSlot.squareSections).isNotEmpty;
Widget square(BuildContext c) => const _Square();

class _Square extends StatefulWidget {
  const _Square();
  @override
  State<_Square> createState() => _SquareState();
}

class _SquareState extends State<_Square> {
  String? current;
  final seen = <String>{};
  final revisions = <String, int>{};
  @override
  Widget build(BuildContext c) {
    final extra = c.entries(MobileSlot.squareSections);
    final tabs = {
      if (c.enabled('community')) 'community': c.tr('mobile.discoverPosts'),
      if (c.enabled('groups')) 'groups': c.title('groups'),
      for (final e in extra) e.route: c.slotTitle(e),
    };
    final core = tabs.keys
        .where((k) => k == 'community' || k == 'groups')
        .toList();
    final active = core.contains(current) ? current : core.firstOrNull;
    void select(String key) {
      if (core.contains(key)) {
        setState(() => current = key);
        return;
      }
      final item = extra.firstWhere((e) => e.route == key);
      c.visit(key, item.params);
    }

    if (active == null) {
      return ShPageScaffold(
        title: c.title('square'),
        root: 'square',
        slivers: [
          if (extra.isEmpty) box(ShEmptyState(c.tr('notFound.disabled'))),
          for (final e in extra) box(c.slotRow(e)),
        ],
      );
    }
    seen.add(active);
    return IndexedStack(
      index: core.indexOf(active),
      children: [
        for (final name in core)
          if (!seen.contains(name))
            const SizedBox.shrink()
          else
            TickerMode(
              enabled: name == active,
              child: ShPageScaffold(
                key: ValueKey(name),
                active: name == active,
                root: 'square',
                title: c.title('square'),
                onRefresh: () async {
                  setState(() => revisions[name] = (revisions[name] ?? 0) + 1);
                },
                slivers: [
                  if (!c.session.member || c.school.isEmpty)
                    PinnedHeaderSliver(
                      child: ShSquareHeader(
                        ShTabBar(tabs, name, select, large: true),
                      ),
                    ),
                  if (!c.session.member || c.school.isEmpty)
                    box(accessPrompt(c, name))
                  else
                    KeyedSubtree(
                      key: ValueKey(revisions[name]),
                      child: name == 'community'
                          ? squareFeed(
                              ShTabBar(tabs, name, select, large: true),
                            )
                          : squareGroups(
                              ShTabBar(tabs, name, select, large: true),
                            ),
                    ),
                ],
              ),
            ),
      ],
    );
  }
}
