import 'dart:async';

import '../../core/ui.dart';
import 'member_content.dart';
import '../catalog/catalog.dart';

bool _wikiVisible(Notification n) =>
    n.targetStatus == 'accessible' &&
    _shortCode.hasMatch(n.targetCode) &&
    _slug.hasMatch(n.params.school ?? '');

Widget inbox(BuildContext c) => const MemberContent('notifications', _Inbox());

class _Inbox extends StatefulWidget {
  const _Inbox();
  @override
  State<_Inbox> createState() => _InboxState();
}

class _InboxState extends State<_Inbox> {
  late final s = context.session;
  late final generation = s.sensitive.value;
  late bool unread;
  late String selected;
  UnreadSummary? summary;
  Timer? timer;
  bool writing = false, refreshing = false;
  int revision = 0, countsRequest = 0;
  String? countsError;

  bool get current =>
      mounted &&
      s.foreground.value &&
      s.member &&
      generation == s.sensitive.value &&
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
    summary = s.unreadSummary;
    if (summary == null || s.unreadError.value != null) unawaited(counts());
    timer = Timer.periodic(const Duration(minutes: 1), (_) {
      if (current &&
          !writing &&
          !refreshing &&
          ModalRoute.isCurrentOf(context) == true) {
        unawaited(counts(reconcile: true));
      }
    });
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

  int? count(String box) =>
      box.isEmpty ? summary?.count : summary?.byBox.toJson()[box] as int?;

  Future<void> counts({bool reconcile = false}) async {
    if (!current || writing || refreshing) return;
    final request = ++countsRequest;
    refreshing = true;
    try {
      final data = s.api.getNotificationUnreadCount();
      await s.acknowledge(data);
      final next = await data;
      if (!current || request != countsRequest) return;
      setState(() {
        final previous = summary;
        final changed = selected.isEmpty
            ? ListNotificationsBox.values.any(
                (b) => count(b.value) != next.byBox.toJson()[b.value],
              )
            : count(selected) != next.byBox.toJson()[selected];
        summary = next;
        countsError = null;
        if (reconcile &&
            (changed ||
                ((count(selected) ?? 0) > 0 &&
                    previous?.latestUpdatedAt != next.latestUpdatedAt))) {
          revision++;
        }
      });
    } catch (e) {
      if (current && request == countsRequest) {
        setState(() => countsError = problemKey(e));
      }
    } finally {
      refreshing = false;
    }
  }

  Future<void> write(
    Future<UnreadSummary> Function() send, {
    Notification? open,
    String? toast,
  }) async {
    if (!current || writing) return;
    setState(() => writing = true);
    countsRequest++;
    try {
      final data = send();
      await s.acknowledge(data);
      final result = await data;
      if (!current || !mounted) return;
      setState(() {
        summary = result;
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

  String label(BuildContext c, String box) {
    final title = c.tr('notifications.boxes.${box.isEmpty ? 'all' : box}');
    final n = count(box) ?? 0;
    return (unread || selected.isNotEmpty) && n > 0 ? '$title · $n' : title;
  }

  @override
  Widget build(BuildContext c) {
    final boxName = selected, only = unread;
    return slivers([
      box(
        StackList([
          ShCard(
            ExpansionTile(
              initiallyExpanded:
                  c.param('tab') == 'preferences' ||
                  c.param('section') == 'preferences',
              title: Text(c.tr('notifications.preferences.title')),
              children: [
                if (summary != null)
                  Wrap(
                    spacing: 8,
                    children: [
                      for (final name in [
                        '',
                        for (final b in ListNotificationsBox.values) b.value,
                      ])
                        Text(
                          "${c.tr('notifications.boxes.${name.isEmpty ? 'all' : name}')} · ${count(name)}",
                        ),
                    ],
                  ),
                const _Preferences(),
              ],
            ),
            inset: 0,
          ),
          ShPillBar(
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
          SwitchListTile(
            value: unread,
            onChanged: writing ? null : (v) => setState(() => unread = v),
            title: Text(c.tr('notifications.unreadOnly')),
          ),
          if (countsError != null) ...[
            Text(c.tr(countsError!)),
            Run(c.tr('common.retry'), () => counts(reconcile: true)),
          ],
          Run(
            c.tr('notifications.readAll'),
            writing
                ? null
                : () => write(
                    () => s.api.markAllNotificationsRead(
                      idempotencyKey: nonce(),
                      body: NotificationReadAllInputBody(
                        box: boxName.isEmpty
                            ? null
                            : NotificationReadAllInputBodyBox.fromJson(boxName),
                      ),
                    ),
                    toast: 'notifications.allRead',
                  ),
          ),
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
          return Tile(
            notificationTitle(c, n),
            caption: _caption(c, n, linked),
            onTap: linked && !writing ? () => read(n, open: true) : null,
            actions: [
              if (n.readAt == null)
                Run(
                  c.tr('notifications.markRead'),
                  writing ? null : () => read(n),
                ),
              Run(
                c.tr('notifications.delete'),
                writing
                    ? null
                    : () => write(
                        () => s.api.deleteNotification(
                          id: n.id,
                          idempotencyKey: nonce(),
                        ),
                        toast: 'notifications.deleted',
                      ),
              ),
            ],
          );
        },
        key: ValueKey((unread, selected, revision)),
        emptyKey: unread ? 'notifications.caughtUp' : 'notifications.empty',
      ),
    ]);
  }
}

class _Preferences extends StatefulWidget {
  const _Preferences();
  @override
  State<_Preferences> createState() => _PreferencesState();
}

class _PreferencesState extends State<_Preferences> {
  late final s = context.session;
  late final generation = s.sensitive.value;
  NotificationPreferences? original;
  bool like = false, reply = false, busy = true, conflict = false;
  String? error;

  bool get current =>
      mounted &&
      s.sensitive.value == generation &&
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
      if (busy) const LinearProgressIndicator(),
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
    c.date(n.updatedAt),
  ].join(' · ');
}

final _shortCode = RegExp(r'^[1-9]\d{9}$');
final _uuid = RegExp(r'^[a-fA-F0-9]{8}-(?:[a-fA-F0-9]{4}-){3}[a-fA-F0-9]{12}$');
final _slug = RegExp(r'^[a-z0-9][a-z0-9-]{1,47}$');

VoidCallback? notificationAction(BuildContext c, Notification n) {
  if (!const {'accessible', 'owner_only'}.contains(n.targetStatus)) return null;
  final id = n.targetId;
  final school = n.params.school;
  final scopedSchool = school != null && _slug.hasMatch(school) ? school : '';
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
          !_shortCode.hasMatch(n.targetCode) ||
          !c.allowed('subject')) {
        return null;
      }
      return () => openTarget(c, 'teacher', n.targetCode, scopedSchool);
  }
  if (school != null && school.isNotEmpty && scopedSchool.isEmpty) return null;
  if (id != null && _uuid.hasMatch(id)) {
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
      return () => c.visit(target.route, {
        ...target.params,
        'id': id,
        'school': scopedSchool,
      });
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
      : !_shortCode.hasMatch(n.targetCode)) {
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
