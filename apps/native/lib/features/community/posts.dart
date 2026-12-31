import '../../core/ui.dart';
import '../../api/binary.gen.dart';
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
  bool compact = false,
}) {
  for (final ext in c.extensions) {
    final builder = ext.communityLinkBuilders[card.kind];
    if (builder != null) return builder(c, card, school);
  }
  final targetCode = (card.code != null && card.code!.isNotEmpty)
      ? card.code!
      : card.id;
  return Material(
    color: compact ? c.soft : c.tokens.surfaceSunken,
    shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
    clipBehavior: Clip.antiAlias,
    // An unavailable embedded link must not activate the surrounding post.
    child: GestureDetector(
      excludeFromSemantics: true,
      onTap: () {},
      child: ShCompactRow(
        compact
            ? switch (card.kind) {
                'course' => c.tr('mobile.courseLink', {'name': card.title}),
                'resource' => c.tr('mobile.resourceLink', {'name': card.title}),
                _ => card.title,
              }
            : card.title,
        mini: compact,
        inline: true,
        caption: card.subtitle ?? '',
        icon: compact
            ? null
            : switch (card.kind) {
                'teacher' => ShIconName.userRound,
                'course' => ShIconName.bookOpen,
                'post' => ShIconName.messagesSquare,
                'group' => ShIconName.usersRound,
                _ => ShIconName.fileText,
              },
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
      ),
    ),
  );
}

String? channelLabel(BuildContext c, String channel) =>
    _channels(c, null, '')[channel];

Widget squareFeed(Widget tabs) => _Feed(tabs: tabs);
Widget campusFeed() => const _Feed(campusMode: true);

Widget feed(BuildContext c) => const _Feed();

class _Feed extends StatefulWidget {
  const _Feed({this.tabs, this.campusMode = false});
  final bool campusMode;
  final Widget? tabs;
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
  late String query = context.param('q');
  int reset = 0;

