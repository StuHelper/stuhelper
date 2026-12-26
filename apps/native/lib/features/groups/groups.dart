import '../../core/ui.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

Widget joinByInvite(BuildContext c) =>
    Run(c.tr('groups.joinByInvite'), () async {
      final api = c.session.api;
      final code = await prompt(c, c.tr('groups.fields.inviteCode'));
      if (code == null || !c.mounted) return;
      final result = await api.joinGroupByInvite(
        idempotencyKey: nonce(),
        body: JoinByInviteBody(code: code),
      );
      if (c.mounted) c.visit('group', {'code': result.shortCode});
    });

Widget groups(BuildContext c) {
  final api = c.session.api, school = c.school;
  var mine = false;
  return StatefulBuilder(
    builder: (context, set) => slivers([
      box(
        StackList([
          for (final entry in c.entries(MobileSlot.groupsDirectory))
            c.slotRow(entry),
          if (!c.session.closing)
            Wrap(
              children: [
                Run(
                  c.tr('groups.new'),
                  () => panel(c, c.tr('groups.new'), groupForm(c)),
                  filled: true,
                ),
                joinByInvite(c),
              ],
            ),
          SwitchListTile(
            value: mine,
            onChanged: (v) => set(() => mine = v),
            title: Text(c.tr('groups.tabs.mine')),
          ),
        ]),
      ),
      Filtered(
        (q) => Pages<Group>(
          (cursor) async {
            final page = mine
                ? await api.listMyGroups(school: school, cursor: cursor)
                : await api.listSchoolGroups(
                    school: school,
                    q: q.isEmpty ? null : q,
                    cursor: cursor,
                  );
            return (items: page.items, next: page.nextCursor);
          },
          (g, refresh) => Tile(
            g.name,
            caption: [
              g.description,
              c.tr('groups.joinModes.${g.joinMode.value}'),
            ].join('\n'),
            menu: moderationMenu(c, g, refresh),
            onTap: () =>
                c.visit('group', {'code': g.shortCode, 'school': g.school}),
          ),
        ),
        key: ValueKey(mine),
      ),
    ]),
  );
}

Widget groupForm(BuildContext c, [Group? group]) {
  final api = c.session.api, school = c.school;
  var name = group?.name ?? '',
      description = group?.description ?? '',
      mode = group?.joinMode.value ?? 'open',
      kind = group?.kind.value ?? 'study',
      visibility = group?.visibility.value ?? 'school';
  return StatefulBuilder(
    builder: (context, set) => StackList([
      Input(c.tr('groups.fields.name'), (v) => name = v, initial: name),
      Input(
        c.tr('groups.fields.description'),
        (v) => description = v,
        initial: description,
        multiline: true,
      ),
      Choice(c.tr('groups.kind'), kind, {
        for (final v in CreateGroupBodyKind.values)
          v.value: c.tr('groups.kinds.${v.value}'),
      }, (v) => set(() => kind = v)),
      Choice(c.tr('groups.fields.joinMode'), mode, {
        for (final v in CreateGroupBodyJoinMode.values)
          v.value: c.tr('groups.joinModes.${v.value}'),
      }, (v) => set(() => mode = v)),
      Choice(c.tr('groups.fields.visibility'), visibility, {
        for (final v in CreateGroupBodyVisibility.values)
          v.value: c.tr('groups.visibilities.${v.value}'),
      }, (v) => set(() => visibility = v)),
      Run(c.tr('common.submit'), () async {
        final body = CreateGroupBody(
          name: name,
          description: description,
          joinMode: CreateGroupBodyJoinMode.fromJson(mode),
          kind: CreateGroupBodyKind.fromJson(kind),
          visibility: CreateGroupBodyVisibility.fromJson(visibility),
        );
        if (group == null) {
          final created = await api.createGroup(
            school: school,
            idempotencyKey: nonce(),
            body: body,
          );
          if (context.mounted) context.pop();
          if (c.mounted) c.visit('group', {'code': created.shortCode});
        } else {
          await api.updateGroup(
            id: group.id,
            idempotencyKey: nonce(),
            body: UpdateGroupBody.fromJson({
              ...body.toJson(),
              'expected_revision': group.revision,
            }),
          );
          if (context.mounted) context.pop();
        }
      }, filled: true),
    ]),
  );
}

