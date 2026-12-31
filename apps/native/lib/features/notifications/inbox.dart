import 'dart:async';

import '../../core/ui.dart';
import '../catalog/catalog.dart';

bool _wikiVisible(Notification n) =>
    n.targetStatus == 'accessible' &&
    shortCodePattern.hasMatch(n.targetCode) &&
    schoolSlugPattern.hasMatch(n.params.school ?? '');

Widget inbox(BuildContext c) => const ScopedRouteContent<void>(
  'notifications',
  _Inbox(),
  keepFormWhenCovered: true,
);

Future<void> showPreferences(BuildContext c) async {
  final s = c.session;
  if (!s.member || !s.foreground.value || !c.allowed('notifications')) return;
  final generation = s.accountGeneration;
  await showModalBottomSheet<void>(
    context: c,
    useSafeArea: true,
    isScrollControlled: true,
    useRootNavigator: true,
    builder: (sheet) => ListenableBuilder(
      listenable: Listenable.merge([s.foreground, s.sensitive, s.navigation]),
      builder: (sheet, _) {
        if (!s.foreground.value ||
            generation != s.accountGeneration ||
            !s.member ||
            !sheet.allowed('notifications')) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (sheet.mounted && ModalRoute.isCurrentOf(sheet) == true) {
              Navigator.pop(sheet);
            }
          });
          return const SizedBox.shrink();
        }
        return SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Column(
              children: [
                const ShSheetHandle(),
                ShSectionHeader(
                  sheet.tr('notifications.preferences.title'),
                  action: IconButton(
                    tooltip: sheet.tr('common.close'),
                    icon: const ShIcon(ShIconName.x),
                    onPressed: () => Navigator.pop(sheet),
                  ),
                ),
                const _Preferences(),
              ],
            ),
          ),
        );
      },
    ),
  );
}

class _Inbox extends StatefulWidget {
  const _Inbox();
  @override
  State<_Inbox> createState() => _InboxState();
}

class _InboxState extends State<_Inbox> {
  late final s = context.session;
  late final generation = s.accountGeneration;
  late bool unread, filters;
  late String selected;
  UnreadSummary? summary;
  Timer? timer;
  bool writing = false, refreshing = false;
  int revision = 0;
  String? countsError;

