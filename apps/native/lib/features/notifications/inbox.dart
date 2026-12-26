import '../../core/ui.dart';
import '../catalog/catalog.dart';

Widget inbox(BuildContext c) {
  final s = c.session, api = s.api;
  return Load.sliver(api.getNotificationPreferences, (prefs, reload) {
    var like = prefs.likeEnabled,
        reply = prefs.replyEnabled,
        unread = false,
        selected = '';
    final opening = <String>{};
    Future<void> read(Notification n, VoidCallback refresh) async {
      if (n.readAt != null) return;
      await s.acknowledge(
        api.markNotificationRead(id: n.id, idempotencyKey: nonce()),
      );
      refresh();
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
          (n, refresh) => Tile(
            notificationTitle(c, n),
            caption: [
              if (n.targetTitle.isNotEmpty) n.targetTitle,
              c.date(n.updatedAt),
            ].join(' · '),
            onTap: () async {
              if (!opening.add(n.id)) return;
              try {
                await read(n, refresh);
                if (!c.mounted) return;
                final open = notificationAction(c, n);
                if (open == null) {
                  c.toast('notifications.unavailable');
                  return;
                }
                open();
              } catch (e) {
                if (c.mounted) c.toast(problemKey(e));
              } finally {
                opening.remove(n.id);
              }
            },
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
          ),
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

final _uuid = RegExp(r'^[a-fA-F0-9]{8}-(?:[a-fA-F0-9]{4}-){3}[a-fA-F0-9]{12}$');
final _slug = RegExp(r'^[a-z0-9][a-z0-9-]{1,47}$');

VoidCallback? notificationAction(BuildContext c, Notification n) {
  if (!const {'accessible', 'owner_only'}.contains(n.targetStatus)) return null;
  final id = n.targetId;
  final school = n.params.school;
  final scopedSchool = school != null && _slug.hasMatch(school) ? school : '';
  switch (n.targetKind) {
    case 'oauth_app':
      return c.allowed('developerApps') ? () => c.visit('developerApps') : null;
    case 'role_binding':
      return () => c.visit('campus');
    case 'account':
    case 'profile':
      return () => c.visit('profile');
    case 'teacher_homepage':
      if (id == null || !_uuid.hasMatch(id)) return null;
      return () =>
          c.visit('teacherHomepage', {'id': id, 'school': scopedSchool});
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
      return () => c.visit('feedbackDetail', {'id': id});
    }
    if (n.targetStatus == 'owner_only' &&
        const {'review', 'review_reply'}.contains(n.targetKind)) {
      return () => c.visit('myReview', {'id': id});
    }
  }
  if (n.targetCode.isEmpty) return null;
  final kind = switch (n.targetKind) {
    'review_reply' => 'review',
    'community_post' || 'community_comment' => 'post',
    _ => n.targetKind,
  };
  final page = targetPage(kind);
  if (page == null) return null;
  return () => c.visit(page, {
    'kind': kind,
    'code': n.targetCode,
    'school': scopedSchool.isEmpty ? c.school : scopedSchool,
    if (n.targetStatus == 'owner_only' &&
        const {'resource', 'community_post'}.contains(n.targetKind))
      'mine': '1',
  });
}