Widget group(BuildContext c) {
  final s = c.session, api = s.api, code = c.param('code');
  return Load.sliver(() => api.getGroup(id: code), (g, refresh) {
    final owner = g.myRole == GroupMyRole.owner,
        manager = owner || g.myRole == GroupMyRole.admin;
    final member = manager || g.myRole == GroupMyRole.member;
    var tab = 'announcements';
    return StatefulBuilder(
      builder: (_, set) => slivers([
        box(
          Tile(
            g.name,
            caption: [
              g.description,
              c.tr('groups.joinModes.${g.joinMode.value}'),
              '${g.memberCount} / ${g.memberLimit}',
            ].join('\n'),
            menu: moderationMenu(c, g, refresh),
            actions: [
              if (!member) ...[
                if (g.joinMode == GroupJoinMode.inviteOnly)
                  joinByInvite(c)
                else
                  Run(
                    c.tr(
                      g.joinMode == GroupJoinMode.open
                          ? 'groups.joinAction'
                          : 'groups.applyJoin',
                    ),
                    () async {
                      final message = g.joinMode == GroupJoinMode.open
                          ? ''
                          : await prompt(c, c.tr('groups.fields.joinMessage'));
                      if (message == null || !c.mounted) return;
                      final result = await api.joinGroup(
                        id: g.id,
                        idempotencyKey: nonce(),
                        body: JoinGroupBody(message: message),
                      );
                      if (c.mounted) {
                        c.toast(
                          result.status.value == 'pending'
                              ? 'groups.requestSent'
                              : 'groups.joined',
                        );
                      }
                      refresh();
                    },
                    filled: true,
                  ),
              ] else if (!owner)
                Run(c.tr('groups.leave'), () async {
                  if (!await confirm(c, 'groups.leave') || !c.mounted) return;
                  await api.leaveGroup(id: g.id, idempotencyKey: nonce());
                  refresh();
                }),
              if (manager)
                Run(c.tr('groups.edit'), () async {
                  await panel(c, c.tr('groups.edit'), groupForm(c, g));
                  refresh();
                }),
              if (!owner)
                report(c, (category, reason) async {
                  await api.reportGroup(
                    id: g.id,
                    idempotencyKey: nonce(),
                    body: ReportGroupBody(
                      kind: ReportGroupBodyKind.report,
                      category: category,
                      reason: reason,
                    ),
                  );
                }),
            ],
          ),
        ),
        if (member) ...[
          box(
            ShPillBar(
              {
                for (final key in [
                  'announcements',
                  'members',
                  if (manager) ...['requests', 'invites'],
                ])
                  key: c.tr('groups.tabs.$key'),
              },
              tab,
              (v) => set(() => tab = v),
            ),
          ),
          if (tab == 'announcements') ...[
            if (manager && !s.closing) box(announcement(c, g, refresh)),
            Pages<GroupAnnouncement>(
              (cursor) async {
                final page = await api.listGroupAnnouncements(
                  id: g.id,
                  cursor: cursor,
                );
                return (items: page.items, next: page.nextCursor);
              },
              (a, reload) => Tile(
                a.title,
                caption: [
                  if (a.pinned) c.tr('groups.pinned'),
                  a.authorDisplayName,
                  a.body,
                ].join('\n'),
                actions: [
                  if (manager)
                    Run(c.tr('groups.deleteAction'), () async {
                      if (!await confirm(c, 'groups.deleteAction') ||
                          !c.mounted) {
                        return;
                      }
                      await api.deleteGroupAnnouncement(
                        id: g.id,
                        announcementId: a.id,
                      );
                      reload();
                    }),
                ],
              ),
            ),
          ],
          if (tab == 'members')
            Pages<GroupMember>(
              (cursor) async {
                final page = await api.listGroupMembers(
                  id: g.id,
                  cursor: cursor,
                );
                return (items: page.items, next: page.nextCursor);
              },
              (m, _) => Tile(
                m.displayName,
                caption: c.tr('groups.roles.${m.role.value}'),
                actions: [
                  if (manager &&
                      m.userId != s.user?.id &&
                      m.role != GroupMemberRole.owner)
                    for (final a in UpdateMemberBodyAction.values)
                      if (owner ||
                          a == UpdateMemberBodyAction.remove &&
                              m.role == GroupMemberRole.member)
                        Run(c.tr('groups.memberActions.${a.name}'), () async {
                          if (!await confirm(
                                c,
                                'groups.memberActions.${a.name}',
                              ) ||
                              !c.mounted) {
                            return;
                          }
                          await api.updateGroupMember(
                            id: g.id,
                            userId: m.userId,
                            idempotencyKey: nonce(),
                            body: UpdateMemberBody(action: a),
                          );
                          refresh();
                        }),
                ],
              ),
            ),
          if (manager && tab == 'requests')
            Pages<GroupJoinRequest>(
              (cursor) async {
                final page = await api.listGroupJoinRequests(
                  id: g.id,
                  cursor: cursor,
                  state: ListGroupJoinRequestsState.pending,
                );
                return (items: page.items, next: page.nextCursor);
              },
              (r, reload) => Tile(
                r.displayName,
                caption: r.message,
                actions: [
                  for (final decision in DecideRequestBodyDecision.values)
                    Run(c.tr('groups.${decision.value}'), () async {
                      await api.decideGroupJoinRequest(
                        id: g.id,
                        requestId: r.id,
                        idempotencyKey: nonce(),
                        body: DecideRequestBody(decision: decision),
                      );
                      reload();
                    }),
                ],
              ),
            ),
          if (manager && tab == 'invites') invites(c, g),
        ],
      ]),
    );
  });
}

