import 'dart:async';

import 'package:flutter/rendering.dart' show RenderSliver, ScrollDirection;

import '../../core/ui.dart';
import '../moderation/report.dart';
import 'ast_renderer.dart';

class WikiReader extends StatefulWidget {
  const WikiReader(this.document, this.anchor, {super.key});
  final WikiDocument document;
  final String anchor;
  @override
  State<WikiReader> createState() => _WikiReaderState();
}

class _WikiReaderState extends State<WikiReader> {
  WikiPage get page => widget.document.page;
  late final session = context.session;
  late final api = session.api;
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
  void didUpdateWidget(WikiReader oldWidget) {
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
      page.school,
      page.shortCode,
      page.revision.id,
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

  void follow(String code, [String anchor = '']) {
    if (code == page.shortCode && anchor.isNotEmpty) {
      jump(anchor);
    } else {
      context.visit('wikiPage', {
        'school': page.school,
        'code': code,
        if (anchor.isNotEmpty) 'anchor': anchor,
      });
    }
  }

  Future<void> outline() async {
    final generation = session.sensitive.value;
    await panel(
      context,
      context.tr('wiki.toc'),
      ValueListenableBuilder(
        valueListenable: session.sensitive,
        builder: (c, value, _) => value != generation
            ? const SizedBox.shrink()
            : StackList([
                for (final item in page.toc)
                  if (widget.document.headings[item.anchor] case final node?)
                    Padding(
                      padding: EdgeInsetsDirectional.only(
                        start: (item.level.clamp(1, 6) - 1) * 12.0,
                      ),
                      child: ListTile(
                        title: Text(
                          widget.document.label(node, c.tr('wiki.unavailable')),
                        ),
                        onTap: () {
                          c.pop();
                          jump(item.anchor);
                        },
                      ),
                    ),
              ]),
      ),
    );
  }

  Future<void> reportIssue() async {
    final generation = session.sensitive.value;
    ViolationCategory? category;
    var reason = '';
    String? key;
    await panel(
      context,
      context.tr('wiki.report'),
      ValueListenableBuilder(
        valueListenable: session.sensitive,
        builder: (c, value, _) => value != generation
            ? const SizedBox.shrink()
            : StatefulBuilder(
                builder: (c, set) => StackList([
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
                            if (!mounted ||
                                generation != session.sensitive.value) {
                              return;
                            }
                            final request = key ??= nonce();
                            try {
                              await api.createSchoolWikiReport(
                                school: page.school,
                                shortCode: page.shortCode,
                                idempotencyKey: request,
                                body: ReportInputBody(
                                  category: category!.value,
                                  reason: reason,
                                  revisionId: page.revision.id,
                                ),
                              );
                            } catch (e) {
                              final status = statusOf(e);
                              if (status != null &&
                                  status >= 400 &&
                                  status < 500) {
                                key = null;
                              }
                              rethrow;
                            }
                            if (c.mounted &&
                                generation == session.sensitive.value) {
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
      ),
    );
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
    (r, _) => Tile(
      c.tr('wiki.version', {'version': r.versionNo}),
      caption: [
        if (r.summary.isNotEmpty) r.summary,
        if (r.addedLines != null && r.removedLines != null)
          '\u2066+${r.addedLines} −${r.removedLines}\u2069',
        r.author?.displayName.isNotEmpty == true
            ? r.author!.displayName
            : c.tr('academic.author.anonymous'),
        c.date(r.publishedAt),
      ].join(' · '),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final c = context, names = page.section.names, theme = Theme.of(c);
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
          Text(page.revision.title, style: theme.textTheme.headlineMedium),
          Text(
            [
              names[session.http.locale] ?? names['zh-CN'] ?? page.section.slug,
              c.tr('wiki.version', {'version': page.revision.versionNo}),
              c.date(page.revision.publishedAt),
            ].join(' · '),
            style: theme.textTheme.bodySmall,
          ),
          Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (page.toc.isNotEmpty)
                Run(c.tr('wiki.toc'), outline, filled: true),
              _Favorite(page.id),
              Run(c.tr('wiki.report'), reportIssue),
            ],
          ),
          ListTile(
            title: Text(c.tr('wiki.history')),
            trailing: Icon(showHistory ? Icons.expand_less : Icons.expand_more),
            onTap: () => setState(() => showHistory = !showHistory),
          ),
        ]),
      ),
      if (showHistory) history(c),
      KeyedSubtree(
        key: body,
        child: WikiAstRenderer(
          key: ValueKey(seed),
          initialBlock: initialBlock,
          document: widget.document,
          anchors: anchors,
          follow: follow,
        ),
      ),
      box(
        StackList([
          const Divider(),
          Text(c.tr('wiki.backlinks'), style: theme.textTheme.titleLarge),
        ]),
      ),
      Pages<WikiEntry>((cursor) async {
        final result = await api.listSchoolWikiBacklinks(
          school: page.school,
          shortCode: page.shortCode,
          cursor: cursor,
        );
        return (items: result.items, next: result.nextCursor);
      }, (entry, _) => Tile(entry.title, onTap: () => follow(entry.shortCode))),
    ]);
  }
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
        final saved = result.items.any(
          (i) =>
              i.targetId == id && i.targetKind == FavoriteItemTargetKind.wiki,
        );
        return Run(
          context.tr(saved ? 'favorites.remove' : 'favorites.add'),
          () async {
            if (saved) {
              await api.removeFavoriteTarget(
                idempotencyKey: nonce(),
                body: FavoriteTarget(
                  targetId: id,
                  targetKind: FavoriteTargetTargetKind.wiki,
                ),
              );
            } else {
              await api.setFavoriteTarget(
                idempotencyKey: nonce(),
                body: SetFavoriteInputBody(
                  targetId: id,
                  targetKind: SetFavoriteInputBodyTargetKind.wiki,
                ),
              );
            }
            refresh();
          },
        );
      },
    );
  }
}
