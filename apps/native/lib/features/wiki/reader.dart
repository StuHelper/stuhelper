import 'dart:async';

import 'package:flutter/rendering.dart' show RenderSliver, ScrollDirection;

import '../../core/ui.dart';
import '../favorites/favorites.dart' show folders;
import '../moderation/report.dart';
import '../moderation/triage.dart';
import 'revision_image.dart';
import 'ast_renderer.dart';

// A sheet lives above the route's normal protected subtree. Drop the
// overlay and its captured text as soon as the owning read expires.
Future<void> wikiSheet(
  BuildContext c,
  String title,
  Widget content, {
  bool list = false,
}) async {
  final session = c.session,
      scope = c.session.captureRead(c.school, 'wiki-sheet', title);
  ModalRoute<void>? sheet;
  void close() {
    final route = sheet;
    if (route != null && route.isActive) route.navigator?.removeRoute(route);
  }

  session.mediaChanges.addListener(close);
  try {
    await showModalBottomSheet<void>(
      context: c,
      useSafeArea: true,
      isScrollControlled: true,
      builder: (context) {
        sheet = ModalRoute.of<void>(context);
        if (!c.mounted || !session.accepts(scope)) {
          return const SizedBox.shrink();
        }
        final heading = Text(
          title,
          style: Theme.of(context).textTheme.titleLarge,
        );
        return ProtectedContentScope(
          child: Padding(
            padding: EdgeInsetsDirectional.fromSTEB(
              16,
              16,
              16,
              16 + MediaQuery.viewInsetsOf(context).bottom,
            ),
            child: list
                ? FractionallySizedBox(
                    heightFactor: .8,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        heading,
                        Expanded(child: content),
                      ],
                    ),
                  )
                : SingleChildScrollView(child: StackList([heading, content])),
          ),
        );
      },
    );
  } finally {
    session.mediaChanges.removeListener(close);
  }
}

Widget versionTile(BuildContext c, WikiVersion r, VoidCallback open) => Tile(
  [
    c.tr('wiki.version', {'version': r.versionNo}),
    r.title,
  ].join(' · '),
  caption: [
    if (r.summary.isNotEmpty) r.summary,
    if (r.addedLines != null && r.removedLines != null)
      '\u2066+${r.addedLines} −${r.removedLines}\u2069',
    r.author?.displayName.isNotEmpty == true
        ? r.author!.displayName
        : c.tr('academic.author.anonymous'),
    c.tr('wiki.origin.${r.origin}'),
    c.date(r.publishedAt),
  ].join(' · '),
  onTap: open,
);

class WikiReader extends StatefulWidget {
  const WikiReader(
    this.document,
    this.anchor, {
    super.key,
    required this.reload,
  });
  final WikiDocument document;
  final VoidCallback reload;
  final String anchor;
  @override
  State<WikiReader> createState() => _WikiReaderState();
}

class _WikiReaderState extends State<WikiReader> {
  WikiPage get page => widget.document.page;
  late final session = context.session;
  late final api = session.api;
  final viewport = GlobalKey<_WikiViewportState>();
  void follow(String code) =>
      context.visit('wikiPage', {'school': page.school, 'code': code});

  Future<void> reportIssue() async {
    final generation = session.sensitive.value;
    ViolationCategory? category;
    var reason = '';
    String? key;
    final operation = PreviewCancellation();
    try {
      await wikiSheet(
        context,
        context.tr('wiki.report'),
        StatefulBuilder(
          builder: (c, set) => StackList([
            Text(
              [
                page.revision.title,
                c.tr('wiki.version', {'version': page.revision.versionNo}),
              ].join(' · '),
            ),
            violations(
              c,
              category,
              (v) => set(() {
                category = v;
                key = null;
              }),
            ),
            TextField(
              decoration: InputDecoration(
                floatingLabelBehavior: FloatingLabelBehavior.auto,
                labelText: c.tr('academic.review.reason'),
              ),
              maxLines: 4,
              maxLength: 500,
              onChanged: (v) => set(() {
                reason = v.trim();
                key = null;
              }),
            ),
            Run(
              c.tr('common.submit'),
              category == null || reason.isEmpty
                  ? null
                  : () async {
                      if (!mounted || generation != session.sensitive.value) {
                        return;
                      }
                      final request = key ??= nonce();
                      try {
                        await api.createSchoolWikiReport(
                          school: page.school,
                          shortCode: page.shortCode,
                          cancelToken: operation.cancelToken,
                          idempotencyKey: request,
                          body: ReportInputBody(
                            category: category!.value,
                            reason: reason,
                            revisionId: page.revision.id,
                          ),
                        );
                      } catch (e) {
                        final status = statusOf(e);
                        if (status != null && status >= 400 && status < 500) {
                          key = null;
                        }
                        rethrow;
                      }
                      if (c.mounted && generation == session.sensitive.value) {
                        c.pop();
                        if (mounted) {
                          context.toast('academic.review.reportSent');
                        }
                      }
                    },
              filled: true,
            ),
          ]),
        ),
      );
    } finally {
      operation.cancel();
      reason = '';
      category = null;
      key = null;
    }
  }

