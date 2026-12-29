part of 'wiki.dart';

Widget wikiHistory(BuildContext c) {
  final school = c.school, code = c.param('code'), selected = c.param('id');
  if (!wikiSchool.hasMatch(school) ||
      !wikiCode.hasMatch(code) ||
      selected.isNotEmpty && !wikiId.hasMatch(selected)) {
    return box(Text(c.tr('wiki.unavailable')));
  }
  return _wikiContent(
    (op) => c.session.api.listSchoolWikiHistory(
      school: school,
      shortCode: code,
      cancelToken: op.cancelToken,
    ),
    (page, _) => _History(school, code, selected, page),
    key: ValueKey((school, code, selected)),
  );
}

class _History extends StatefulWidget {
  const _History(this.school, this.code, this.selected, this.page);
  final String school, code, selected;
  final WikiHistory page;
  @override
  State<_History> createState() => _HistoryState();
}

class _HistoryState extends State<_History> {
  late final session = context.session;
  late final scope = session.captureRead(widget.school, widget.code, 'history');
  late final rows = widget.page.items.toList();
  late String? next = widget.page.nextCursor;
  late String selected = widget.selected;
  String from = '', to = '';
  PreviewCancellation? more;
  Object? failure;
  final top = GlobalKey();

  @override
  void dispose() {
    more?.cancel();
    super.dispose();
  }

  Future<void> append() async {
    if (more != null || !session.accepts(scope)) return;
    final op = PreviewCancellation();
    setState(() {
      more = op;
      failure = null;
    });
    try {
      final page = await session.api.listSchoolWikiHistory(
        school: widget.school,
        shortCode: widget.code,
        cursor: next,
        cancelToken: op.cancelToken,
      );
      if (!mounted || !session.accepts(scope)) return;
      final ids = rows.map((v) => v.id).toSet();
      rows.addAll(page.items.where((v) => ids.add(v.id)));
      next = next == page.nextCursor ? null : page.nextCursor;
    } catch (e) {
      if (mounted && session.accepts(scope)) failure = e;
    } finally {
      if (mounted) setState(() => more = null);
    }
  }

  void open(String id) {
    setState(() {
      selected = id;
      from = to = '';
    });
    final target = top.currentContext;
    if (target != null) unawaited(Scrollable.ensureVisible(target));
  }

  Widget revision(String id) => _wikiContent(
    (operation) async {
      final item = await session.api.getSchoolWikiRevision(
        extra: NoStoreReceipt().extra,
        school: widget.school,
        shortCode: widget.code,
        revisionId: id,
        cancelToken: operation.cancelToken,
      );
      if (item.id != id) throw const FormatException();
      final index = await session.scopedRead(
        scope,
        () => indexWiki(wikiMetadata(item.nodes)),
        () => operation.active,
      );
      return (
        item,
        WikiContent(
          nodes: item.nodes,
          toc: item.toc,
          index: index,
          resolvedLinks: item.resolvedLinks,
          images: WikiImages.published(
            widget.school,
            widget.code,
            id,
            item.images,
          ),
        ),
      );
    },
    (value, _) => slivers([
      box(
        Tile(
          value.$1.title,
          caption: [
            context.tr('wiki.version', {'version': value.$1.versionNo}),
            value.$1.summary,
          ].join(' · '),
          menu: IconButton(
            tooltip: context.tr('common.close'),
            onPressed: () => open(''),
            icon: const ShIcon(ShIconName.x),
          ),
        ),
      ),
      WikiViewport(value.$2),
    ]),
    key: ValueKey(id),
  );

  Widget comparison(String before, String after) => _wikiContent(
    (operation) async {
      final result = await session.api.getSchoolWikiDiff(
        extra: NoStoreReceipt().extra,
        school: widget.school,
        shortCode: widget.code,
        from: before,
        to: after,
        cancelToken: operation.cancelToken,
      );
      if (result.from.id != before || result.to.id != after) {
        throw const FormatException();
      }
      return result;
    },
    (result, _) => slivers([
      box(
        Tile(
          '${result.from.title} → ${result.to.title}',
          caption: result.addedLines != null && result.removedLines != null
              ? '\u2066+${result.addedLines} −${result.removedLines}\u2069'
              : '',
          menu: IconButton(
            tooltip: context.tr('common.close'),
            onPressed: () => open(''),
            icon: const ShIcon(ShIconName.x),
          ),
        ),
      ),
      WikiChanges(result.from.markdown, result.to.markdown),
    ]),
    key: ValueKey((before, after)),
  );