Widget invites(BuildContext c, Group g) {
  final api = c.session.api;
  var uses = '1', days = '7', revision = 0;
  String? code;
  return StatefulBuilder(
    builder: (context, set) => slivers([
      box(
        StackList([
          Input(c.tr('groups.fields.maxUses'), (v) => uses = v, initial: uses),
          Input(
            c.tr('groups.fields.expiresDays'),
            (v) => days = v,
            initial: days,
          ),
          Run(c.tr('groups.createInvite'), () async {
            final invite = await api.createGroupInvite(
              id: g.id,
              idempotencyKey: nonce(),
              body: CreateInviteBody(
                maxUses: int.parse(uses),
                expiresDays: int.parse(days),
              ),
            );
            if (context.mounted) {
              set(() {
                code = invite.code;
                revision++;
              });
            }
          }),
          if (code != null) SelectableText(code!),
        ]),
      ),
      Pages<GroupInvite>(
        (cursor) async {
          final page = await api.listGroupInvites(id: g.id, cursor: cursor);
          return (items: page.items, next: page.nextCursor);
        },
        (invite, reload) => Tile(
          invite.codePrefix,
          caption: c.date(invite.expiresAt),
          actions: [
            if (invite.revokedAt == null)
              Run(c.tr('groups.revoke'), () async {
                await api.revokeGroupInvite(id: g.id, inviteId: invite.id);
                if (context.mounted) set(() => code = null);
                reload();
              }),
          ],
        ),
        key: ValueKey(revision),
      ),
    ]),
  );
}

Widget announcement(BuildContext c, Group g, VoidCallback refresh) =>
    Run(c.tr('groups.newAnnouncement'), () async {
      var title = '', body = '', pin = false;
      final api = c.session.api;
      await panel(
        c,
        c.tr('groups.newAnnouncement'),
        StatefulBuilder(
          builder: (context, set) => StackList([
            Input(c.tr('groups.fields.announcementTitle'), (v) => title = v),
            Input(
              c.tr('groups.fields.announcementBody'),
              (v) => body = v,
              multiline: true,
            ),
            SwitchListTile(
              value: pin,
              onChanged: (v) => set(() => pin = v),
              title: Text(c.tr('groups.pinAnnouncement')),
            ),
            Run(c.tr('groups.publishAnnouncement'), () async {
              await api.createGroupAnnouncement(
                id: g.id,
                idempotencyKey: nonce(),
                body: CreateAnnouncementBody(
                  title: title,
                  body: body,
                  pinned: pin,
                ),
              );
              if (context.mounted) context.pop();
              refresh();
            }, filled: true),
          ]),
        ),
      );
    });