  bool showHistory = false;

  Widget history(BuildContext c) => Pages<WikiVersion>(
    (cursor) async {
      final result = await api.listSchoolWikiHistory(
        school: page.school,
        shortCode: page.shortCode,
        cursor: cursor,
      );
      return (items: result.items, next: result.nextCursor);
    },
    (r, _) => versionTile(
      c,
      r,
      () => c.visit('wikiHistory', {
        'school': page.school,
        'code': page.shortCode,
        'id': r.id,
      }),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final c = context, names = page.section.names, theme = Theme.of(c);
    final document = widget.document;
    final first = document.index.blocks.firstOrNull;
    final node = first == null ? null : document.nodes[first.rootNodeIndex];
    final sameTitle =
        node != null &&
        node.type == WikiNodeType.heading &&
        node.level == 1 &&
        document.label(node, c.tr('wiki.unavailable')).trim() ==
            page.revision.title.trim();
    return slivers([
      box(
        StackList([
          Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              TextButton(
                onPressed: () => c.visit('wiki', {'school': page.school}),
                child: Text(c.tr('wiki.title')),
              ),
              for (final ref in page.breadcrumbs) ...[
                const Text('/'),
                TextButton(
                  onPressed: () => follow(ref.shortCode),
                  child: Text(ref.title),
                ),
              ],
            ],
          ),
          if (!sameTitle)
            Text(
              page.revision.title,
              style: theme.textTheme.headlineMedium?.copyWith(
                fontSize: 24,
                fontWeight: FontWeight.w600,
              ),
            ),
          if (!showHistory && page.revision.summary.isNotEmpty)
            Text(page.revision.summary),
          Text(
            [
              names[session.http.locale] ?? names['zh-CN'] ?? page.section.slug,
              c.tr('wiki.version', {'version': page.revision.versionNo}),
              page.campus.isEmpty
                  ? c.tr('wiki.schoolWide')
                  : session.schools
                            .where((s) => s.slug == page.school)
                            .firstOrNull
                            ?.campuses
                            .where((v) => v.slug == page.campus)
                            .firstOrNull
                            ?.name ??
                        page.campus,
              c.tr('wiki.${page.protection}'),
              c.date(page.revision.publishedAt),
            ].join(' · '),
            style: theme.textTheme.bodySmall,
          ),
          Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (page.toc.isNotEmpty)
                Run(c.tr('wiki.toc'), () async {
                  await viewport.currentState?.outline();
                }, filled: true),
              TextButton(
                onPressed: () => c.visit('wikiEditor', {
                  'school': page.school,
                  'code': page.shortCode,
                }),
                child: Text(c.tr('wiki.edit')),
              ),
              if (c.allowed('favorites')) _Favorite(page.id),
            ],
          ),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                TextButton.icon(
                  label: Text(c.tr('wiki.history')),
                  icon: RotatedBox(
                    quarterTurns: showHistory ? 2 : 0,
                    child: const ShIcon(ShIconName.chevronDown),
                  ),
                  onPressed: () => setState(() => showHistory = !showHistory),
                ),
                if (!session.closing) Run(c.tr('wiki.report'), reportIssue),
                TextButton(
                  onPressed: () => c.visit('wikiWorkspace', {
                    'school': page.school,
                    'tab': 'reports',
                  }),
                  child: Text(c.tr('wiki.reports')),
                ),
                if (c.allowed('feedback') && !session.closing)
                  TextButton(
                    onPressed: () => c.visit('feedback', {
                      'category': 'suggestion',
                      'wikiSchool': page.school,
                      'wikiCode': page.shortCode,
                      'wikiVersion': page.revision.versionNo.toString(),
                    }),
                    child: Text(c.tr('wiki.feedback')),
                  ),
                if (wikiId.hasMatch(page.section.id))
                  ?moderationMenu(c, page, widget.reload),
              ],
            ),
          ),
        ]),
      ),
      if (showHistory) ...[
        box(
          TextButton.icon(
            icon: const ShIcon(ShIconName.arrowLeftRight),
            label: Text(c.tr('compare.add')),
            onPressed: () => c.visit('wikiHistory', {
              'school': page.school,
              'code': page.shortCode,
            }),
          ),
        ),
        history(c),
      ],
      WikiViewport(
        widget.document,
        key: viewport,
        anchor: widget.anchor,
        showToc: false,
      ),
      box(
        StackList([
          const Divider(),
          Text(c.tr('wiki.backlinks'), style: theme.textTheme.titleLarge),
        ]),
      ),
      Pages<WikiEntry>(
        (cursor) async {
          final result = await api.listSchoolWikiBacklinks(
            school: page.school,
            shortCode: page.shortCode,
            cursor: cursor,
          );
          return (items: result.items, next: result.nextCursor);
        },
        (entry, _) => Tile(
          entry.title,
          caption: [entry.shortCode, c.date(entry.publishedAt)].join(' · '),
          onTap: () => follow(entry.shortCode),
        ),
      ),
    ]);
  }
}

