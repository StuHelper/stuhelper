import '../../core/ui.dart';
import '../catalog/catalog.dart';

bool _wikiVisible(Notification n) =>
    n.targetStatus == NotificationTargetStatus.accessible &&
    n.targetCode.isNotEmpty && (n.params.school?.isNotEmpty ?? false);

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
            c.tr('notifications.${n.titleKey.value}', {
              ...n.params.toJson(),
              'count': n.actorCount,
            }),
            caption: [
              if (n.targetKind == 'wiki_page' && !_wikiVisible(n))
                c.tr('wiki.unavailable')
              else if (n.targetStatus != NotificationTargetStatus.unavailable)
                n.targetTitle,
              c.date(n.updatedAt),
            ].join(' · '),
            onTap:
                n.targetCode.isEmpty ||
                    n.targetStatus == NotificationTargetStatus.unavailable ||
                    (n.targetKind == 'wiki_page' && !_wikiVisible(n))
                ? null
                : () => openTarget(
                    c,
                    switch (n.targetKind) {
                      'review_reply' => 'review',
                      'community_post' || 'community_comment' => 'post',
                      _ => n.targetKind,
                    },
                    n.targetCode,
                    n.params.school ?? c.school,
                  ),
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
