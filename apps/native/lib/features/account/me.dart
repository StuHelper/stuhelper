import 'dart:async';

import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../moderation/rules.dart' show moderationScopes;
import '../reviews/reviews.dart';

Widget me(BuildContext c) => _Me(c.session.user);

class _Me extends StatefulWidget {
  const _Me(this.user);
  final Principal? user;
  @override
  State<_Me> createState() => _MeState();
}

class _MeState extends State<_Me> {
  String? selected;
  int revision = 0;
  @override
  Widget build(BuildContext c) {
    final s = c.session, user = widget.user;
    final identity = c.entries(MobileSlot.profileIdentity);
    final services = c.entries(MobileSlot.profileServices);
    final tabs = {
      if (c.allowed('favorites')) 'favorites': c.tr('browse.favorites'),
      if (c.allowed('drafts') ||
          c.allowed('community') ||
          c.allowed('resources'))
        'published': c.tr('me.published'),
      if (c.allowed('drafts') || c.allowed('resources'))
        'drafts': c.tr('me.draftNormal'),
    };
    final tab = tabs.containsKey(selected) ? selected : tabs.keys.firstOrNull;
    final rows = [
      if (tab == 'favorites') c.routeRow('favorites', Icons.bookmark_outline),
      if (tab == 'published') ...[
        if (c.allowed('drafts'))
          c.routeRow(
            'drafts',
            Icons.rate_review_outlined,
            params: {'tab': 'published'},
          ),
        if (c.allowed('community'))
          c.routeRow(
            'community',
            Icons.forum_outlined,
            label: c.tr('community.mine'),
            params: {'mine': '1'},
          ),
        if (c.allowed('resources'))
          c.routeRow(
            'resources',
            Icons.folder_outlined,
            label: c.tr('resources.mine'),
            params: {'mine': '1'},
          ),
        if (c.allowed('reviewVotes'))
          c.routeRow('reviewVotes', Icons.thumb_up_outlined),
      ],
      if (tab == 'drafts') ...[
        if (c.allowed('drafts'))
          c.routeRow(
            'drafts',
            Icons.edit_note,
            label: c.tr('me.reviewTabs.drafts'),
            params: {'tab': 'drafts'},
          ),
        if (c.allowed('resources'))
          c.routeRow(
            'resources',
            Icons.folder_outlined,
            label: c.tr('me.resourceDrafts'),
            params: {'mine': '1'},
          ),
      ],
    ];
    return ShPageScaffold(
      title: c.title('me'),
      root: 'me',
      onRefresh: () async {
        await s.recheck();
        if (mounted) setState(() => revision++);
      },
      slivers: [
        if (user == null)
          box(accessPrompt(c, 'auth'))
        else ...[
          box(
            ShCard(
              Column(
                children: [
                  Row(
                    children: [
                      CircleAvatar(
                        backgroundColor: c.accent,
                        foregroundColor: c.dark
                            ? ShDarkTokens.bg
                            : ShLightTokens.surface,
                        radius: 27,
                        child: Text(
                          (user.displayName.isEmpty
                                  ? user.username
                                  : user.displayName)
                              .characters
                              .first,
                          style: const TextStyle(fontSize: 23),
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              user.displayName,
                              style: const TextStyle(
                                fontSize: ShSharedTokens.textHeadline,
                                fontWeight: FontWeight.bold,
                              ),
                            ),
                            Text(
                              '@${user.username}',
                              textDirection: TextDirection.ltr,
                              style: TextStyle(color: c.secondary),
                            ),
                            if (s.currentSchool case final school?)
                              Text(
                                school.name,
                                style: TextStyle(
                                  color: c.secondary,
                                  fontSize: ShSharedTokens.textSm,
                                ),
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  Align(
                    alignment: AlignmentDirectional.centerEnd,
                    child: TextButton.icon(
                      onPressed: () => c.visit('profile'),
                      icon: const Icon(Icons.edit_outlined, size: 17),
                      label: Text(c.tr('me.profile.edit')),
                    ),
                  ),
                  for (final e in identity) c.slotRow(e),
                ],
              ),
              color: c.soft,
            ),
          ),
          if (services.isNotEmpty)
            box(
              ShCard(
                Column(children: services.map(c.slotRow).toList()),
                inset: 0,
              ),
            ),
          if (c.allowed('triage'))
            box(_Workbench(key: ValueKey((s.schoolEpoch, revision)))),
          if (tabs.isNotEmpty) ...[
            box(ShPillBar(tabs, tab!, (v) => setState(() => selected = v))),
            box(ShCard(Column(children: rows), inset: 0)),
            if (tab == 'favorites')
              Pages<FavoriteItem>(
                (cursor) async {
                  final page = await s.api.listFavoriteItems(cursor: cursor);
                  return (items: page.items, next: page.nextCursor);
                },
                (item, _) => ShCard(
                  ShCompactRow(
                    item.titleSnapshot,
                    caption: item.available
                        ? item.targetCode
                        : c.tr('favorites.unavailable'),
                    onTap: item.available
                        ? () => openTarget(
                            c,
                            item.targetKind.value,
                            item.targetCode,
                            item.schoolSlug,
                          )
                        : null,
                  ),
                  inset: 0,
                ),
                key: ValueKey(revision),
              )
            else if (c.allowed('drafts'))
              KeyedSubtree(
                key: ValueKey((tab, revision)),
                child: drafts(c, section: tab),
              ),
          ],
        ],
      ],
    );
  }
}

class _Workbench extends StatefulWidget {
  const _Workbench({super.key});
  @override
  State<_Workbench> createState() => _WorkbenchState();
}

class _WorkbenchState extends State<_Workbench> {
  late final s = context.session;
  int? waiting;
  String? error;
  int generation = 0;

  @override
  void initState() {
    super.initState();
    s.sensitive.addListener(clear);
    s.foreground.addListener(resume);
    unawaited(load());
  }

  void clear() {
    generation++;
    setState(() {
      waiting = null;
      error = null;
    });
  }

  void resume() {
    if (s.foreground.value) unawaited(load());
  }

  @override
  void dispose() {
    s.sensitive.removeListener(clear);
    s.foreground.removeListener(resume);
    super.dispose();
  }

  Future<void> load() async {
    if (!s.foreground.value || !context.allowed('triage')) return;
    final seq = ++generation;
    final scope = moderationScopes(s.user, s.http.school).first;
    try {
      final summary = await s.api.moderationSummary(
        school: scope.school.isEmpty ? null : scope.school,
        campus: scope.campus.isEmpty ? null : scope.campus,
        module: scope.module.isEmpty ? null : scope.module,
      );
      if (mounted && seq == generation && context.allowed('triage')) {
        setState(() => waiting = summary.waiting);
      }
    } catch (e) {
      if (mounted && seq == generation) setState(() => error = problemKey(e));
    }
  }

  @override
  Widget build(BuildContext c) => ShCard(
    ShCompactRow(
      c.title('triage'),
      icon: Icons.fact_check_outlined,
      caption: waiting != null
          ? c.tr('me.waiting', {'count': waiting})
          : error == null
          ? ''
          : c.tr(error!),
      onTap: () async {
        await c.push<void>(c.route('triage'));
        if (mounted) await load();
      },
    ),
    inset: 0,
  );
}