// Published, historical and preview content share the same two-pass
// positioning. Only semantic blocks near the destination are mounted.
class WikiViewport extends StatefulWidget {
  const WikiViewport(
    this.document, {
    super.key,
    this.anchor = '',
    this.showToc = true,
    this.leaveMessage,
  });
  final String? leaveMessage;
  final WikiContent document;
  final String anchor;
  final bool showToc;
  @override
  State<WikiViewport> createState() => _WikiViewportState();
}

class _WikiViewportState extends State<WikiViewport> {
  WikiImages get images => widget.document.images;
  late final session = context.session;
  final anchors = <String, GlobalKey>{};
  final body = GlobalKey();
  int? initialBlock;
  int seek = 0, seed = 0;
  String? target;
  Size? viewport;
  ScrollNotificationObserverState? observer;

  void onScroll(ScrollNotification event) {
    if (event is UserScrollNotification &&
        event.depth == 0 &&
        event.metrics.axis == Axis.vertical &&
        event.direction != ScrollDirection.idle) {
      target = null;
      seek++;
    }
  }

  @override
  void dispose() {
    observer?.removeListener(onScroll);
    super.dispose();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    observer?.removeListener(onScroll);
    observer = ScrollNotificationObserver.maybeOf(context);
    observer?.addListener(onScroll);
    final next = MediaQuery.sizeOf(context);
    if (viewport == null) {
      jump(widget.anchor);
    } else if (viewport != next && target != null) {
      jump(target!);
    }
    viewport = next;
  }

