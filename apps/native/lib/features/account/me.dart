import 'dart:async';

import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../moderation/rules.dart' show QueueScope, moderationScopes;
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
    final scope = s.member && c.allowed('triage')
        ? moderationScopes(s.user, s.http.school).firstOrNull
        : null;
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
                            Semantics(
                              link: true,
                              label: c.tr('profile.openPublic'),
                              child: InkWell(
                                onTap: () => c.visit('publicProfile', {
                                  'username': user.username,
                                }),
                                child: Text(
                                  '@${user.username}',
                                  textDirection: TextDirection.ltr,
                                  style: TextStyle(color: c.secondary),
                                ),
                              ),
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
          if (scope != null)
            box(_Workbench(scope, key: ValueKey((s.schoolEpoch, revision)))),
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
                    !item.available &&
                            item.targetKind == FavoriteItemTargetKind.wiki
                        ? c.tr('search.kinds.wiki')
                        : item.titleSnapshot,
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
  const _Workbench(this.scope, {super.key});
  final QueueScope scope;
  @override
  State<_Workbench> createState() => _WorkbenchState();
}

class _WorkbenchState extends State<_Workbench> {
  late final s = context.session;
  int? waiting;
  String? error;
  int generation = 0;
  bool visible = false, needsLoad = true;

  bool get authorized =>
      s.member &&
      context.allowed('triage') &&
      moderationScopes(s.user, s.http.school).firstOrNull == widget.scope;

  @override
  void initState() {
    super.initState();
    s.sensitive.addListener(clear);
    s.foreground.addListener(resume);
    s.reconfirmed.addListener(maybeLoad);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    visible =
        TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false;
    maybeLoad();
  }

  void maybeLoad() {
    if (!mounted || !visible || !s.foreground.value || !authorized) return;
    // A retained branch must not spend another page's recovery while hidden.
    final recover = s.takeWaitingRecovery();
    if (!recover && !needsLoad) return;
    needsLoad = false;
    unawaited(recover ? s.http.recover(load) : load());
  }

  void clear() {
    generation++;
    needsLoad = false;
    setState(() {
      waiting = null;
      error = null;
    });
  }

  void resume() {
    if (!s.foreground.value) return;
    needsLoad = true;
    maybeLoad();
  }

  @override
  void dispose() {
    s.sensitive.removeListener(clear);
    s.foreground.removeListener(resume);
    s.reconfirmed.removeListener(maybeLoad);
    super.dispose();
  }

  Future<void> load() async {
    if (!visible || !s.foreground.value || !authorized) return;
    final seq = ++generation;
    final scope = widget.scope;
    bool current() =>
        mounted &&
        seq == generation &&
        s.foreground.value &&
        scope == widget.scope &&
        authorized;
    try {
      final summary = await s.api.moderationSummary(
        school: scope.school.isEmpty ? null : scope.school,
        campus: scope.campus.isEmpty ? null : scope.campus,
        module: scope.module.isEmpty ? null : scope.module,
        groupId: scope.groupId.isEmpty ? null : scope.groupId,
      );
      if (!current()) return;
      setState(() {
        waiting = summary.waiting;
        error = null;
      });
    } catch (e) {
      if (!current()) return;
      setState(() {
        waiting = null;
        error = problemKey(e);
      });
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
      trailing: error == null ? null : Run(c.tr('common.retry'), load),
      onTap: () async {
        final seq = generation;
        await c.push<void>(c.route('triage'));
        if (!mounted || seq != generation) return;
        needsLoad = true;
        maybeLoad();
      },
    ),
    inset: 0,
  );
}
