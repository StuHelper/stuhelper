import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';
import '../resources/resources.dart';

Widget _linkedCardWidget(
  BuildContext c,
  CommunityLinkedCard card, {
  required String school,
}) {
  for (final ext in c.extensions) {
    final builder = ext.communityLinkBuilders[card.kind];
    if (builder != null) return builder(c, card, school);
  }
  final targetCode = (card.code != null && card.code!.isNotEmpty)
      ? card.code!
      : card.id;
  return Tile(
    card.title,
    caption: card.subtitle ?? '',
    onTap: card.available && targetCode.isNotEmpty
        ? () {
            final params = <String, String>{
              if (school.isNotEmpty) 'school': school,
              'code': targetCode,
            };
            final target = switch (card.kind) {
              'course' ||
              'teacher' => ('subject', {'kind': card.kind, ...params}),
              'resource' => ('resource', params),
              'post' => ('post', params),
              'group' => ('group', params),
              _ => null,
            };
            if (target != null) c.visit(target.$1, target.$2);
          }
        : null,
  );
}

Widget feed(BuildContext c) {
  final api = c.session.api, school = c.school;
  var mine = false, zone = '';
  return StatefulBuilder(
    builder: (context, set) => StackList([
      FilledButton(
        onPressed: () => c.visit('publish'),
        child: Text(c.tr('community.new')),
      ),
      SwitchListTile(
        value: mine,
        onChanged: (v) => set(() => mine = v),
        title: Text(c.tr('community.mine')),
      ),
      Choice(c.tr('community.zone'), zone, {
        '': c.tr('common.all'),
        for (final z in ListCommunityPostsZone.values)
          z.value: c.tr('community.${z.value}'),
      }, (v) => set(() => zone = v)),
      Filtered(
        (q) => Pages<CommunityPost>(
          (cursor) async {
            final page = mine
                ? await api.listMyPosts(
                    cursor: cursor,
                    q: q.isEmpty ? null : q,
                    zone: zone == '' ? null : ListMyPostsZone.fromJson(zone),
                  )
                : await api.listCommunityPosts(
                    school: school,
                    cursor: cursor,
                    q: q.isEmpty ? null : q,
                    zone: zone == ''
                        ? null
                        : ListCommunityPostsZone.fromJson(zone),
                  );
            return (items: page.items, next: page.nextCursor);
          },
          (p, refresh) {
            if (p is! CommunityPostObject) {
              return Text(c.tr('community.unavailable'));
            }
            final tile = Tile(
              p.title,
              caption: [
                if (p.pinned) c.tr('community.pinned'),
                c.tr('community.${p.channel}'),
                p.body,
              ].join('\n'),
              menu: moderationMenu(c, p, refresh),
              onTap: () => c.visit('post', {
                'school': p.school,
                'code': p.shortCode,
                if (p.mine && p.state != CommunityPostObjectState.published)
                  'mine': '1',
              }),
            );
            if (p.linkedCard != null && p.unavailableReason == null) {
              return StackList([
                tile,
                _linkedCardWidget(c, p.linkedCard!, school: p.school),
              ]);
            }
            return tile;
          },
          key: ValueKey((mine, zone)),
        ),
      ),
    ]),
  );
}

// Non-public posts can only be read through the owner's paginated list.
Future<CommunityPostObject?> _loadPost(BuildContext c) async {
  final api = c.session.api, code = c.param('code');
  if (code.isEmpty) return null;
  if (c.param('mine') != '1') {
    final post = await api.getCommunityPost(shortCode: code);
    return post is CommunityPostObject ? post : null;
  }
  final seen = <String>{};
  String? cursor;
  do {
    final page = await api.listMyPosts(cursor: cursor);
    for (final post in page.items.whereType<CommunityPostObject>()) {
      if (post.mine && post.shortCode == code) return post;
    }
    cursor = page.nextCursor;
  } while (c.mounted &&
      cursor != null &&
      cursor.isNotEmpty &&
      seen.add(cursor));
  return null;
}

bool _editable(CommunityPostObject post) =>
    post.mine &&
    (post.state == CommunityPostObjectState.published ||
        post.state == CommunityPostObjectState.pending);