  bool get current =>
      mounted &&
      s.foreground.value &&
      s.member &&
      generation == s.accountGeneration &&
      s.capabilities.contains('notifications');

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (timer != null) return;
    final box = context.param('box');
    selected = ListNotificationsBox.values.any((v) => v.value == box)
        ? box
        : '';
    unread = context.param('unread_only') == 'true';
    filters = unread || selected.isNotEmpty;
    if (context.param('tab') == 'preferences' ||
        context.param('section') == 'preferences') {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && current && ModalRoute.isCurrentOf(context) == true) {
          showPreferences(context);
        }
      });
    }
    summary = s.unreadSummary.value;
    s.unreadSummary.addListener(updateSummary);
    unawaited(counts());
    timer = Timer.periodic(const Duration(minutes: 1), (_) {
      if (current &&
          !writing &&
          !refreshing &&
          ModalRoute.isCurrentOf(context) == true) {
        unawaited(counts());
      }
    });
  }

  @override
  void dispose() {
    timer?.cancel();
    s.unreadSummary.removeListener(updateSummary);
    super.dispose();
  }

  int? count(String box) =>
      box.isEmpty ? summary?.count : summary?.byBox.toJson()[box] as int?;

  void updateSummary() {
    if (!current) return;
    final next = s.unreadSummary.value;
    final changed = selected.isEmpty
        ? ListNotificationsBox.values.any(
            (b) => count(b.value) != next?.byBox.toJson()[b.value],
          )
        : count(selected) != next?.byBox.toJson()[selected];
    setState(() {
      final previous = summary;
      summary = next;
      countsError = null;
      if (!writing &&
          previous != null &&
          next != null &&
          (changed ||
              (count(selected) ?? 0) > 0 &&
                  previous.latestUpdatedAt != next.latestUpdatedAt)) {
        revision++;
      }
    });
  }

  Future<void> counts() async {
    if (!current || writing || refreshing) return;
    refreshing = true;
    await s.refreshUnread();
    refreshing = false;
    if (current && !writing) setState(() => countsError = s.unreadError.value);
  }

  Future<void> write(
    Future<UnreadSummary> Function() send, {
    Notification? open,
    String? toast,
  }) async {
    if (!current || writing) return;
    setState(() => writing = true);
    try {
      await s.acknowledge(send());
      if (!current || !mounted) return;
      setState(() {
        countsError = null;
        revision++;
      });
      if (ModalRoute.isCurrentOf(context) != true) return;
      if (toast != null) context.toast(toast);
      if (open != null) notificationAction(context, open)?.call();
    } catch (error) {
      if (!current || !mounted) return;
      context.toast(problemKey(error));
      if (statusOf(error) == 404) {
        setState(() {
          revision++;
          writing = false;
        });
        await counts();
      }
    } finally {
      if (mounted) setState(() => writing = false);
    }
  }

  Future<void> read(Notification n, {bool open = false}) async {
    if (!current || writing) return;
    if (open && notificationAction(context, n) == null) return;
    if (n.readAt != null) {
      if (open) notificationAction(context, n)?.call();
      return;
    }
    await write(
      () => s.api.markNotificationRead(id: n.id, idempotencyKey: nonce()),
      open: open ? n : null,
    );
  }

  Widget quick(
    BuildContext c,
    String box,
    String title,
    ShIconName icon,
    Color color,
  ) {
    final combined = box == 'review';
    final active = selected == box || combined && selected == 'verification';
    final n = (count(box) ?? 0) + (combined ? (count('verification') ?? 0) : 0);
    return Expanded(
      child: Semantics(
        selected: active,
        child: InkWell(
          onTap: writing
              ? null
              : () async {
                  var next = active ? '' : box;
                  if (combined && !active) {
                    // Each inbox has an independent read-all scope and cursor.
                    final choice = await ShOptionSheet.open(
                      c,
                      c.tr(title),
                      selected,
                      {
                        for (final key in ['review', 'verification'])
                          key: label(c, key),
                      },
                    );
                    if (!mounted || choice == null || !current || writing) {
                      return;
                    }
                    next = choice;
                  }
                  setState(() => selected = next);
                },
          child: Column(
            spacing: 6,
            children: [
              Badge(
                isLabelVisible: n > 0,
                backgroundColor: c.tokens.badgeFill,
                textColor: c.tokens.onBadge,
                label: Text(n > 99 ? '99+' : '$n'),
                child: Container(
                  width: 46,
                  height: 46,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color:
                        (box == 'system'
                                ? c.tokens.cGreen
                                : combined
                                ? c.tokens.cBlue
                                : color)
                            .withValues(
                              alpha: c.dark
                                  ? .18
                                  : box == 'system'
                                  ? .14
                                  : .12,
                            ),
                    borderRadius: BorderRadius.circular(14),
                    border: active ? Border.all(color: color) : null,
                  ),
                  child: ShIcon(
                    icon,
                    size: combined ? 22 : 21,
                    color: color,
                    filled: box == 'interaction',
                  ),
                ),
              ),
              Text(
                c.tr(title),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: active ? FontWeight.w500 : FontWeight.w400,
                  color: active ? color : c.tokens.label,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  String label(BuildContext c, String box) {
    final title = c.tr('notifications.boxes.${box.isEmpty ? 'all' : box}');
    final n = count(box) ?? 0;
    return n > 0 ? '$title · $n' : title;
  }

  @override
  Widget build(BuildContext c) {
    final boxName = selected, only = unread;
    return ShPageTitle(
      title: c.tr('mobile.inbox'),
      actions: [
        ShNavButton(
          const ShIcon(ShIconName.slidersHorizontal, size: 18),
          c.tr('common.filters'),
          () {
            if (current && !writing) {
              setState(() => filters = !filters);
            }
          },
        ),
        ShNavButton(
          const ShIcon(ShIconName.check, size: 19),
          '${c.tr('notifications.readAll')} · ${label(c, selected)}',
          markRead,
        ),
      ],
      child: slivers([
        box(
          Material(
            color: c.surface,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(10, 14, 10, 9),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  quick(
                    c,
                    'interaction',
                    'mobile.interaction',
                    ShIconName.heart,
                    c.tokens.badgeFill,
                  ),
                  quick(
                    c,
                    'review',
                    'mobile.reviewVerification',
                    ShIconName.shieldCheck,
                    c.dark ? const Color(0xff6e92ff) : c.tokens.cBlue,
                  ),
                  quick(
                    c,
                    'system',
                    'mobile.system',
                    ShIconName.bell,
                    c.dark ? c.tokens.success : const Color(0xff22a947),
                  ),
                ],
              ),
            ),
          ),
        ),
        if (!filters && (selected.isNotEmpty || unread))
          box(
            Wrap(
              children: [
                if (selected.isNotEmpty)
                  InputChip(
                    label: Text(label(c, selected)),
                    onDeleted: writing
                        ? null
                        : () => setState(() => selected = ''),
                  ),
                if (unread)
                  InputChip(
                    label: Text(c.tr('notifications.unreadOnly')),
                    onDeleted: writing
                        ? null
                        : () => setState(() => unread = false),
                  ),
              ],
            ),
          ),
        if (filters) ...[
          PinnedHeaderSliver(
            child: Material(
              color: c.surface,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: ShTabBar(
                  {
                    '': label(c, ''),
                    for (final b in ListNotificationsBox.values)
                      b.value: label(c, b.value),
                  },
                  selected,
                  (v) {
                    if (!writing) setState(() => selected = v);
                  },
                ),
              ),
            ),
          ),
          box(
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Flexible(
                    child: Semantics(
                      selected: unread,
                      child: TextButton(
                        style: TextButton.styleFrom(
                          backgroundColor: unread
                              ? c.tokens.chipOn
                              : c.tokens.surfaceSunken,
                          foregroundColor: unread
                              ? c.tokens.onChip
                              : c.secondary,
                          minimumSize: const Size.square(44),
                          padding: const EdgeInsets.symmetric(horizontal: 12),
                        ),
                        onPressed: writing
                            ? null
                            : () => setState(() => unread = !unread),
                        child: Text(
                          c.tr('notifications.unreadOnly'),
                          style: const TextStyle(fontSize: 13),
                        ),
                      ),
                    ),
                  ),
                  Flexible(
                    child: Run(
                      c.tr(
                        boxName.isEmpty
                            ? 'notifications.readAll'
                            : 'notifications.markRead',
                      ),
                      writing ? null : markRead,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
        if (countsError != null)
          box(
            StackList([
              Text(c.tr(countsError!)),
              Run(c.tr('common.retry'), counts),
            ]),
          ),
        Pages<Notification>(
          (cursor) async {
            final page = await s.api.listNotifications(
              cursor: cursor,
              unreadOnly: only,
              limit: 20,
              box: boxName.isEmpty
                  ? null
                  : ListNotificationsBox.fromJson(boxName),
            );
            return (items: page.items, next: page.nextCursor);
          },
          (n, _) {
            final linked = notificationAction(c, n) != null;
            final fresh = n.readAt == null;
            final caption = _caption(c, n, linked);
            final (icon, tone) = switch (n.box) {
              'interaction' when n.titleKey.contains('like') => (
                ShIconName.heart,
                ShTile.pink,
              ),
              'interaction' => (ShIconName.messageCircle, ShTile.blue),
              'review' => (ShIconName.shieldCheck, ShTile.green),
              'verification' => (ShIconName.badgeCheck, ShTile.purple),
              _ => (ShIconName.bell, ShTile.orange),
            };
            return ShFeedRow(
              Row(
                spacing: 9,
                children: [
                  ShIconTile(
                    icon,
                    tone: tone,
                    size: 44,
                    circle: true,
                    filled: icon == ShIconName.heart,
                  ),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: 4,
                      children: [
                        Row(
                          spacing: 5,
                          children: [
                            Expanded(
                              child: Text(
                                notificationTitle(c, n),
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(
                                  fontSize: 14,
                                  height: 1.3,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                            ),
                            Text(
                              relativeTime(c, n.updatedAt),
                              style: TextStyle(
                                fontSize: 11,
                                color: c.tokens.label2,
                                fontFeatures: tabular,
                              ),
                            ),
                          ],
                        ),
                        Row(
                          spacing: 6,
                          children: [
                            if (ListNotificationsBox.values.any(
                              (b) => b.value == n.box,
                            ))
                              Flexible(
                                child: ShMicroTag(
                                  c.tr('notifications.boxes.${n.box}'),
                                ),
                              ),
                            if (caption.isNotEmpty)
                              Expanded(
                                flex: 3,
                                child: Text(
                                  caption,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    color: c.tokens.label2,
                                    fontSize: 12,
                                  ),
                                ),
                              ),
                            if (fresh)
                              Semantics(
                                label: c.tr('notifications.unreadMark'),
                                child: Container(
                                  width: 8,
                                  height: 8,
                                  decoration: BoxDecoration(
                                    color: c.tokens.badgeFill,
                                    shape: BoxShape.circle,
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  PopupMenuButton<String>(
                    enabled: !writing,
                    icon: const ShIcon(ShIconName.ellipsis, size: 20),
                    padding: EdgeInsets.zero,
                    iconSize: 18,
                    style: IconButton.styleFrom(
                      minimumSize: const Size.square(48),
                      padding: EdgeInsets.zero,
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    ),
                    itemBuilder: (c) => [
                      if (fresh)
                        PopupMenuItem(
                          value: 'read',
                          child: Text(c.tr('notifications.markRead')),
                        ),
                      PopupMenuItem(
                        value: 'delete',
                        child: Text(
                          c.tr('notifications.delete'),
                          style: TextStyle(color: c.tokens.danger),
                        ),
                      ),
                    ],
                    onSelected: (action) async {
                      if (!current || writing) return;
                      if (action == 'read') {
                        await read(n);
                        return;
                      }
                      if (!await confirm(c, 'notifications.delete')) return;
                      await write(
                        () => s.api.deleteNotification(
                          id: n.id,
                          idempotencyKey: nonce(),
                        ),
                        toast: 'notifications.deleted',
                      );
                    },
                  ),
                ],
              ),
              indent: 69,
              onTap: linked && !writing ? () => read(n, open: true) : null,
            );
          },
          key: ValueKey((unread, selected, revision)),
          emptyKey: unread ? 'notifications.caughtUp' : 'notifications.empty',
        ),
      ]),
    );
  }

  Future<void> markRead() async {
    if (!current || writing) return;
    final box = selected;
    await write(
      () => s.api.markAllNotificationsRead(
        idempotencyKey: nonce(),
        body: NotificationReadAllInputBody(
          box: box.isEmpty
              ? null
              : NotificationReadAllInputBodyBox.fromJson(box),
        ),
      ),
      toast: 'notifications.allRead',
    );
  }
}

class _Preferences extends StatefulWidget {
  const _Preferences();
  @override
  State<_Preferences> createState() => _PreferencesState();
}

class _PreferencesState extends State<_Preferences> {
  late final s = context.session;
  late final generation = s.accountGeneration;
  NotificationPreferences? original;
  bool like = false, reply = false, busy = true, conflict = false;
  String? error;

  bool get current =>
      mounted &&
      s.accountGeneration == generation &&
      s.foreground.value &&
      s.member &&
      s.capabilities.contains('notifications');

  @override
  void initState() {
    super.initState();
    unawaited(load());
  }

  void restore(NotificationPreferences value) {
    original = value;
    like = value.likeEnabled;
    reply = value.replyEnabled;
    error = null;
  }

  Future<void> load() async {
    if (!current) return;
    setState(() {
      busy = true;
      original = null;
      error = null;
    });
    try {
      final data = await s.api.getNotificationPreferences();
      if (current) restore(data);
    } catch (e) {
      if (current) error = problemKey(e);
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> save() async {
    if (!current || busy || original == null) return;
    setState(() => busy = true);
    try {
      final data = await s.api.updateNotificationPreferences(
        idempotencyKey: nonce(),
        body: NotificationPreferencesInputBody(
          expectedRevision: original!.revision,
          likeEnabled: like,
          replyEnabled: reply,
        ),
      );
      if (!mounted || !current) return;
      restore(data);
      context.toast('profile.saved');
    } catch (e) {
      if (!current) return;
      if (statusOf(e) == 409) {
        conflict = true;
        await load();
      } else {
        error = problemKey(e);
      }
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    final prefs = original;
    final dirty =
        prefs != null &&
        (prefs.likeEnabled != like || prefs.replyEnabled != reply);
    return StackList([
      Text(c.tr('notifications.preferences.always')),
      if (busy) const ShSkeleton(),
      if (error != null) Text(c.tr(error!)),
      if (prefs == null && !busy) Run(c.tr('common.retry'), load),
      if (prefs != null) ...[
        SwitchListTile(
          value: reply,
          onChanged: busy
              ? null
              : (v) => setState(() {
                  reply = v;
                  conflict = false;
                  error = null;
                }),
          title: Text(c.tr('notifications.preferences.reply_enabled')),
        ),
        SwitchListTile(
          value: like,
          onChanged: busy
              ? null
              : (v) => setState(() {
                  like = v;
                  conflict = false;
                  error = null;
                }),
          title: Text(c.tr('notifications.preferences.like_enabled')),
        ),
        if (conflict) Text(c.tr('notifications.preferences.conflict')),
        Run(
          c.tr('notifications.preferences.save'),
          busy || !dirty ? null : save,
        ),
        if (dirty)
          TextButton(
            onPressed: busy ? null : () => setState(() => restore(prefs)),
            child: Text(c.tr('common.cancel')),
          ),
      ],
    ]);
  }
}

String notificationTitle(BuildContext c, Notification n) {
  final key = 'notifications.${n.titleKey}';
  final title = c.tr(key, {...n.params.toJson(), 'count': n.actorCount});
  return title == key ? c.tr('notifications.title') : title;
}

String _caption(BuildContext c, Notification n, bool linked) {
  String scope(String value) =>
      value == '*' ? c.tr('common.all') : '\u2068$value\u2069';
  final params = n.params;
  final hiddenWiki = n.targetKind == 'wiki_page' && !linked;
  return [
    if (n.kind == 'interaction' && n.actorCount > 1)
      c.tr('notifications.count', {'count': n.actorCount}),
    if (!hiddenWiki &&
        n.targetStatus != 'unavailable' &&
        n.targetTitle.isNotEmpty)
      n.targetTitle,
    if (n.reasonCode.isNotEmpty)
      c.tr('violation.receipt', {
        'name': c.tr('violation.categories.${n.reasonCode}.name'),
      }),
    if (n.targetKind == 'role_binding') ...[
      if (params.roleCode case final role? when role.isNotEmpty)
        c.tr('notifications.role', {'role': scope(role)}),
      if (params.school case final school? when school.isNotEmpty)
        c.tr('notifications.school', {'school': scope(school)}),
      if (params.module case final module? when module.isNotEmpty)
        c.tr('notifications.module', {'module': scope(module)}),
    ],
    if (hiddenWiki)
      c.tr('wiki.unavailable')
    else if (n.targetStatus == 'owner_only')
      linked
          ? c.tr('notifications.ownerOnly')
          : c.tr('notifications.ownerOnlyStatus'),
    if (!hiddenWiki && n.targetStatus == 'unavailable')
      c.tr('notifications.unavailable'),
  ].join(' · ');
}

VoidCallback? notificationAction(BuildContext c, Notification n) {
  if (!const {'accessible', 'owner_only'}.contains(n.targetStatus)) return null;
  final id = n.targetId;
  final school = n.params.school;
  final scopedSchool = school != null && schoolSlugPattern.hasMatch(school)
      ? school
      : '';
  switch (n.targetKind) {
    case 'wiki_page':
      if (!_wikiVisible(n) || !c.allowed('wikiPage')) return null;
      return () => openTarget(c, n.targetKind, n.targetCode, scopedSchool);
    case 'oauth_app':
      return c.allowed('developerApps') ? () => c.visit('developerApps') : null;
    case 'role_binding':
      return () => c.visit(c.session.member ? 'me' : 'campus');
    case 'account':
      return () => c.visit('profile', {'section': 'account'});
    case 'profile':
      return () => c.visit('profile');
    case 'teacher_homepage':
      if (n.targetStatus != 'accessible' ||
          scopedSchool.isEmpty ||
          !shortCodePattern.hasMatch(n.targetCode) ||
          !c.allowed('subject')) {
        return null;
      }
      return () => openTarget(c, 'teacher', n.targetCode, scopedSchool);
  }
  if (school != null && school.isNotEmpty && scopedSchool.isEmpty) return null;
  if (id != null && uuidPattern.hasMatch(id)) {
    // Only the notification's server-projected school can scope a UUID.
    // Extension targets have no public short-code visibility projection.
    for (final extension in c.extensions) {
      final target = extension.resolveNotification?.call(n);
      if (target == null) continue;
      final meta = extension.routes[target.route];
      if (meta == null ||
          !meta.allows(c.session) ||
          meta.school && scopedSchool.isEmpty) {
        return null;
      }
      return () =>
          c.visit(target.route, {...target.params, 'school': scopedSchool});
    }
    if (n.targetKind == 'feedback_ticket') {
      return c.allowed('feedbackDetail')
          ? () => c.visit('feedbackDetail', {'id': id})
          : null;
    }
    if (n.targetStatus == 'owner_only' &&
        const {'review', 'review_reply'}.contains(n.targetKind)) {
      return c.allowed('myReview')
          ? () => c.visit('myReview', {'id': id, 'school': scopedSchool})
          : null;
    }
  }
  if (n.targetKind == 'feedback_ticket') {
    return c.allowed('feedback') ? () => c.visit('feedback') : null;
  }
  final owner = n.targetStatus == 'owner_only';
  if (owner && const {'review', 'review_reply'}.contains(n.targetKind)) {
    return c.allowed('drafts') ? () => c.visit('drafts') : null;
  }
  if (owner &&
      n.targetCode.isEmpty &&
      scopedSchool.isNotEmpty &&
      const {'resource', 'community_post'}.contains(n.targetKind)) {
    final route = n.targetKind == 'resource' ? 'resources' : 'community';
    return c.allowed(route)
        ? () => c.visit(route, {'mine': '1', 'school': scopedSchool})
        : null;
  }
  final mine =
      owner && const {'resource', 'community_post'}.contains(n.targetKind);
  if (mine
      ? !RegExp(r'^[a-zA-Z0-9_-]{1,80}$').hasMatch(n.targetCode)
      : !shortCodePattern.hasMatch(n.targetCode)) {
    return null;
  }
  if (!const {
    'review',
    'review_reply',
    'community_comment',
    'community_post',
    'group',
    'resource',
  }.contains(n.targetKind)) {
    return null;
  }
  final kind = switch (n.targetKind) {
    'review_reply' => 'review',
    'community_post' || 'community_comment' => 'post',
    _ => n.targetKind,
  };
  final page = targetPage(kind);
  if (page == null || !c.allowed(page)) return null;
  return () => c.visit(page, {
    'kind': kind,
    'code': n.targetCode,
    'school': scopedSchool,
    if (mine) 'mine': '1',
    if (n.targetKind == 'community_comment') 'section': 'comments',
  });
}
