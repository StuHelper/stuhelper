import 'dart:async';

import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../favorites/favorites.dart' show favoriteIcon;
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
      if (tab == 'published') ...[
        if (c.allowed('drafts'))
          c.routeRow(
            'drafts',
            ShIconName.penLine,
            params: {'tab': 'published'},
          ),
        if (c.allowed('community'))
          c.routeRow(
            'community',
            ShIconName.messagesSquare,
            label: c.tr('community.mine'),
            params: {'mine': '1'},
          ),
        if (c.allowed('resources'))
          c.routeRow(
            'resources',
            ShIconName.folderOpen,
            label: c.tr('resources.mine'),
            params: {'mine': '1'},
          ),
        if (c.allowed('reviewVotes'))
          c.routeRow('reviewVotes', ShIconName.thumbsUp),
      ],
      if (tab == 'drafts') ...[
        if (c.allowed('drafts'))
          c.routeRow(
            'drafts',
            ShIconName.squarePen,
            label: c.tr('me.reviewTabs.drafts'),
            params: {'tab': 'drafts'},
          ),
        if (c.allowed('resources'))
          c.routeRow(
            'resources',
            ShIconName.folderOpen,
            label: c.tr('me.resourceDrafts'),
            params: {'mine': '1', 'tab': 'drafts'},
          ),
      ],
    ];
    final slots = c.distinctEntries(const [
      MobileSlot.meSummary,
      MobileSlot.profileIdentity,
      MobileSlot.profileServices,
    ]);
    final shortcuts =
        <({String label, ShIconName icon, String? hint, VoidCallback open})>[];
    final seen = slots.map((e) => e.route).toSet();
    for (final item in slots) {
      shortcuts.add((
        label: c.slotTitle(item),
        icon: item.icon.glyph,
        hint: item.subtitleKey == null ? null : c.tr(item.subtitleKey!),
        open: () => c.visit(item.route, item.params),
      ));
    }
    for (final (name, icon, label, hint) in const [
      (
        'schedule',
        ShIconName.calendarDays,
        'mobile.today',
        'home.weekSchedule',
      ),
      (
        'notifications',
        ShIconName.inbox,
        'mobile.inbox',
        'notifications.boxes.all',
      ),
      (
        'resources',
        ShIconName.folderOpen,
        'mobile.studyFiles',
        'mobile.library',
      ),
      ('favorites', ShIconName.bookmark, 'browse.favorites', 'mobile.folders'),
      ('drafts', ShIconName.penLine, 'me.reviews', 'me.published'),
      (
        'settings',
        ShIconName.slidersHorizontal,
        'nav.settings',
        'me.appearanceLanguage',
      ),
      ('portal', ShIconName.layoutGrid, 'nav.products', 'brand.name'),
    ]) {
      if (c.allowed(name) && seen.add(name)) {
        shortcuts.add((
          label: c.tr(label),
          icon: icon,
          hint: c.tr(hint),
          open: () => c.visit(name),
        ));
      }
    }
    final name = user == null
        ? ''
        : user.displayName.isEmpty
        ? user.username
        : user.displayName;
    final verified = identity.any((e) => e.status == NativeSlotStatus.verified);
    return ShPageScaffold(
      title: c.title('me'),
      root: 'me',
      onRefresh: () async {
        try {
          await s.recheck();
        } catch (error) {
          if (c.mounted) c.toast(problemKey(error));
          return;
        }
        if (mounted) setState(() => revision++);
      },
      slivers: [
        box(
          Container(
            decoration: const BoxDecoration(gradient: ShGradients.banner),
            child: SafeArea(
              bottom: false,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 7, 14, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: 13,
                  children: [
                    Row(
                      spacing: 7,
                      children: [
                        const ShMenuButton(glass: true),
                        if (user == null)
                          const Spacer()
                        else
                          Expanded(
                            child: Align(
                              alignment: AlignmentDirectional.centerEnd,
                              child: ConstrainedBox(
                                constraints: BoxConstraints(
                                  maxWidth: MediaQuery.sizeOf(c).width * .46,
                                ),
                                child: ShGlassButton(
                                  Row(
                                    mainAxisSize: MainAxisSize.min,
                                    spacing: 4,
                                    children: [
                                      const ShIcon(
                                        ShIconName.penLine,
                                        size: 12,
                                      ),
                                      Flexible(
                                        child: Text(
                                          c.tr('me.profile.edit'),
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: const TextStyle(
                                            color: Colors.white,
                                            fontSize: 11.5,
                                            fontWeight: FontWeight.w500,
                                          ),
                                        ),
                                      ),
                                    ],
                                  ),
                                  c.tr('me.profile.edit'),
                                  () => c.visit('profile'),
                                  pill: true,
                                ),
                              ),
                            ),
                          ),
                        if (c.allowed('notifications'))
                          const ShBell(glass: true),
                        ShGlassButton(
                          const ShIcon(ShIconName.settings, size: 17),
                          c.title('settings'),
                          () => c.visit('settings'),
                        ),
                      ],
                    ),
                    if (user != null) ...[
                      Row(
                        spacing: 12,
                        children: [
                          Container(
                            padding: const EdgeInsets.all(2),
                            decoration: const BoxDecoration(
                              color: Color(0xdbffffff),
                              shape: BoxShape.circle,
                            ),
                            child: ShAvatar(
                              name,
                              size: 54,
                              gradient: ShGradients.profile,
                            ),
                          ),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              spacing: 4,
                              children: [
                                Text(
                                  name,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                    color: Colors.white,
                                    fontWeight: FontWeight.w600,
                                    fontSize: 18,
                                  ),
                                ),
                                Semantics(
                                  link: true,
                                  label: c.tr('profile.openPublic'),
                                  child: InkWell(
                                    onTap: () => c.visit('publicProfile', {
                                      'username': user.username,
                                    }),
                                    child: ConstrainedBox(
                                      constraints: const BoxConstraints(
                                        minHeight: 44,
                                        minWidth: 44,
                                      ),
                                      child: Align(
                                        alignment:
                                            AlignmentDirectional.centerStart,
                                        child: Text(
                                          '@${user.username}',
                                          textDirection: TextDirection.ltr,
                                          maxLines: 1,
                                          overflow: TextOverflow.ellipsis,
                                          style: const TextStyle(
                                            color: Color(0xe6ffffff),
                                            fontSize: 11.5,
                                          ),
                                        ),
                                      ),
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                      if (s.currentSchool != null || identity.isNotEmpty)
                        Wrap(
                          spacing: 6,
                          runSpacing: 4,
                          children: [
                            if (s.currentSchool case final school?)
                              InkWell(
                                onTap: () => ShSchoolPickerSheet.open(c),
                                child: ConstrainedBox(
                                  constraints: const BoxConstraints(
                                    minHeight: 44,
                                  ),
                                  child: _GlassTag(
                                    school.name,
                                    verified
                                        ? ShIconName.badgeCheck
                                        : ShIconName.graduationCap,
                                  ),
                                ),
                              ),
                            for (final e in identity)
                              if (e.badgeKey != null)
                                _GlassTag(c.tr(e.badgeKey!), e.icon.glyph),
                          ],
                        ),
                      if (shortcuts.isNotEmpty)
                        IntrinsicHeight(
                          child: Row(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            spacing: 7,
                            children: [
                              for (final item in shortcuts.take(3))
                                Expanded(
                                  child: Material(
                                    color: const Color(0x1fffffff),
                                    clipBehavior: Clip.antiAlias,
                                    shape: RoundedRectangleBorder(
                                      borderRadius: BorderRadius.circular(10),
                                      side: const BorderSide(
                                        color: Color(0x29ffffff),
                                        width: .5,
                                      ),
                                    ),
                                    child: InkWell(
                                      onTap: item.open,
                                      child: Padding(
                                        padding: const EdgeInsets.symmetric(
                                          horizontal: 8,
                                          vertical: 9,
                                        ),
                                        child: Column(
                                          crossAxisAlignment:
                                              CrossAxisAlignment.start,
                                          spacing: 3,
                                          children: [
                                            Row(
                                              spacing: 4,
                                              children: [
                                                ShIcon(
                                                  item.icon,
                                                  size: 13,
                                                  color: Colors.white,
                                                ),
                                                Expanded(
                                                  child: Text(
                                                    item.label,
                                                    maxLines: 2,
                                                    overflow:
                                                        TextOverflow.ellipsis,
                                                    style: const TextStyle(
                                                      color: Colors.white,
                                                      fontSize: 12,
                                                      fontWeight:
                                                          FontWeight.w500,
                                                      height: 1.25,
                                                    ),
                                                  ),
                                                ),
                                              ],
                                            ),
                                            if (item.hint != null)
                                              Text(
                                                item.hint!,
                                                maxLines: 2,
                                                overflow: TextOverflow.ellipsis,
                                                style: const TextStyle(
                                                  color: Colors.white70,
                                                  fontSize: 10.5,
                                                  height: 1.25,
                                                ),
                                              ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  ),
                                ),
                            ],
                          ),
                        ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        ),
        if (user == null) box(accessPrompt(c, 'auth')),
        if (tabs.isNotEmpty)
          PinnedHeaderSliver(
            child: Stack(
              children: [
                const Positioned(
                  top: 0,
                  left: 0,
                  right: 0,
                  height: 12,
                  child: ColoredBox(color: Color(0xff1d2238)),
                ),
                Material(
                  color: c.surface,
                  borderRadius: const BorderRadius.vertical(
                    top: Radius.circular(16),
                  ),
                  clipBehavior: Clip.antiAlias,
                  child: Column(
                    children: [
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 14),
                        child: Row(
                          children: [
                            Expanded(
                              child: ShTabBar(
                                tabs,
                                tab!,
                                (v) => setState(() => selected = v),
                              ),
                            ),
                            if (tab == 'favorites')
                              ConstrainedBox(
                                constraints: BoxConstraints(
                                  maxWidth: MediaQuery.sizeOf(c).width * .32,
                                ),
                                child: TextButton.icon(
                                  style: TextButton.styleFrom(
                                    minimumSize: const Size(44, 44),
                                    tapTargetSize:
                                        MaterialTapTargetSize.shrinkWrap,
                                    padding: EdgeInsets.zero,
                                  ),
                                  onPressed: () => c.visit('favorites'),
                                  icon: const ShIcon(
                                    ShIconName.folderOpen,
                                    size: 13,
                                  ),
                                  label: Text(
                                    c.tr('mobile.folders'),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(fontSize: 11.5),
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ),
                      const ShHairline(),
                    ],
                  ),
                ),
              ],
            ),
          ),
        if (user != null) ...[
          if (scope != null)
            box(_Workbench(scope, key: ValueKey((s.schoolEpoch, revision)))),
          for (final e in slots)
            if (e.summaryBuilder != null)
              box(
                ProtectedContentScope(
                  key: ValueKey((e, s.schoolEpoch)),
                  child: Builder(builder: e.summaryBuilder!),
                ),
              ),
          if (slots.length > 3)
            box(
              Padding(
                padding: const EdgeInsets.fromLTRB(10, 9, 10, 0),
                child: ShSectionGroup([
                  for (final e in slots.skip(3)) c.slotRow(e),
                ]),
              ),
            ),
          if (tab == 'favorites')
            Pages<FavoriteItem>(
              (cursor) async {
                final page = await s.api.listFavoriteItems(cursor: cursor);
                return (items: page.items, next: page.nextCursor);
              },
              (item, _) {
                final kind = item.targetKind.value;
                final icon = favoriteIcon(item.targetKind);
                return ShCompactRow(
                  !item.available && kind == 'wiki'
                      ? c.tr('search.kinds.wiki')
                      : item.titleSnapshot,
                  icon: icon.$1,
                  tileTone: icon.$2,
                  caption: [
                    c.tr(
                      kind == 'review'
                          ? 'browse.reviews'
                          : 'search.kinds.$kind',
                    ),
                    if (!item.available)
                      c.tr('favorites.unavailable')
                    else
                      for (final school in s.schools)
                        if (school.slug == item.schoolSlug) school.name,
                  ].join(' · '),
                  onTap: item.available
                      ? () => openTarget(
                          c,
                          kind,
                          item.targetCode,
                          item.schoolSlug,
                        )
                      : null,
                );
              },
              emptyBuilder: (c) => ShEmptyState(
                c.tr('common.empty'),
                action: Wrap(
                  alignment: WrapAlignment.center,
                  children: [
                    for (final route in [
                      'courses',
                      'teachers',
                      'resources',
                      'community',
                    ])
                      if (c.enabled(route))
                        TextButton(
                          onPressed: () => c.visit(route),
                          child: Text(c.title(route)),
                        ),
                  ],
                ),
              ),
              grouped: true,
              indent: 48,
              key: ValueKey(revision),
            ),
          if (tab != null && tab != 'favorites') ...[
            box(const SizedBox(height: ShSharedTokens.spaceItem)),
            if (rows.isNotEmpty)
              box(
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  child: ShSectionGroup(rows),
                ),
              ),
            if (c.allowed('drafts'))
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

class _GlassTag extends StatelessWidget {
  const _GlassTag(this.text, this.icon);
  final String text;
  final ShIconName icon;
  @override
  Widget build(BuildContext c) => Container(
    decoration: BoxDecoration(
      color: const Color(0x24ffffff),
      borderRadius: BorderRadius.circular(20),
    ),
    padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 4,
      children: [
        ShIcon(icon, color: Colors.white, size: 11),
        Flexible(
          child: Text(
            text,
            style: const TextStyle(color: Colors.white, fontSize: 10.5),
          ),
        ),
      ],
    ),
  );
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
  Widget build(BuildContext c) => ShCompactRow(
    c.title('triage'),
    icon: ShIconName.clipboardCheck,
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
  );
}