Widget post(BuildContext c) {
  final s = c.session, api = s.api, code = c.param('code');
  return Load(() => _loadPost(c), (p, reload) {
    if (p == null) return Text(c.tr('community.unavailable'));
    final published = p.state == CommunityPostObjectState.published;
    final editable = _editable(p);
    Widget comment(String? parent) => Run(
      c.tr('academic.review.reply'),
      p.locked
          ? null
          : () async {
              var body = '', anonymous = false;
              await panel(
                c,
                c.tr('academic.review.reply'),
                StatefulBuilder(
                  builder: (context, set) => StackList([
                    Input(
                      c.tr('community.body'),
                      (v) => body = v,
                      multiline: true,
                    ),
                    SwitchListTile(
                      value: anonymous,
                      onChanged: (v) => set(() => anonymous = v),
                      title: Text(c.tr('community.anonymous')),
                    ),
                    Run(c.tr('common.submit'), () async {
                      await api.createCommunityComment(
                        shortCode: code,
                        idempotencyKey: nonce(),
                        body: NewComment(
                          body: body,
                          parentId: parent,
                          anonymous: anonymous,
                        ),
                      );
                      if (context.mounted) context.pop();
                      reload();
                    }, filled: true),
                  ]),
                ),
              );
            },
    );
    Widget flag(String? commentId) => report(c, (category, reason) async {
      final body = CommunityRequest(
        kind: CommunityRequestKind.report,
        category: category,
        reason: reason,
      );
      if (commentId == null) {
        await api.requestCommunityPost(
          shortCode: code,
          idempotencyKey: nonce(),
          body: body,
        );
      } else {
        await api.requestCommunityComment(
          id: commentId,
          idempotencyKey: nonce(),
          body: body,
        );
      }
    });
    return StackList([
      Tile(
        p.title,
        caption: [
          p.author?.displayName ??
              p.anonymousLabel ??
              c.tr('academic.author.anonymous'),
          p.body,
          ...p.tags,
          p.linkedTitle,
          p.mutualAid?.location,
          p.mutualAid?.timeHint,
          p.mutualAid?.contactHint,
        ].whereType<String>().join('\n'),
        menu: moderationMenu(c, p, reload),
        actions: [
          if (published) ...[
            Run(
              '${p.liked ? '♥' : '♡'} ${c.tr('community.like')} ${p.likeCount}',
              () async {
                if (p.liked) {
                  await api.unlikeCommunityPost(
                    shortCode: code,
                    idempotencyKey: nonce(),
                  );
                } else {
                  await api.likeCommunityPost(
                    shortCode: code,
                    idempotencyKey: nonce(),
                  );
                }
                reload();
              },
            ),
            favorite(c, 'post', p.id),
            comment(null),
            if (!p.mine) flag(null),
          ],
          if (editable)
            Run(c.tr('community.edit'), () async {
              await c.push<void>(
                c.route('publish', {
                  'code': code,
                  'school': p.school,
                  if (!published) 'mine': '1',
                }),
              );
              reload();
            }),
          if (p.mine && p.state != CommunityPostObjectState.withdrawn)
            Run(c.tr('academic.review.withdraw'), () async {
              if (!await confirm(c, 'community.withdraw') || !c.mounted) return;
              await api.withdrawCommunityPost(
                shortCode: code,
                idempotencyKey: nonce(),
                body: ExpectedRevision(expectedRevision: p.revision),
              );
              if (c.mounted) c.pop();
            }),
        ],
      ),
      if (p.linkedCard != null && p.unavailableReason == null)
        _linkedCardWidget(c, p.linkedCard!, school: p.school),
      if (editable && p.mutualAid != null)
        Wrap(
          children: [
            for (final status in StatusChangeBodyStatus.values)
              Run(c.tr('community.${status.value}'), () async {
                await api.setMutualAidStatus(
                  shortCode: code,
                  idempotencyKey: nonce(),
                  body: StatusChangeBody(
                    expectedRevision: p.revision,
                    status: status,
                  ),
                );
                reload();
              }),
          ],
        ),
      if (published) ...[
        for (final image in p.images)
          if (isPreviewableMime(image.mimeType) &&
              image.sizeBytes <= previewLimit)
            Load(
              () => s.http.preview(
                '/api/v1/community/posts/$code/images/${image.mediaAssetId}',
                image.mimeType,
              ),
              (bytes, _) => MemoryPreview(bytes, image.mimeType),
            ),
        Text(c.tr('community.comments')),
        Pages<CommunityComment>(
          (cursor) async {
            final page = await api.listCommunityComments(
              shortCode: code,
              cursor: cursor,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (item, refresh) => Tile(
            item.author?.displayName ??
                item.anonymousLabel ??
                c.tr('academic.author.anonymous'),
            menu: moderationMenu(c, item, refresh),
            caption: item.body,
            actions: [
              comment(item.id),
              if (!item.mine)
                flag(item.id)
              else
                Run(c.tr('academic.review.withdraw'), () async {
                  if (!await confirm(c, 'community.withdraw') || !c.mounted) {
                    return;
                  }
                  await api.withdrawCommunityComment(
                    id: item.id,
                    idempotencyKey: nonce(),
                    body: ExpectedRevision(expectedRevision: item.revision),
                  );
                  refresh();
                }),
            ],
          ),
        ),
      ],
    ]);
  });
}

Widget publish(BuildContext c) {
  final api = c.session.api,
      school = c.school,
      code = c.param('code'),
      channelParam = c.param('channel'),
      linkedKindParam = c.param('linked_kind'),
      linkedIdParam = c.param('linked_id');
  return Load(
    () async {
      final p = code.isEmpty ? null : await _loadPost(c);
      final meta = await api.communityMeta(school: school);
      return (p: p, meta: meta);
    },
    (data, reload) {
      final p = data.p;
      if (code.isNotEmpty && (p == null || !_editable(p))) {
        return Text(c.tr('community.unavailable'));
      }
      final channelZones = <String, NewPostZone>{
        'campus': NewPostZone.square,
        'market': NewPostZone.mutualAid,
        'team': NewPostZone.mutualAid,
        'errand': NewPostZone.mutualAid,
        'agency': NewPostZone.mutualAid,
      };
      final channelOptions = <String, String>{
        for (final v in channelZones.keys) v: c.tr('community.$v'),
      };
      for (final spec in data.meta.extensionChannels) {
        channelOptions.putIfAbsent(
          spec.channel,
          () => c.tr(
            spec.labelKey.isNotEmpty
                ? spec.labelKey
                : 'community.${spec.channel}',
          ),
        );
        channelZones.putIfAbsent(
          spec.channel,
          () => spec.zone == 'mutual_aid'
              ? NewPostZone.mutualAid
              : NewPostZone.square,
        );
      }
      var title = p?.title ?? '',
          body = p?.body ?? '',
          anonymous = p?.anonymous ?? false,
          channel =
              p?.channel ??
              (channelOptions.containsKey(channelParam)
                  ? channelParam
                  : 'campus');
      final linkedKind =
          p?.linkedKind ??
          (linkedKindParam.isNotEmpty ? linkedKindParam : null);
      final linkedId =
          p?.linkedId ?? (linkedIdParam.isNotEmpty ? linkedIdParam : null);
      var location = p?.mutualAid?.location ?? '',
          time = p?.mutualAid?.timeHint ?? '',
          contact = p?.mutualAid?.contactHint ?? '';
      final files = {
        for (final f in p?.images ?? <CommunityImage>[])
          f.mediaAssetId: f.mimeType,
      };
      return StatefulBuilder(
        builder: (context, set) {
          final zone =
              channelZones[channel] ??
              (channel == 'campus'
                  ? NewPostZone.square
                  : NewPostZone.mutualAid);
          final aid = zone == NewPostZone.mutualAid;
          return StackList([
            if (p == null)
              Choice(
                c.tr('community.channel'),
                channel,
                channelOptions,
                (v) => set(() => channel = v),
              ),
            Input(
              c.tr('academic.editor.title'),
              (v) => title = v,
              initial: title,
            ),
            Input(
              c.tr('community.body'),
              (v) => body = v,
              initial: body,
              multiline: true,
            ),
            if (aid) ...[
              Input(
                c.tr('community.location'),
                (v) => location = v,
                initial: location,
              ),
              Input(c.tr('community.time'), (v) => time = v, initial: time),
              Input(
                c.tr('community.contact'),
                (v) => contact = v,
                initial: contact,
              ),
            ],
            if (data.meta.allowAnonymous)
              SwitchListTile(
                value: anonymous,
                onChanged: (v) => set(() => anonymous = v),
                title: Text(c.tr('community.anonymous')),
              ),
            assetPicker(c, files, image: true),
            Run(
              c.tr('common.submit'),
              !data.meta.postsEnabled
                  ? null
                  : () async {
                      final mutual = aid
                          ? MutualAid(
                              location: location,
                              timeHint: time,
                              contactHint: contact,
                            )
                          : null;
                      if (p == null) {
                        await api.createCommunityPost(
                          school: school,
                          idempotencyKey: nonce(),
                          body: NewPost(
                            zone: zone,
                            channel: channel,
                            title: title,
                            body: body,
                            anonymous: anonymous,
                            linkedKind: linkedKind,
                            linkedId: linkedId,
                            mediaAssetIds: files.keys.toList(),
                            mutualAid: mutual,
                          ),
                        );
                      } else {
                        await api.editCommunityPost(
                          shortCode: code,
                          idempotencyKey: nonce(),
                          body: EditPost(
                            expectedRevision: p.revision,
                            title: title,
                            body: body,
                            anonymous: anonymous,
                            linkedKind: linkedKind,
                            linkedId: linkedId,
                            mediaAssetIds: files.keys.toList(),
                            mutualAid: mutual,
                          ),
                        );
                      }
                      if (context.mounted) context.pop();
                    },
              filled: true,
            ),
          ]);
        },
      );
    },
  );
}
