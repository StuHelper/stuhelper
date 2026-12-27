import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';
import '../resources/resources.dart';

String _author(
  BuildContext c,
  bool anonymous,
  String? label,
  CommunityAuthor? author,
) {
  if (anonymous) {
    return label == null || label.isEmpty
        ? c.tr('academic.author.anonymous')
        : c.tr('community.anonymousLabel', {'label': label});
  }
  return author != null && author.displayName.isNotEmpty
      ? author.displayName
      : c.tr('academic.author.unavailable');
}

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

Widget feed(BuildContext c) => const _Feed();

class _Feed extends StatefulWidget {
  const _Feed();
  @override
  State<_Feed> createState() => _FeedState();
}

class _FeedState extends State<_Feed> {
  late bool mine = context.param('mine') == '1';
  String channel = '', query = '';
  late Future<CommunityMeta> metadata = loadMeta();

  Future<CommunityMeta> loadMeta() =>
      context.session.api.communityMeta(school: context.school);

  @override
  Widget build(BuildContext c) =>
      FutureBuilder(future: metadata, builder: content);

  Widget content(BuildContext c, AsyncSnapshot<CommunityMeta> snapshot) {
    final api = c.session.api, school = c.school;
    final labels = {
      for (final name in [
        'campus',
        'mutual_aid',
        'market',
        'team',
        'errand',
        'agency',
      ])
        name: c.tr('community.$name'),
      for (final item
          in snapshot.data?.extensionChannels ?? const <CommunityChannelSpec>[])
        item.channel: c.tr(item.labelKey),
    };
    return slivers([
      if (snapshot.hasError)
        box(
          ShErrorCard(
            snapshot.error!,
            () => setState(() => metadata = loadMeta()),
          ),
        )
      else if (!snapshot.hasData)
        box(const LinearProgressIndicator())
      else
        box(
          ShPillBar(
            {'': c.tr('common.all'), ...labels},
            channel,
            (v) => setState(() => channel = v),
          ),
        ),
      box(
        SwitchListTile(
          dense: true,
          title: Text(c.tr('community.mine')),
          value: mine,
          onChanged: (v) => setState(() => mine = v),
        ),
      ),
      box(ShSearchField(onSubmit: (v) => setState(() => query = v))),
      Pages<CommunityPost>(
        (cursor) async {
          final aid = channel == 'mutual_aid';
          final filter = channel == '' || aid ? null : channel;
          final page = mine
              ? await api.listMyPosts(
                  cursor: cursor,
                  q: query.isEmpty ? null : query,
                  zone: aid ? ListMyPostsZone.mutualAid : null,
                  channel: filter,
                )
              : await api.listCommunityPosts(
                  school: school,
                  cursor: cursor,
                  q: query.isEmpty ? null : query,
                  zone: aid ? ListCommunityPostsZone.mutualAid : null,
                  channel: filter,
                );
          return (items: page.items, next: page.nextCursor);
        },
        (p, refresh) {
          if (p is! CommunityPostObject) {
            return ShEmptyState(c.tr('community.unavailable'));
          }
          final image = p.images.firstOrNull;
          final tile = ShCard(
            Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        _author(c, p.anonymous, p.anonymousLabel, p.author),
                        style: TextStyle(
                          color: c.secondary,
                          fontSize: ShSharedTokens.textSm,
                        ),
                      ),
                    ),
                    if (p.pinned)
                      Icon(Icons.push_pin_outlined, color: c.accent, size: 16),
                    ?moderationMenu(c, p, refresh),
                  ],
                ),
                Text(
                  p.title,
                  style: const TextStyle(
                    fontSize: ShSharedTokens.textTitle,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                Text(p.body, maxLines: 5, overflow: TextOverflow.ellipsis),
                if (image != null &&
                    image.mimeType.startsWith('image/') &&
                    isPreviewableMime(image.mimeType) &&
                    image.sizeBytes <= previewLimit)
                  _PostImage(
                    p.shortCode,
                    image,
                    school: p.school,
                    revision: p.revision,
                    key: ValueKey(image.mediaAssetId),
                  ),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    if (labels[p.channel] case final label?)
                      Text(
                        label,
                        style: TextStyle(
                          fontSize: ShSharedTokens.textSm,
                          color: c.accent,
                        ),
                      ),
                    Icon(
                      p.liked ? Icons.favorite : Icons.favorite_border,
                      size: 16,
                    ),
                    Text('${p.likeCount}'),
                    const Icon(Icons.chat_bubble_outline, size: 16),
                    Text('${p.commentCount}'),
                  ],
                ),
              ],
            ),
            onTap: () => c.visit('post', {
              'school': p.school,
              'code': p.shortCode,
              if (p.mine && p.state != CommunityPostObjectState.published)
                'mine': '1',
            }),
          );
          if (p.linkedCard == null || p.unavailableReason != null) return tile;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              tile,
              _linkedCardWidget(c, p.linkedCard!, school: p.school),
            ],
          );
        },
        key: ValueKey((mine, channel, query)),
      ),
    ]);
  }
}

