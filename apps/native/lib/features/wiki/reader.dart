import 'dart:async';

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
  late final anchors = {
    for (final name in widget.document.headings.keys) name: GlobalKey(),
  };

  @override
  void initState() {
    super.initState();
    if (widget.anchor.isNotEmpty) jump(widget.anchor);
  }

  void jump(String name) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final current = anchors[name]?.currentContext;
      if (current != null) {
        unawaited(
          Scrollable.ensureVisible(
            current,
            duration: const Duration(milliseconds: 240),
          ),
        );
      }
    });
  }

  void follow(String code, [String anchor = '']) {
    if (code == page.shortCode && anchor.isNotEmpty) {
      jump(anchor);
      // A text link may not itself schedule a frame.
      WidgetsBinding.instance.scheduleFrame();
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
          '+${r.addedLines} −${r.removedLines}',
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
      box(
        StackList([
          WikiAstRenderer(
            document: widget.document,
            anchors: anchors,
            follow: follow,
          ),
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
