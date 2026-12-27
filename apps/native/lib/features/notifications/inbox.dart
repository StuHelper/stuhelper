import '../../core/ui.dart';
import '../catalog/catalog.dart';

bool _wikiVisible(Notification n) =>
    n.targetStatus == 'accessible' &&
    _shortCode.hasMatch(n.targetCode) &&
    _slug.hasMatch(n.params.school ?? '');

Widget inbox(BuildContext c) {
  final s = c.session, api = s.api;
  return Load.sliver(api.getNotificationPreferences, (prefs, reload) {
    var like = prefs.likeEnabled,
        reply = prefs.replyEnabled,
        unread = false,
        selected = '';
    final opening = <String>{};
    Future<void> read(
      Notification n,
      VoidCallback refresh, {
      bool open = false,
    }) async {
      if (open && notificationAction(c, n) == null) return;
      if (!opening.add(n.id)) return;
      final epoch = s.sessionEpoch, denial = s.denialEpoch;
      try {
        if (n.readAt == null) {
          await s.acknowledge(
            api.markNotificationRead(id: n.id, idempotencyKey: nonce()),
          );
          refresh();
        }
        if (open &&
            c.mounted &&
            epoch == s.sessionEpoch &&
            denial == s.denialEpoch &&
            s.foreground.value &&
            s.member) {
          notificationAction(c, n)?.call();
        }
      } catch (e) {
        if (c.mounted) c.toast(problemKey(e));
      } finally {
        opening.remove(n.id);
      }
    }

    return StatefulBuilder(
      builder: (context, set) => slivers([
        box(
          StackList([
            ShCard(
              ExpansionTile(
                initiallyExpanded: c.param('tab') == 'preferences',
                title: Text(c.tr('notifications.preferences.title')),
                children: [
                  SwitchListTile(
                    value: reply,
                    onChanged: (v) => set(() => reply = v),
                    title: Text(
                      c.tr('notifications.preferences.reply_enabled'),
                    ),
                  ),
                  SwitchListTile(
                    value: like,
                    onChanged: (v) => set(() => like = v),
                    title: Text(c.tr('notifications.preferences.like_enabled')),
                  ),
                  Run(c.tr('notifications.preferences.save'), () async {
                    try {
                      await api.updateNotificationPreferences(
                        idempotencyKey: nonce(),
                        body: NotificationPreferencesInputBody(
                          expectedRevision: prefs.revision,
                          likeEnabled: like,
                          replyEnabled: reply,
                        ),
                      );
                    } finally {
                      reload();
                    }
                  }),
                ],
              ),
              inset: 0,
            ),
            ShPillBar(
              {
                '': c.tr('notifications.boxes.all'),
                for (final b in ListNotificationsBox.values)
                  b.value: c.tr('notifications.boxes.${b.value}'),
              },
              selected,
              (v) => set(() => selected = v),
            ),
            SwitchListTile(
              value: unread,
              onChanged: (v) => set(() => unread = v),
              title: Text(c.tr('notifications.unreadOnly')),
            ),
            Run(c.tr('notifications.readAll'), () async {
              await s.acknowledge(
                api.markAllNotificationsRead(
                  idempotencyKey: nonce(),
                  body: NotificationReadAllInputBody(
                    box: selected.isEmpty
                        ? null
                        : NotificationReadAllInputBodyBox.fromJson(selected),
                  ),
                ),
              );
              reload();
            }),
          ]),
        ),
        Pages<Notification>(
          (cursor) async {
            final page = await api.listNotifications(
              cursor: cursor,
              unreadOnly: unread,
              box: selected.isEmpty
                  ? null
                  : ListNotificationsBox.fromJson(selected),
            );
            return (items: page.items, next: page.nextCursor);
          },
          (n, refresh) {
            final linked = notificationAction(c, n) != null;
            return Tile(
              notificationTitle(c, n),
              caption: _caption(c, n, linked),
              onTap: linked ? () => read(n, refresh, open: true) : null,
              actions: [
                if (n.readAt == null)
                  Run(c.tr('notifications.markRead'), () => read(n, refresh)),
                Run(c.tr('notifications.delete'), () async {
                  await s.acknowledge(
                    api.deleteNotification(id: n.id, idempotencyKey: nonce()),
                  );
                  refresh();
                }),
              ],
            );
          },
          key: ValueKey((unread, selected)),
          emptyKey: unread ? 'notifications.caughtUp' : 'notifications.empty',
        ),
      ]),
    );
  });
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
      return () => c.visit('campus');
    case 'account':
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
          ? () => c.visit('myReview', {'id': id})
          : null;
    }
  }
  if (n.targetCode.isEmpty) return null;
  if (n.targetStatus == 'owner_only' &&
      !const {'resource', 'community_post', 'group'}.contains(n.targetKind)) {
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
    if (n.targetStatus == 'owner_only' &&
        const {'resource', 'community_post'}.contains(n.targetKind))
      'mine': '1',
  });
}