  @override
  Widget build(BuildContext c) {
    final school = c.school;
    return Load.sliver(
      () => c.session.api.communityMeta(school: school),
      (meta, retry) => content(c, meta),
      statusHeader: widget.tabs == null ? null : ShSquareHeader(widget.tabs!),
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
    final filtered =
        [
          validZone,
          campus,
          query,
          kind ?? '',
        ].where((v) => v.isNotEmpty).length +
        (mine ? 1 : 0);
    Future<void> filter() async {
      var my = mine,
          area = validZone,
          place = campus,
          target = link,
          search = query;
      var rev = 0;
      final apply = await ShFilterSheet.open(
        c,
        reset: () {
          my = false;
          area = place = search = '';
          target = _none;
          rev++;
        },
        builder: (sheet, set) => Column(
          children: [
            Input(
              c.tr('common.search'),
              (v) => search = v,
              initial: search,
              key: ValueKey(rev),
            ),
            CheckboxListTile(
              value: my,
              title: Text(c.tr('community.mine')),
              onChanged: (value) => set(() {
                my = value == true;
                place = '';
                target = _none;
              }),
            ),
            ShSelectRow(
              c.tr('community.zone'),
              area,
              {
                '': c.tr('common.all'),
                for (final z in _coreChannels.keys) z: c.tr('community.$z'),
              },
              (v) => set(() {
                area = v;
                if (!_kinds(c, meta, area).contains(target.kind)) {
                  target = _none;
                }
              }),
            ),
            if (!my && campuses.isNotEmpty)
              ShSelectRow(c.tr('catalog.campus'), place, {
                '': c.tr('common.all'),
                for (final item in campuses) item.slug: item.name,
              }, (v) => set(() => place = v)),
            if (!my)
              _LinkedTarget(
                school,
                meta,
                area,
                target,
                (v) => set(() => target = v),
              ),
          ],
        ),
      );
      if (!mounted || !apply) return;
      setState(() {
        if (area != zone || rev > 0) channel = '';
        mine = my;
        zone = area;
        campus = place;
        link = target;
        query = search.trim();
        reset++;
      });
    }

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

        if ((widget.tabs != null || widget.campusMode) && !mine && live) {
          return ShXhsNoteCard(
            p,
            key: ValueKey((p.id, p.revision)),
            channel: labels[p.channel],
            open: open,
            refresh: refresh,
            comments: () => open(comments: true),
          );
        }
        final linked = _linkedCard(p);
        final author = _author(c, p.anonymous, p.anonymousLabel, p.author);
        final location = campuses
            .where((e) => e.slug == p.campus)
            .firstOrNull
            ?.name;
        final images = [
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
        ];
        return ShFeedRow(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: 8,
            children: [
              Row(
                spacing: 8,
                children: [
                  ShAvatar(author, size: 28),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        InkWell(
                          onTap:
                              !p.anonymous &&
                                  p.author?.username.isNotEmpty == true
                              ? () => c.visit('publicProfile', {
                                  'username': p.author!.username,
                                })
                              : null,
                          child: Text(
                            author,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              fontSize: 13.5,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                        ),
                        Text(
                          [
                            relativeTime(c, p.publishedAt ?? p.createdAt),
                            ?location,
                          ].join(' · '),
                          style: Theme.of(c).textTheme.bodySmall?.copyWith(
                            fontSize: 11.5,
                            color: c.tokens.label2,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (p.locked)
                    Semantics(
                      label: c.tr('community.locked'),
                      child: const ShIcon(ShIconName.lock, size: 16),
                    ),
                  if (p.pinned)
                    ShIcon(ShIconName.mapPin, color: c.accent, size: 16),
                  if (labels[p.channel] case final label?)
                    ConstrainedBox(
                      constraints: BoxConstraints(
                        maxWidth: MediaQuery.sizeOf(c).width * .3,
                      ),
                      child: ShMicroTag('#$label'),
                    ),
                ],
              ),
              if (p.title.isNotEmpty)
                ShContentText(
                  p.title,
                  style: Theme.of(c).textTheme.titleMedium
                      ?.copyWith(fontSize: 15.5, height: 1.38),
                ),
              ShContentText(
                p.body,
                maxLines: 4,
                style: Theme.of(c).textTheme.bodyMedium
                    ?.copyWith(color: c.tokens.inkBody, height: 1.55),
              ),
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
              if (images.length == 1)
                ConstrainedBox(
                  constraints: const BoxConstraints(maxHeight: 210),
                  child: AspectRatio(aspectRatio: 1.6, child: images.single),
                )
              else if (images.isNotEmpty)
                Row(
                  spacing: 6,
                  children: [
                    for (final image in images)
                      Expanded(
                        child: AspectRatio(aspectRatio: 1, child: image),
                      ),
                  ],
                ),
              if (linked != null)
                _linkedCardWidget(c, linked, school: p.school),
              Row(
                children: [
                  Expanded(
                    child: Wrap(
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: 6,
                      children: [
                        if (available)
                          Run(
                            c.tr('community.like'),
                            () => _like(c, p, refresh),
                            icon: ShIconName.heart,
                            solid: p.liked,
                            count: p.likeCount,
                            color: p.liked ? c.tokens.badgeFill : null,
                          ),
                        if (live)
                          Run(
                            c.tr('community.comments'),
                            () => open(comments: true),
                            icon: ShIconName.messageCircle,
                            count: p.commentCount,
                          ),
                        if (available && c.allowed('favorites'))
                          favorite(c, 'post', p.id, compact: true),
                      ],
                    ),
                  ),
                  ?moderationMenu(c, p, refresh),
                ],
              ),
            ],
          ),
          band: true,
          onTap: () => open(),
        );
      },
      masonry: (widget.tabs == null && !widget.campusMode) || mine
          ? null
          : (p) => p is CommunityPostObject ? ShXhsNoteCard.estimate(p) : 80,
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
    final channels = ShFilterChipBar(
      {'': c.tr('common.all'), ...labels},
      selected,
      (v) => setState(() => channel = v),
      flat: widget.tabs != null || widget.campusMode,
    );
    return slivers([
      if (widget.campusMode)
        PinnedHeaderSliver(
          child: Material(color: c.surface, child: channels),
        )
      else if (widget.tabs != null)
        PinnedHeaderSliver(
          child: ShSquareHeader(
            widget.tabs!,
            filter: filter,
            count: filtered,
            channels: channels,
          ),
        )
      else ...[
        box(
          Row(
            children: [
              Expanded(
                child: Text(
                  c.tr('community.zone'),
                  style: Theme.of(c).textTheme.titleMedium,
                ),
              ),
              Flexible(child: ShFilterButton(filtered, filter)),
            ],
          ),
        ),
        box(channels),
      ],
      if (mine) ProtectedContentScope.sliver(child: listing) else listing,
    ]);
  }
}

class _PostImage extends StatelessWidget {
  const _PostImage(
    this.code,
    this.image, {
    super.key,
    required this.school,
    required this.revision,
    this.compact = true,
    this.cover = false,
  });
  final String school;
  final int revision;
  final String code;
  final CommunityImage image;
  final bool compact, cover;
  @override
  Widget build(BuildContext c) => ScopedPreview(
    protectedContent: true,
    path: BinaryEndpoint.getCommunityImage.template
        .replaceFirst('{short_code}', Uri.encodeComponent(code))
        .replaceFirst('{asset_id}', Uri.encodeComponent(image.mediaAssetId)),
    mime: image.mimeType,
    school: school,
    revision: revision,
    display: (bytes, scope) => compact
        ? Container(
            clipBehavior: Clip.antiAlias,
            decoration: cover
                ? const BoxDecoration()
                : BoxDecoration(
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(width: .5, color: c.tokens.separator),
                  ),
            child: ShScopedImage(
              scope: scope,
              bytes: bytes,
              purpose: DeliveryPurpose.memoryOnly,
              fit: BoxFit.cover,
              height: double.infinity,
              width: double.infinity,
              maxLongEdge: shMainstreamThumbnailLongEdgePx,
            ),
          )
        : MemoryPreview(bytes, image.mimeType, scope: scope),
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
  while (c.mounted) {
    final page = await api.listMyPosts(cursor: cursor);
    for (final post in page.items.whereType<CommunityPostObject>()) {
      if (post.mine && post.shortCode == code) return post;
    }
    cursor = page.nextCursor;
    if (!c.mounted || cursor == null || cursor.isEmpty || !seen.add(cursor)) {
      break;
    }
  }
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
          await editPanel(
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
                  onPressed: () => Navigator.maybePop(context),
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
              if (item.mine && published) withdraw(item.revision, item.id),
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
                      c.tr('community.like'),
                      () => _like(c, p, reload),
                      icon: ShIconName.heart,
                      solid: p.liked,
                      count: p.likeCount,
                      color: p.liked ? c.tokens.badgeFill : null,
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
              if (reply) comment(null),
            ]),
          ),
          if (public) ...[
            SliverList.builder(
              itemCount: p.images.length,
              itemBuilder: (context, index) {
                final image = p.images[index];
                if (!isPreviewableMime(image.mimeType) ||
                    image.sizeBytes > previewLimit) {
                  return const SizedBox.shrink();
                }
                return ConstrainedBox(
                  constraints: const BoxConstraints(minHeight: 180),
                  child: _PostImage(
                    code,
                    image,
                    school: p.school,
                    revision: p.revision,
                    key: ValueKey(image.mediaAssetId),
                    compact: false,
                  ),
                );
              },
            ),
            box(_CommentHeading(p.commentCount, focus: focus)),
            _Thread(code, row),
            _Thread(code, row, moderated: true),
          ],
        ]);
        return public ? details : ProtectedContentScope.sliver(child: details);
      },
    );
  }
}

