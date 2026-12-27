import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';
import 'fields.dart';

part 'targets.dart';
part 'composer.dart';
part 'comments.dart';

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
  late String channel = context.param('channel'),
      campus = context.param('campus'),
      zone = context.param('zone');
  late _Link link = (
    kind: context.param('linked_kind'),
    id: context.param('linked_id'),
    name: '',
  );
  String query = '';
  bool filters = false;
  int reset = 0;

  void clear() {
    setState(() {
      channel = campus = zone = query = '';
      link = _none;
      reset++;
    });
  }

  @override
  Widget build(BuildContext c) {
    final school = c.school;
    return Load.sliver(
      () => c.session.api.communityMeta(school: school),
      (meta, retry) => content(c, meta),
      key: ValueKey(school),
    );
  }

  Widget content(BuildContext c, CommunityMeta meta) {
    final api = c.session.api, school = c.school, campuses = schoolCampuses(c);
    final validZone = _coreChannels.containsKey(zone) ? zone : '';
    final labels = _channels(c, meta, validZone);
    final selected = labels.containsKey(channel) ? channel : '';
    final kind = _kinds(c, meta, validZone).contains(link.kind)
        ? link.kind
        : null;
    final id = kind != null && link.id.isNotEmpty ? link.id : null;
    final filtered = [
      validZone,
      selected,
      campus,
      query,
      link.kind,
    ].any((v) => v.isNotEmpty);
    final listing = Pages<CommunityPost>(
      (cursor) async {
        final page = mine
            ? await api.listMyPosts(
                cursor: cursor,
                q: query.isEmpty ? null : query,
                zone: validZone.isEmpty
                    ? null
                    : ListMyPostsZone.fromJson(validZone),
                channel: selected.isEmpty ? null : selected,
              )
            : await api.listCommunityPosts(
                school: school,
                cursor: cursor,
                q: query.isEmpty ? null : query,
                campus: campus.isEmpty ? null : campus,
                zone: validZone.isEmpty
                    ? null
                    : ListCommunityPostsZone.fromJson(validZone),
                channel: selected.isEmpty ? null : selected,
                linkedKind: kind,
                linkedId: id,
              );
        return (items: page.items, next: page.nextCursor);
      },
      (p, refresh) {
        if (p is! CommunityPostObject) {
          return ShEmptyState(c.tr('community.unavailable'));
        }
        final live =
            p.state == CommunityPostObjectState.published &&
            p.unavailableReason == null;
        final available = live && !c.session.closing;
        Future<void> open({bool comments = false}) async {
          await c.push<void>(
            c.route('post', {
              'code': p.shortCode,
              'school': p.school,
              if (p.mine && !live) 'mine': '1',
              if (comments) 'section': 'comments',
            }),
          );
          if (mounted) refresh();
        }

        final linked = _linkedCard(p);
        final author = Text(
          _author(c, p.anonymous, p.anonymousLabel, p.author),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(color: c.secondary, fontSize: ShSharedTokens.textSm),
        );
        final tile = ShCard(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Expanded(
                    child: !p.anonymous && p.author?.username.isNotEmpty == true
                        ? TextButton(
                            onPressed: () => c.visit('publicProfile', {
                              'username': p.author!.username,
                            }),
                            child: author,
                          )
                        : author,
                  ),
                  if (p.locked)
                    Icon(
                      Icons.lock_outline,
                      size: 16,
                      semanticLabel: c.tr('community.locked'),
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
              if (p.mine) Text(c.tr('resources.${p.state.value}')),
              if (p.unavailableReason != null)
                Text(c.tr('community.unavailable')),
              if (p.tags.isNotEmpty)
                Text(p.tags.map((tag) => '#$tag').join(' ')),
              if (p.mutualAid case final aid?)
                Text(
                  [
                    if (aid.status != null)
                      c.tr('community.${aid.status!.value}'),
                    ?aid.location,
                    ?aid.timeHint,
                  ].join(' · '),
                ),
              if (live)
                for (final image in p.images.take(3))
                  if (image.mimeType.startsWith('image/') &&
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
                  if (available) ...[
                    Run(
                      '${p.liked ? '♥' : '♡'} ${c.tr('community.like')} ${p.likeCount}',
                      () => _like(c, p, refresh),
                    ),
                    if (c.allowed('favorites')) favorite(c, 'post', p.id),
                  ],
                  if (live)
                    TextButton.icon(
                      onPressed: () => open(comments: true),
                      icon: const Icon(Icons.chat_bubble_outline, size: 16),
                      label: Text(
                        '${c.tr('community.comments')} ${p.commentCount}',
                      ),
                    ),
                ],
              ),
            ],
          ),
          onTap: () => open(),
        );
        if (linked == null) return tile;
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            tile,
            _linkedCardWidget(c, linked, school: p.school),
          ],
        );
      },
      key: ValueKey((
        mine,
        school,
        validZone,
        selected,
        campus,
        query,
        kind,
        id,
        reset,
      )),
    );
    return slivers([
      box(
        ShPillBar(
          {'': c.tr('common.all'), ...labels},
          selected,
          (v) => setState(() => channel = v),
        ),
      ),
      box(
        SwitchListTile(
          dense: true,
          title: Text(c.tr('community.mine')),
          value: mine,
          onChanged: (v) {
            clear();
            setState(() => mine = v);
          },
        ),
      ),
      box(
        Row(
          children: [
            Expanded(
              child: ShSearchField(
                key: ValueKey(reset),
                initial: query,
                onSubmit: (v) => setState(() => query = v),
              ),
            ),
            IconButton(
              onPressed: () => setState(() => filters = !filters),
              tooltip: c.tr('common.filters'),
              icon: Icon(filters ? Icons.filter_list_off : Icons.filter_list),
            ),
            if (meta.postsEnabled && c.allowed('publish'))
              IconButton(
                tooltip: c.tr('community.new'),
                icon: const Icon(Icons.edit_outlined),
                onPressed: () async {
                  await c.push<void>(
                    c.route('publish', {
                      'school': school,
                      if (validZone.isNotEmpty) 'zone': validZone,
                      if (selected.isNotEmpty) 'channel': selected,
                      if (campus.isNotEmpty) 'campus': campus,
                    }),
                  );
                  if (mounted) setState(() => reset++);
                },
              ),
          ],
        ),
      ),
      if (filters)
        box(
          StackList([
            Choice(
              c.tr('community.zone'),
              validZone,
              {
                '': c.tr('common.all'),
                for (final z in _coreChannels.keys) z: c.tr('community.$z'),
              },
              (v) => setState(() {
                zone = v;
                channel = '';
                if (!_kinds(c, meta, zone).contains(link.kind)) link = _none;
              }),
            ),
            if (!mine && campuses.isNotEmpty)
              Choice(c.tr('catalog.campus'), campus, {
                '': c.tr('common.all'),
                for (final item in campuses) item.slug: item.name,
              }, (v) => setState(() => campus = v)),
            if (!mine)
              _LinkedTarget(
                school,
                meta,
                validZone,
                link,
                (v) => setState(() => link = v),
              ),
          ]),
        ),
      if (filtered)
        box(
          TextButton(
            onPressed: clear,
            child: Text(c.tr('common.clearFilters')),
          ),
        ),
      if (mine) ProtectedContentScope.sliver(child: listing) else listing,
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
    !post.locked &&
    (post.state == CommunityPostObjectState.published ||
        post.state == CommunityPostObjectState.pending);

CommunityLinkedCard? _linkedCard(CommunityPostObject p) {
  if (p.unavailableReason != null) return null;
  if (p.linkedCard != null) return p.linkedCard;
  if (p.linkedShortCode?.isNotEmpty != true || p.linkedKind == null) {
    return null;
  }
  return CommunityLinkedCard(
    available: true,
    kind: p.linkedKind!,
    code: p.linkedShortCode,
    id: p.linkedId ?? '',
    title: p.linkedTitle ?? p.linkedShortCode!,
  );
}

Future<void> _like(
  BuildContext c,
  CommunityPostObject p,
  VoidCallback reload,
) async {
  final api = c.session.api;
  if (p.liked) {
    await api.unlikeCommunityPost(
      shortCode: p.shortCode,
      idempotencyKey: nonce(),
    );
  } else {
    await api.likeCommunityPost(
      shortCode: p.shortCode,
      idempotencyKey: nonce(),
    );
  }
  if (c.mounted) reload();
}

Widget post(BuildContext c) => const _PostDetail();

class _PostDetail extends StatefulWidget {
  const _PostDetail();
  @override
  State<_PostDetail> createState() => _PostDetailState();
}

class _PostDetailState extends State<_PostDetail> {
  final write = CommunityWrite();
  late final session = context.session;
  late final code = context.param('code');
  late bool focus = context.param('section') == 'comments';
  @override
  Widget build(BuildContext c) {
    final api = session.api;
    return Load.sliver(
      protectedContent: false,
      () async {
        final p = await _loadPost(c);
        CommunityMeta? meta;
        Object? failure;
        if (mounted &&
            p?.state == CommunityPostObjectState.published &&
            p?.unavailableReason == null) {
          try {
            meta = await api.communityMeta(school: p!.school);
          } catch (e) {
            if (statusOf(e) == 401 || statusOf(e) == 403) rethrow;
            failure = e;
          }
        }
        return (post: p, meta: meta, failure: failure);
      },
      (data, reload) {
        final p = data.post, meta = data.meta;
        if (p == null) return box(Text(c.tr('community.unavailable')));
        final public =
            p.state == CommunityPostObjectState.published &&
            p.unavailableReason == null;
        final editable =
            _editable(p) &&
            !session.closing &&
            (!public || meta?.postsEnabled == true);
        final reply =
            public &&
            !p.locked &&
            !session.closing &&
            meta?.postsEnabled == true;
        final generation = session.sensitive.value;
        bool current() =>
            mounted &&
            session.member &&
            session.foreground.value &&
            session.sensitive.value == generation;
        Future<void> request(
          CommunityRequestKind kind,
          String? id,
          String reason, [
          String? category,
        ]) async {
          if (!current() || session.closing) return;
          if (reason.isEmpty || reason.runes.length > 500) {
            throw const FormatException();
          }
          final body = CommunityRequest(
            kind: kind,
            reason: reason,
            category: category,
          );
          await write.run(['request', id, body.toJson()], (key) async {
            final result = id == null
                ? await api.requestCommunityPost(
                    shortCode: code,
                    idempotencyKey: key,
                    body: body,
                  )
                : await api.requestCommunityComment(
                    id: id,
                    idempotencyKey: key,
                    body: body,
                  );
            if (c.mounted && current()) await showTaskReceipt(c, result.taskId);
          });
        }

        Widget flag(String? id) => report(
          c,
          (category, reason) =>
              request(CommunityRequestKind.report, id, reason, category),
          label: 'resources.report',
        );
        Widget appeal(String? id) => Run(c.tr('resources.appeal'), () async {
          final reason = await prompt(c, c.tr('resources.reason'));
          if (reason != null) {
            await request(CommunityRequestKind.appeal, id, reason);
          }
        });
        Widget withdraw(int revision, [String? id]) => Run(
          c.tr('resources.withdraw'),
          () async {
            if (!await confirm(c, 'community.withdraw') || !current()) return;
            final body = ExpectedRevision(expectedRevision: revision);
            await write.run(['withdraw', id, revision], (key) async {
              if (id == null) {
                await api.withdrawCommunityPost(
                  shortCode: code,
                  idempotencyKey: key,
                  body: body,
                );
                if (!c.mounted || !current()) return;
                if (c.canPop()) {
                  c.pop();
                } else {
                  c.go(c.route('community', {'school': p.school, 'mine': '1'}));
                }
              } else {
                await api.withdrawCommunityComment(
                  id: id,
                  idempotencyKey: key,
                  body: body,
                );
                if (current()) reload();
              }
            });
          },
        );
        Widget comment(
          CommunityComment? parent,
        ) => Run(c.tr('academic.review.reply'), () async {
          var body = '', anonymous = false;
          await panel(
            c,
            c.tr('academic.review.reply'),
            StatefulBuilder(
              builder: (context, set) => StackList([
                if (parent != null)
                  Text(
                    c.tr('academic.replies.replyingTo', {
                      'name': _author(
                        c,
                        parent.anonymous,
                        parent.anonymousLabel,
                        parent.author,
                      ),
                    }),
                  ),
                if (meta?.moderationMode == CommunityMetaModerationMode.pending)
                  Text(c.tr('community.pendingHint')),
                Input(c.tr('community.body'), (v) => body = v, multiline: true),
                if (meta?.allowAnonymous == true)
                  SwitchListTile(
                    value: anonymous,
                    onChanged: (v) => set(() => anonymous = v),
                    title: Text(c.tr('community.anonymous')),
                  ),
                Run(c.tr('common.submit'), () async {
                  if (!current() || !reply || session.closing) return;
                  if (body.trim().isEmpty || body.runes.length > 4000) {
                    throw const FormatException();
                  }
                  final input = NewComment(
                    body: body.trim(),
                    parentId: parent?.id,
                    anonymous: anonymous,
                  );
                  await write.run(['comment', input.toJson()], (key) async {
                    final result = await api.createCommunityComment(
                      shortCode: code,
                      idempotencyKey: key,
                      body: input,
                    );
                    if (!context.mounted || !current()) return;
                    context.pop();
                    c.toast('resources.${result.state}');
                    focus = true;
                    reload();
                  });
                }, filled: true),
                TextButton(
                  onPressed: () => context.pop(),
                  child: Text(c.tr('common.cancel')),
                ),
              ]),
            ),
          );
        });
        Widget row(CommunityComment item, VoidCallback refresh) {
          final published = item.state == CommunityCommentState.published;
          return Tile(
            _author(c, item.anonymous, item.anonymousLabel, item.author),
            menu: moderationMenu(c, item, refresh),
            caption: [
              if (item.isPostAuthor) c.tr('community.op'),
              if (!published) c.tr('resources.${item.state.value}'),
              item.body,
              c.date(item.createdAt),
            ].join('\n'),
            actions: [
              if (!item.anonymous && item.author?.username.isNotEmpty == true)
                publicName(c, item.author!.username),
              if (reply && published && item.parentId == null) comment(item),
              if (published && !item.mine && !session.closing) flag(item.id),
              if (item.mine &&
                  (published || item.state == CommunityCommentState.pending))
                withdraw(item.revision, item.id),
              if (item.mine &&
                  !session.closing &&
                  (item.state == CommunityCommentState.hidden ||
                      item.state == CommunityCommentState.removed))
                appeal(item.id),
            ],
          );
        }

        final details = slivers([
          box(
            StackList([
              Tile(
                p.title,
                caption: [
                  _author(c, p.anonymous, p.anonymousLabel, p.author),
                  [
                    if (p.mine) c.tr('resources.${p.state.value}'),
                    if (p.pinned) c.tr('community.pinned'),
                    if (p.locked) c.tr('community.locked'),
                    c.tr('community.${p.zone.value}'),
                    ?_channels(c, meta, p.zone.value)[p.channel],
                    c.date(p.createdAt),
                  ].join(' · '),
                  if (p.unavailableReason != null)
                    c.tr('community.unavailable'),
                  p.body,
                  if (p.tags.isNotEmpty) p.tags.map((v) => '#$v').join(' '),
                  if (p.mutualAid?.status case final status?)
                    c.tr('community.${status.value}'),
                  ?p.mutualAid?.location,
                  ?p.mutualAid?.timeHint,
                  ?p.mutualAid?.contactHint,
                ].join('\n'),
                menu: moderationMenu(c, p, reload),
                actions: [
                  if (!p.anonymous && p.author?.username.isNotEmpty == true)
                    publicName(c, p.author!.username),
                  if (public && !session.closing) ...[
                    Run(
                      '${p.liked ? '♥' : '♡'} ${c.tr('community.like')} ${p.likeCount}',
                      () => _like(c, p, reload),
                    ),
                    if (c.allowed('favorites')) favorite(c, 'post', p.id),
                    if (!p.mine) flag(null),
                  ],
                  if (editable)
                    Run(c.tr('community.edit'), () async {
                      await c.push<void>(
                        c.route('publish', {
                          'code': code,
                          'school': p.school,
                          if (!public) 'mine': '1',
                        }),
                      );
                      if (current()) reload();
                    }),
                  if (p.mine &&
                      (p.state == CommunityPostObjectState.published ||
                          p.state == CommunityPostObjectState.pending))
                    withdraw(p.revision),
                  if (p.mine &&
                      !session.closing &&
                      (p.state == CommunityPostObjectState.hidden ||
                          p.state == CommunityPostObjectState.removed))
                    appeal(null),
                ],
              ),
              if (data.failure case final failure?)
                ShErrorCard(failure, reload),
              if (_linkedCard(p) case final card?)
                _linkedCardWidget(c, card, school: p.school),
              if (public && editable && p.mutualAid != null)
                Wrap(
                  children: [
                    for (final status in StatusChangeBodyStatus.values)
                      Run(
                        c.tr('community.${status.value}'),
                        p.mutualAid!.status?.value == status.value
                            ? null
                            : () async {
                                final body = StatusChangeBody(
                                  expectedRevision: p.revision,
                                  status: status,
                                );
                                await write.run(['status', body.toJson()], (
                                  key,
                                ) async {
                                  await api.setMutualAidStatus(
                                    shortCode: code,
                                    idempotencyKey: key,
                                    body: body,
                                  );
                                  if (current()) reload();
                                });
                              },
                      ),
                  ],
                ),
              if (public) ...[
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
                _CommentHeading(p.commentCount, focus: focus),
                if (reply) comment(null),
              ],
            ]),
          ),
          if (public) ...[
            _Thread(code, row),
            _Thread(code, row, moderated: true),
          ],
        ]);
        return public ? details : ProtectedContentScope.sliver(child: details);
      },
    );
  }
}