  @override
  void didUpdateWidget(WikiViewport oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.anchor != oldWidget.anchor) jump(widget.anchor);
  }

  void jump(String name) {
    final node = widget.document.headings[name];
    final blockIndex = widget.document.headingBlocks[node?.index];
    if (blockIndex == null) return;
    target = name;
    final attempt = ++seek;
    final scope = session.captureRead(
      images.school,
      images.code,
      images.revision,
    );
    bool active() => mounted && attempt == seek && session.accepts(scope);
    void refine(Duration _) {
      if (!active()) return;
      final current = anchors[name]?.currentContext;
      if (current != null) {
        unawaited(Scrollable.ensureVisible(current));
      }
    }

    WidgetsBinding.instance.addPostFrameCallback((time) {
      if (!active()) return;
      if (anchors[name]?.currentContext != null) return refine(time);
      final list = body.currentContext?.findRenderObject() as RenderSliver?;
      if (list == null || !list.attached) return;
      final position = Scrollable.of(context).position;
      final extent =
          list.geometry!.scrollExtent / widget.document.index.blocks.length;
      final estimate =
          list.constraints.precedingScrollExtent + extent * blockIndex;
      setState(() {
        initialBlock = blockIndex;
        seed = attempt;
      });
      position.jumpTo(estimate.clamp(0.0, position.maxScrollExtent));
      WidgetsBinding.instance.addPostFrameCallback(refine);
    });
    WidgetsBinding.instance.scheduleFrame();
  }

  void follow(String code, [String anchor = '']) async {
    if (code == images.code && anchor.isNotEmpty) {
      jump(anchor);
    } else {
      final scope = session.captureRead(
        images.school,
        images.code,
        images.revision,
      );
      final message = widget.leaveMessage;
      if (message != null && !await confirm(context, message)) return;
      if (!mounted || !session.accepts(scope)) return;
      context.visit('wikiPage', {
        'school': images.school,
        'code': code,
        if (anchor.isNotEmpty) 'anchor': anchor,
      });
    }
  }

  Future<void> outline() async {
    final document = widget.document;
    await wikiSheet(
      context,
      context.tr('wiki.toc'),
      ListView.builder(
        itemCount: document.toc.length,
        itemBuilder: (c, index) {
          final item = document.toc[index],
              node = document.headings[item.anchor];
          if (node == null) return const SizedBox.shrink();
          return Padding(
            padding: EdgeInsetsDirectional.only(
              start: (item.level.clamp(1, 6) - 1) * 12.0,
            ),
            child: ListTile(
              selected: target == item.anchor,
              title: Text(document.label(node, c.tr('wiki.unavailable'))),
              onTap: () {
                c.pop();
                if (mounted) jump(item.anchor);
              },
            ),
          );
        },
      ),
      list: true,
    );
  }

  @override
  Widget build(BuildContext context) => slivers([
    if (widget.showToc && widget.document.toc.isNotEmpty)
      box(Run(context.tr('wiki.toc'), outline)),
    KeyedSubtree(
      key: body,
      child: WikiAstRenderer(
        key: ValueKey(seed),
        initialBlock: initialBlock,
        document: widget.document,
        anchors: anchors,
        follow: follow,
        onAnchor: wikiCode.hasMatch(images.code) ? jump : null,
        leaveMessage: widget.leaveMessage,
      ),
    ),
  ]);
}

class _Favorite extends StatelessWidget {
  const _Favorite(this.id);
  final String id;
  @override
  Widget build(BuildContext context) {
    final api = context.session.api;
    return Load(
      () => api.listFavoriteItems(
        kind: ListFavoriteItemsKind.wiki,
        targetIds: id,
      ),
      (result, refresh) {
        final saved = result.items
            .where(
              (i) =>
                  i.targetId == id &&
                  i.targetKind == FavoriteItemTargetKind.wiki,
            )
            .firstOrNull;
        final session = context.session;
        final scope = session.captureRead(context.school, id, 'favorite');
        bool current() =>
            context.mounted &&
            session.accepts(scope) &&
            !session.closing &&
            session.capabilities.contains('favorites');

        Future<void> setFolder([String? folder]) async {
          if (!current()) return;
          await api.setFavoriteTarget(
            idempotencyKey: nonce(),
            body: SetFavoriteInputBody(
              targetId: id,
              targetKind: SetFavoriteInputBodyTargetKind.wiki,
              folderId: folder,
            ),
          );
          if (current()) refresh();
        }

        if (saved == null) {
          return Run(
            context.tr('favorites.add'),
            session.closing ? null : setFolder,
          );
        }
        return Wrap(
          children: [
            Run(
              context.tr('favorites.move'),
              session.closing
                  ? null
                  : () async {
                      String? selected;
                      await wikiSheet(
                        context,
                        context.tr('favorites.move'),
                        Load(
                          () => folders(api),
                          (items, _) => ListView.builder(
                            itemCount: items.length,
                            itemBuilder: (c, i) {
                              final folder = items[i];
                              return ListTile(
                                selected: folder.id == saved.folderId,
                                leading: const ShIcon(ShIconName.folderOpen),
                                title: Text(
                                  folder.isDefault
                                      ? c.tr('favorites.default')
                                      : folder.name,
                                ),
                                onTap: () {
                                  selected = folder.id;
                                  c.pop();
                                },
                              );
                            },
                          ),
                        ),
                        list: true,
                      );
                      if (selected != null && selected != saved.folderId) {
                        await setFolder(selected);
                      }
                    },
            ),
            Run(
              context.tr('favorites.remove'),
              session.closing
                  ? null
                  : () async {
                      if (!current()) return;
                      await api.removeFavoriteTarget(
                        idempotencyKey: nonce(),
                        body: FavoriteTarget(
                          targetId: id,
                          targetKind: FavoriteTargetTargetKind.wiki,
                        ),
                      );
                      if (current()) refresh();
                    },
            ),
          ],
        );
      },
    );
  }
}