class ShXhsNoteCard extends StatefulWidget {
  const ShXhsNoteCard(
    this.post, {
    super.key,
    required this.open,
    this.channel,
    this.refresh,
    this.comments,
    this.mini = false,
  });
  final CommunityPostObject post;
  final VoidCallback open;
  final VoidCallback? refresh;
  final Future<void> Function()? comments;
  final String? channel;
  final bool mini;

  static double estimate(CommunityPostObject p) =>
      (p.images.isEmpty ? ShGradients.coverHeight(p.id) : 155) +
      (p.title.characters.length > 12 ? 77 : 60) +
      (_linkedCard(p) == null ? 0 : 22);

  @override
  State<ShXhsNoteCard> createState() => _ShXhsNoteCardState();
}

class _ShXhsNoteCardState extends State<ShXhsNoteCard> {
  bool expanded = false;
  @override
  Widget build(BuildContext c) {
    final p = widget.post,
        mini = widget.mini,
        refresh = widget.refresh,
        comments = widget.comments;
    if (p.unavailableReason != null ||
        p.state != CommunityPostObjectState.published) {
      return ShEmptyState(c.tr('community.unavailable'));
    }
    final author = _author(c, p.anonymous, p.anonymousLabel, p.author);
    final target = _linkedCard(p);
    final image = p.images
        .where(
          (f) =>
              f.mimeType.startsWith('image/') &&
              isPreviewableMime(f.mimeType) &&
              f.sizeBytes <= previewLimit,
        )
        .firstOrNull;
    final tag = widget.channel ?? channelLabel(c, p.channel);
    final highlight = p.body.trim().isEmpty ? p.title : p.body;
    Widget chip(String text) => Container(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(4),
        color: Colors.black.withValues(alpha: image == null ? .24 : .42),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 2),
      child: Text(
        text,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(
          fontSize: 10.5,
          height: 1.2,
          color: Colors.white,
          fontWeight: FontWeight.w500,
        ),
      ),
    );
    final cover = Stack(
      fit: StackFit.expand,
      children: [
        if (image != null)
          ProtectedContentScope(
            child: _PostImage(
              p.shortCode,
              image,
              school: p.school,
              revision: p.revision,
              cover: true,
              key: ValueKey(image.mediaAssetId),
            ),
          )
        else
          DecoratedBox(
            decoration: BoxDecoration(gradient: ShGradients.cover(p.channel)),
            child: const ColoredBox(color: Color(0x90000000)),
          ),
        Padding(
          padding: EdgeInsets.all(mini ? 6 : 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                spacing: 4,
                children: [
                  if (tag != null) Flexible(child: chip(tag)),
                  if (p.pinned)
                    const ShIcon(
                      ShIconName.mapPin,
                      size: 12,
                      color: Colors.white,
                    ),
                  if (p.locked)
                    const ShIcon(
                      ShIconName.lock,
                      size: 12,
                      color: Colors.white,
                    ),
                  const Spacer(),
                  if (image != null)
                    Flexible(
                      child: chip(
                        c.tr('mobile.photos', {'count': p.images.length}),
                      ),
                    )
                  else if (p.tags.isNotEmpty)
                    Flexible(
                      child: Text(
                        '#${p.tags.first}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 10,
                          color: Colors.white,
                        ),
                      ),
                    ),
                ],
              ),
              if (image == null)
                Expanded(
                  child: Align(
                    alignment: AlignmentDirectional.bottomStart,
                    child: ShContentText(
                      highlight,
                      maxLines: mini ? 1 : 2,
                      style: TextStyle(
                        fontSize: mini ? 12 : 13.5,
                        color: Colors.white,
                        height: 1.3,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
    final likeColor = p.liked ? c.tokens.badgeFill : c.tokens.label2;
    return ShCard(
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (mini || image == null)
            SizedBox(
              height: mini ? 64 : ShGradients.coverHeight(p.id),
              child: cover,
            )
          else
            AspectRatio(aspectRatio: 1.18, child: cover),
          Padding(
            padding: const EdgeInsets.fromLTRB(8, 7, 8, 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 4,
              children: [
                ShContentText(
                  p.title.isEmpty ? p.body : p.title,
                  maxLines: 2,
                  style: TextStyle(
                    color: c.tokens.label,
                    fontSize: 13,
                    height: 1.35,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                if (!mini && target != null)
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: _linkedCardWidget(
                      c,
                      target,
                      school: p.school,
                      compact: true,
                    ),
                  ),
                if (!mini)
                  if (p.mutualAid case final aid?)
                    Text(
                      [
                        if (aid.status != null)
                          c.tr('community.${aid.status!.value}'),
                        ?aid.location,
                        ?aid.timeHint,
                      ].join(' · '),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(c).textTheme.labelSmall,
                    ),
                Row(
                  spacing: 4,
                  children: [
                    ShAvatar(
                      author,
                      size: 16,
                      gradient: ShGradients.avatar(author),
                    ),
                    Expanded(
                      child: InkWell(
                        onTap:
                            !p.anonymous &&
                                p.author?.username.isNotEmpty == true
                            ? () => c.visit('publicProfile', {
                                'username': p.author!.username,
                              })
                            : null,
                        child: Text(
                          author,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: 11,
                            color: c.tokens.label2,
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
                if (!mini || refresh != null)
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      if (!mini && refresh != null)
                        IconButton(
                          tooltip: MaterialLocalizations.of(c)
                              .moreButtonTooltip,
                          onPressed: () => setState(() => expanded = !expanded),
                          style: IconButton.styleFrom(
                            padding: EdgeInsets.zero,
                            minimumSize: const Size.square(44),
                            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          ),
                          icon: ShIcon(
                            ShIconName.ellipsis,
                            size: 14,
                            color: c.tokens.label2,
                          ),
                        ),
                      if (refresh != null && !c.session.closing)
                        ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: MediaQuery.sizeOf(c).width * .19,
                          ),
                          child: Run(
                            c.tr('community.like'),
                            () => _like(c, p, refresh),
                            icon: ShIconName.heart,
                            solid: p.liked,
                            color: likeColor,
                            count: p.likeCount,
                            compact: true,
                          ),
                        )
                      else ...[
                        ShIcon(
                          ShIconName.heart,
                          size: 12,
                          filled: p.liked,
                          color: likeColor,
                        ),
                        ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: MediaQuery.sizeOf(c).width * .16,
                          ),
                          child: Text(
                            '${p.likeCount}',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontSize: 11,
                              color: likeColor,
                              fontFeatures: tabular,
                            ),
                          ),
                        ),
                      ],
                    ],
                  ),
                if (expanded && !mini && refresh != null)
                  Wrap(
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      if (comments != null)
                        Run(
                          c.tr('community.comments'),
                          comments,
                          icon: ShIconName.messageCircle,
                          count: p.commentCount,
                          compact: true,
                        ),
                      if (!c.session.closing && c.allowed('favorites'))
                        favorite(c, 'post', p.id, compact: true),
                      ?moderationMenu(c, p, refresh),
                    ],
                  ),
              ],
            ),
          ),
        ],
      ),
      radius: 7,
      gap: 0,
      inset: 0,
      onTap: widget.open,
    );
  }
}
