import '../../core/ui.dart';
import '../catalog/catalog.dart';

bool _wikiVisible(Notification n) =>
    n.targetStatus == 'accessible' &&
    RegExp(r'^[1-9]\d{9}$').hasMatch(n.targetCode) &&
    _slug.hasMatch(n.params.school ?? '');

Widget inbox(BuildContext c) {
  final api = c.session.api;
  return Load(api.getNotificationPreferences, (prefs, reload) {
    var like = prefs.likeEnabled,
        reply = prefs.replyEnabled,
        unread = false,
        box = '';
    return StatefulBuilder(
      builder: (context, set) => StackList([
        ExpansionTile(
          title: Text(c.tr('notifications.preferences.title')),
          children: [
            SwitchListTile(
              value: reply,
              onChanged: (v) => set(() => reply = v),
              title: Text(c.tr('notifications.preferences.reply_enabled')),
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
        Choice(c.tr('notifications.boxesLabel'), box, {
          '': c.tr('notifications.boxes.all'),
          for (final b in ListNotificationsBox.values)
            b.value: c.tr('notifications.boxes.${b.value}'),
        }, (v) => set(() => box = v)),
        SwitchListTile(
          value: unread,
          onChanged: (v) => set(() => unread = v),
          title: Text(c.tr('notifications.unreadOnly')),
        ),
        Run(c.tr('notifications.readAll'), () async {
          await api.markAllNotificationsRead(
            idempotencyKey: nonce(),
            body: NotificationReadAllInputBody(
              box: box.isEmpty
                  ? null
                  : NotificationReadAllInputBodyBox.fromJson(box),
            ),
          );
          reload();
        }),
        Pages<Notification>(
          (cursor) async {
            final page = await api.listNotifications(
              cursor: cursor,
              unreadOnly: unread,
              box: box.isEmpty ? null : ListNotificationsBox.fromJson(box),
            );
            return (items: page.items, next: page.nextCursor);
          },
          (n, refresh) => Tile(
            notificationTitle(c, n),
            caption: [
              if (n.targetKind == 'wiki_page' && !_wikiVisible(n))
                c.tr('wiki.unavailable')
              else if (n.targetTitle.isNotEmpty)
                n.targetTitle,
              c.date(n.updatedAt),
            ].join(' · '),
            onTap: notificationAction(c, n),
            actions: [
              if (n.readAt == null)
                Run(c.tr('notifications.markRead'), () async {
                  await api.markNotificationRead(
                    id: n.id,
                    idempotencyKey: nonce(),
                  );
                  refresh();
                }),
              Run(c.tr('notifications.delete'), () async {
                await api.deleteNotification(id: n.id, idempotencyKey: nonce());
                refresh();
              }),
            ],
          ),
          key: ValueKey((unread, box)),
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
    case 'wiki_page':
      if (!_wikiVisible(n)) return null;
      return () => openTarget(c, n.targetKind, n.targetCode, scopedSchool);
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