class _PostImage extends StatefulWidget {
  const _PostImage(
    this.code,
    this.image, {
    super.key,
    required this.school,
    required this.revision,
    this.compact = true,
  });
  final String school;
  final int revision;
  final String code;
  final CommunityImage image;
  final bool compact;
  @override
  State<_PostImage> createState() => _PostImageState();
}

class _PostImageState extends State<_PostImage> {
  late final s = context.session;
  late int authorized = s.sensitive.value;
  @override
  Widget build(BuildContext c) => ValueListenableBuilder(
    valueListenable: s.sensitive,
    builder: (_, generation, _) {
      if (generation != authorized) {
        return TextButton.icon(
          icon: const Icon(Icons.image_outlined),
          label: Text(c.tr('common.refresh')),
          onPressed: () => setState(() => authorized = generation),
        );
      }
      return ScopedPreview(
        protectedContent: false,
        path:
            '/api/v1/community/posts/${widget.code}/images/${widget.image.mediaAssetId}',
        mime: widget.image.mimeType,
        school: widget.school,
        revision: widget.revision,
        display: (bytes, scope) => widget.compact
            ? ClipRRect(
                borderRadius: BorderRadius.circular(ShSharedTokens.radiusXs),
                child: ShScopedImage(
                  scope: scope,
                  bytes: bytes,
                  purpose: DeliveryPurpose.memoryOnly,
                  fit: BoxFit.cover,
                  height: 168,
                  maxLongEdge: shMainstreamThumbnailLongEdgePx,
                ),
              )
            : MemoryPreview(bytes, widget.image.mimeType, scope: scope),
      );
    },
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
  return Load.sliver(protectedContent: false, () => _loadPost(c), (p, reload) {
    if (p == null) return box(Text(c.tr('community.unavailable')));
    final published = p.state == CommunityPostObjectState.published;
    final editable = _editable(p) && !s.closing;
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
    return slivers([
      box(
        StackList([
          Tile(
            p.title,
            caption: [
              _author(c, p.anonymous, p.anonymousLabel, p.author),
              p.body,
              ...p.tags,
              p.linkedTitle,
              p.mutualAid?.location,
              p.mutualAid?.timeHint,
              p.mutualAid?.contactHint,
            ].whereType<String>().join('\n'),
            menu: moderationMenu(c, p, reload),
            actions: [
              if (published && !s.closing) ...[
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
                if (c.allowed('favorites')) favorite(c, 'post', p.id),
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
                  if (!await confirm(c, 'community.withdraw') || !c.mounted) {
                    return;
                  }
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
                _PostImage(
                  code,
                  image,
                  school: p.school,
                  revision: p.revision,
                  key: ValueKey(image.mediaAssetId),
                  compact: false,
                ),
            Text(c.tr('community.comments')),
          ],
        ]),
      ),
      if (published)
        Pages<CommunityComment>(
          (cursor) async {
            final page = await api.listCommunityComments(
              shortCode: code,
              cursor: cursor,
            );
            return (items: page.items, next: page.nextCursor);
          },
          (item, refresh) => Tile(
            _author(c, item.anonymous, item.anonymousLabel, item.author),
            menu: moderationMenu(c, item, refresh),
            caption: item.body,
            actions: [
              if (!s.closing) comment(item.id),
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