  @override
  Widget build(BuildContext context) {
    final c = context;
    Widget selector(
      String label,
      String current,
      ValueChanged<String> select,
    ) => Choice(
      label == 'wiki.from' ? c.tr('wiki.from') : c.tr('wiki.to'),
      current,
      {
        '': '—',
        for (final r in rows)
          if (wikiId.hasMatch(r.id))
            r.id: c.tr('wiki.version', {'version': r.versionNo}),
      },
      (v) => setState(() {
        selected = '';
        select(v);
      }),
      key: ValueKey(label),
    );
    return slivers([
      box(
        StackList([
          Align(
            key: top,
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              icon: const ShIcon(ShIconName.fileText),
              label: Text(c.tr('wiki.title')),
              onPressed: () => c.visit('wikiPage', {
                'school': widget.school,
                'code': widget.code,
              }),
            ),
          ),
          if (rows.length > 1) ...[
            selector('wiki.from', from, (value) => from = value),
            selector('wiki.to', to, (value) => to = value),
          ],
        ]),
      ),
      if (selected.isNotEmpty)
        revision(selected)
      else if (from.isNotEmpty && to.isNotEmpty && from != to)
        comparison(from, to),
      if (rows.isEmpty) box(ShEmptyState(c.tr('common.empty'))),
      SliverList.builder(
        itemCount: rows.length,
        itemBuilder: (c, i) {
          final row = rows[i];
          if (!wikiId.hasMatch(row.id)) return Text(c.tr('wiki.unavailable'));
          return versionTile(c, row, () => open(row.id));
        },
      ),
      if (failure != null)
        box(ShErrorCard(failure!, append))
      else if (more != null)
        box(const LinearProgressIndicator())
      else if (next?.isNotEmpty == true)
        box(
          TextButton(onPressed: append, child: Text(c.tr('common.loadMore'))),
        ),
    ]);
  }
}

// The server owns the version pair and change counts. Show the two original
// texts in order, lining up equal margins and folding long unchanged runs.
// No edit script is applied to the user's source.
class WikiChanges extends StatefulWidget {
  const WikiChanges(this.before, this.after, {super.key});
  final String before, after;
  @override
  State<WikiChanges> createState() => _ChangesState();
}

class _ChangesState extends State<WikiChanges> {
  final expanded = <int>{};
  final rows = <({WikiPair? pair, int skip, int start})>[];
  late List<WikiPair> aligned;
  @override
  void initState() {
    super.initState();
    project();
  }

  @override
  void didUpdateWidget(WikiChanges old) {
    super.didUpdateWidget(old);
    if (old.before == widget.before && old.after == widget.after) return;
    debounce?.cancel();
    if (old.before != widget.before) {
      expanded.clear();
      project();
    } else {
      debounce = Timer(
        const Duration(milliseconds: 450),
        () => setState(project),
      );
    }
  }

  Timer? debounce;

  @override
  void dispose() {
    debounce?.cancel();
    super.dispose();
  }

  void project() {
    aligned = alignWikiText(
      widget.before.split('\n'),
      widget.after.split('\n'),
    ).toList();
    showContext();
  }

  void showContext() {
    rows.clear();
    var i = 0;
    while (i < aligned.length) {
      final start = i;
      while (i < aligned.length && aligned[i].left == aligned[i].right) {
        i++;
      }
      if (start == i) {
        rows.add((pair: aligned[i++], skip: 0, start: start));
        continue;
      }
      for (var j = start; j < i; j++) {
        if (i - start > 8 && j == start + 3 && !expanded.contains(start)) {
          rows.add((pair: null, skip: i - start - 6, start: start));
          j = i - 4;
          continue;
        }
        rows.add((pair: aligned[j], skip: 0, start: start));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    Widget line(List<WikiPart> parts, String marker, Color color, Color ink) =>
        Container(
          color: color,
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(marker, style: const TextStyle(fontFamily: 'monospace')),
              Expanded(
                child: SelectableText.rich(
                  TextSpan(
                    children: [
                      for (final part in parts)
                        TextSpan(
                          text: part.text,
                          style: part.changed
                              ? TextStyle(
                                  fontWeight: FontWeight.bold,
                                  backgroundColor: ink.withValues(alpha: 0.14),
                                )
                              : null,
                        ),
                    ],
                  ),
                  style: TextStyle(fontFamily: 'monospace', color: ink),
                ),
              ),
            ],
          ),
        );
    return ProtectedContentScope.sliver(
      child: SliverList.builder(
        itemCount: rows.length,
        addAutomaticKeepAlives: false,
        itemBuilder: (c, index) {
          final row = rows[index];
          if (row.skip > 0) {
            return TextButton(
              onPressed: () => setState(() {
                expanded.add(row.start);
                showContext();
              }),
              child: Text(c.tr('wiki.unchanged', {'count': row.skip})),
            );
          }
          final pair = row.pair!;
          final parts = wikiInlineChanges(pair.left, pair.right);
          final colors = theme.colorScheme;
          if (pair.left == pair.right) {
            return line(parts.left, '  ', colors.surface, colors.onSurface);
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (pair.left != null)
                line(
                  parts.left,
                  '− ',
                  colors.errorContainer,
                  colors.onErrorContainer,
                ),
              if (pair.right != null)
                line(
                  parts.right,
                  '+ ',
                  colors.primaryContainer,
                  colors.onPrimaryContainer,
                ),
            ],
          );
        },
      ),
    );
  }
}
