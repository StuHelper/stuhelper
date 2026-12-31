import 'package:flutter/rendering.dart' show RenderSliverList;
import 'package:flutter/services.dart' show Clipboard, ClipboardData;

import '../../core/rust_core_ffi.dart';
import '../../core/ui.dart';
import '../../core/wiki_index.dart';
import 'revision_image.dart';

Uri? checkedExternal(String? raw) {
  if (raw == null ||
      RegExp(
        r'[\s\\<>\x00-\x1f\x7f-\x9f]|%0[ad]',
        caseSensitive: false,
      ).hasMatch(raw)) {
    return null;
  }
  final uri = Uri.tryParse(raw);
  if (uri == null || uri.userInfo.isNotEmpty) return null;
  if (uri.scheme == 'mailto' && !uri.hasAuthority && uri.path.isNotEmpty) {
    return uri;
  }
  return checkedWebUri(raw, allowHttp: true, allowFragment: true);
}

Future<void> _linkDialog(
  BuildContext c,
  Uri link, [
  String? leaveMessage,
]) async {
  final session = c.session, sensitive = c.session.mediaChanges;
  final internal = link.scheme == 'wiki';
  final navigator = Navigator.of(c, rootNavigator: true);
  final dialog = DialogRoute<void>(
    context: c,
    builder: (context) => AlertDialog(
      scrollable: true,
      title: Text(context.tr(internal ? 'wiki.anchor' : 'wiki.link')),
      content: SelectableText(
        link.toString(),
        textDirection: TextDirection.ltr,
      ),
      actions: [
        TextButton(
          onPressed: () => navigator.pop(),
          child: Text(context.tr('common.cancel')),
        ),
        if (!internal)
          Run(context.tr('community.open'), () async {
            final route = ModalRoute.of(context);
            if (route == null || !route.isCurrent || !c.mounted) return;
            if (leaveMessage != null && !await confirm(context, leaveMessage)) {
              return;
            }
            if (!route.isCurrent || !c.mounted) return;
            await session.browser.open(link);
            if (route.isCurrent) navigator.pop();
          }),
        Run(context.tr('openPlatform.common.copy'), () async {
          final route = ModalRoute.of(context);
          if (route == null || !route.isCurrent) return;
          await Clipboard.setData(ClipboardData(text: link.toString()));
          if (route.isCurrent) navigator.pop();
        }),
      ],
    ),
  );
  void close() {
    if (dialog.isActive) navigator.removeRoute(dialog);
  }

  sensitive.addListener(close);
  try {
    await navigator.push(dialog);
  } finally {
    sensitive.removeListener(close);
  }
}

class WikiDocument extends WikiContent {
  WikiDocument(this.page, [WikiStructureIndex? structure])
    : super(
        index: structure ?? indexWikiDart(wikiMetadata(page.nodes)),
        nodes: page.nodes,
        toc: page.toc,
        resolvedLinks: page.resolvedLinks,
        images: WikiImages.published(
          page.school,
          page.shortCode,
          page.revision.id,
          page.images,
        ),
      );
  final WikiPage page;
}

class WikiContent {
  WikiContent({
    required this.index,
    required this.nodes,
    required this.toc,
    required this.images,
    required List<WikiResolvedLink> resolvedLinks,
  }) : links = {for (final link in resolvedLinks) link.shortCode: link} {
    for (final node in nodes) {
      (children[node.parentIndex] ??= []).add(node);
    }
    for (final entry in index.headings) {
      headings[entry.anchor] = nodes[entry.nodeIndex];
      headingBlocks[entry.nodeIndex] = entry.blockIndex;
    }
  }
  final WikiStructureIndex index;
  final List<WikiNode> nodes;
  final List<WikiHeading> toc;
  final WikiImages images;
  final headingBlocks = <int, int>{};
  final children = <int, List<WikiNode>>{};
  final headings = <String, WikiNode>{};
  final Map<String, WikiResolvedLink> links;
  List<WikiNode> nested(WikiNode node) => children[node.index] ?? const [];
  WikiResolvedLink? resolve(WikiNode node) {
    final link = links[node.shortCode];
    return link != null &&
            link.available &&
            shortCodePattern.hasMatch(link.shortCode)
        ? link
        : null;
  }

  // Derive the outline from the same redacted labels as the rendered headings.
  String label(WikiNode n, String unavailable) {
    if (n.type == WikiNodeType.wikiLink) {
      final link = resolve(n);
      if (link == null) return unavailable;
      if (nested(n).isEmpty) return link.title ?? link.shortCode;
    }
    if (n.type == WikiNodeType.link && checkedExternal(n.href) == null) {
      return '';
    }
    if (n.type == WikiNodeType.lineBreak) return ' ';
    return n.text ??
        n.alt ??
        nested(n).map((c) => label(c, unavailable)).join();
  }
}

class WikiAstRenderer extends StatelessWidget {
  const WikiAstRenderer({
    super.key,
    required this.document,
    required this.anchors,
    required this.follow,
    this.onAnchor,
    this.leaveMessage,
    this.initialBlock,
  });
  final WikiContent document;
  final ValueChanged<String>? onAnchor;
  final String? leaveMessage;
  final int? initialBlock;
  final Map<String, GlobalKey> anchors;
  final void Function(String, String) follow;

  @override
  Widget build(BuildContext context) {
    final c = context, theme = Theme.of(c), colors = theme.colorScheme;
    final styles = theme.textTheme;
    final nested = document.nested;
    // Retained readers must drop private image bytes while offstage.
    final showImages = TickerMode.valuesOf(context).enabled;

    InlineSpan inline(WikiNode n) {
      final children = nested(n);
      TextSpan group(TextStyle style) =>
          TextSpan(style: style, children: children.map(inline).toList());
      WidgetSpan link(String fallback, VoidCallback tap) => WidgetSpan(
        alignment: PlaceholderAlignment.baseline,
        baseline: TextBaseline.alphabetic,
        child: InkWell(
          onTap: tap,
          child: Text.rich(
            TextSpan(
              style: TextStyle(
                color: colors.primary,
                decoration: TextDecoration.underline,
              ),
              text: children.isEmpty ? fallback : null,
              children: children.map(inline).toList(),
            ),
          ),
        ),
      );
      switch (n.type) {
        case WikiNodeType.image:
          if (!showImages) return const TextSpan();
          final image = document.images.render(n, c.session.http.locale);
          if (image == null) return TextSpan(text: n.alt ?? '');
          return WidgetSpan(child: image);
        case WikiNodeType.link:
          final url = checkedExternal(n.href);
          if (url == null) {
            return const TextSpan();
          }
          return link(
            n.text ?? url.toString(),
            () => _linkDialog(c, url, leaveMessage),
          );
        case WikiNodeType.wikiLink:
          final target = document.resolve(n);
          if (target == null) return TextSpan(text: c.tr('wiki.unavailable'));
          return link(
            target.title ?? target.shortCode,
            () => follow(target.shortCode, n.fragment ?? ''),
          );
        case WikiNodeType.task:
          return TextSpan(text: n.checked == true ? '☑ ' : '☐ ');
        case WikiNodeType.lineBreak:
          return const TextSpan(text: '\n');
        case WikiNodeType.strong:
          return group(const TextStyle(fontWeight: FontWeight.bold));
        case WikiNodeType.emphasis:
          return group(const TextStyle(fontStyle: FontStyle.italic));
        case WikiNodeType.strikethrough:
          return group(const TextStyle(decoration: TextDecoration.lineThrough));
        case WikiNodeType.code:
          return TextSpan(
            text: n.text,
            style: TextStyle(
              fontFamily: 'monospace',
              backgroundColor: colors.surfaceContainerHighest,
            ),
          );
        case WikiNodeType.text:
          return TextSpan(text: n.text);
        default:
          return const TextSpan();
      }
    }

    Widget rich(WikiNode n, {TextStyle? style, TextAlign? align, Key? key}) =>
        Text.rich(
          TextSpan(children: nested(n).map(inline).toList()),
          key: key,
          style: style ?? styles.bodyLarge?.copyWith(height: 1.65),
          textAlign: align,
        );
    Widget table(WikiNode n) {
      final rows = nested(n).where(
        (r) =>
            r.type == WikiNodeType.tableHeader ||
            r.type == WikiNodeType.tableRow,
      );
      final columns = rows.fold(
        0,
        (count, r) => count > nested(r).length ? count : nested(r).length,
      );
      // Padding incomplete rows must not amplify a malformed sparse table
      // beyond the server's node budget.
      if (columns == 0 ||
          columns * rows.length > 20000 ||
          rows.any(
            (r) => nested(r).any((cell) => cell.type != WikiNodeType.tableCell),
          )) {
        return const SizedBox.shrink();
      }
      Widget grid(Iterable<WikiNode> subset) => Table(
        border: TableBorder.all(color: colors.outlineVariant),
        defaultColumnWidth: const FixedColumnWidth(160),
        children: [
          for (final row in subset)
            TableRow(
              decoration: row.type == WikiNodeType.tableHeader
                  ? BoxDecoration(color: colors.surfaceContainerHighest)
                  : null,
              children: [
                for (final cell in nested(row))
                  Padding(
                    padding: const EdgeInsets.all(10),
                    child: rich(
                      cell,
                      style: row.type == WikiNodeType.tableHeader
                          ? styles.titleSmall
                          : styles.bodyMedium,
                      align: switch (cell.align?.toLowerCase()) {
                        'left' => TextAlign.left,
                        'right' => TextAlign.right,
                        'center' => TextAlign.center,
                        _ => TextAlign.start,
                      },
                    ),
                  ),
                for (var i = nested(row).length; i < columns; i++)
                  const SizedBox.shrink(),
              ],
            ),
        ],
      );
      return Column(
        children: [
          if (columns * 160 > MediaQuery.sizeOf(c).width - 48)
            const ShIcon(ShIconName.arrowLeftRight, size: 16),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: grid(rows),
          ),
        ],
      );
    }

    Widget block(WikiNode n) {
      final children = nested(n);
      switch (n.type) {
        case WikiNodeType.document:
        case WikiNodeType.listItem:
          return StackList(children.map(block).toList());
        case WikiNodeType.heading:
          final level = (n.level ?? 1).clamp(1, 6);
          final style = [
            styles.headlineMedium,
            styles.headlineSmall,
            styles.titleLarge,
            styles.titleMedium,
            styles.titleSmall,
            styles.labelLarge,
          ][level - 1];
          final heading = rich(
            n,
            style: style?.copyWith(
              fontSize: const [24.0, 20.0, 18.0, 16.0, 15.0, 14.0][level - 1],
              fontWeight: level <= 3 ? FontWeight.w600 : FontWeight.w500,
            ),
            key: document.headings[n.anchor] == n
                ? anchors.putIfAbsent(n.anchor!, GlobalKey.new)
                : null,
          );
          final anchor = n.anchor;
          if (anchor == null ||
              document.headings[anchor] != n ||
              onAnchor == null) {
            return heading;
          }
          return Row(
            children: [
              Expanded(child: heading),
              IconButton(
                tooltip: c.tr('wiki.anchor'),
                icon: const ShIcon(ShIconName.link2),
                onPressed: () {
                  onAnchor!(anchor);
                  if (wikiCode.hasMatch(document.images.code)) {
                    _linkDialog(
                      c,
                      Uri(
                        scheme: 'wiki',
                        host: document.images.code,
                        fragment: anchor,
                      ),
                    );
                  }
                },
              ),
            ],
          );
        case WikiNodeType.paragraph:
          return rich(n);
        case WikiNodeType.list:
          final items = children.where((i) => i.type == WikiNodeType.listItem);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (number, item) in items.indexed)
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Padding(
                      padding: const EdgeInsetsDirectional.only(end: 8),
                      child: Text(
                        n.ordered == true ? '${(n.start ?? 1) + number}.' : '•',
                        style: styles.titleMedium,
                      ),
                    ),
                    Expanded(child: block(item)),
                  ],
                ),
            ],
          );
        case WikiNodeType.blockquote:
          return Container(
            decoration: BoxDecoration(
              border: BorderDirectional(
                start: BorderSide(color: colors.primary, width: 3),
              ),
            ),
            padding: const EdgeInsetsDirectional.only(start: 12),
            child: StackList(children.map(block).toList()),
          );
        case WikiNodeType.codeBlock:
          return Container(
            color: colors.surfaceContainerHighest,
            padding: const EdgeInsets.all(12),
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: SelectableText(
                [
                  if (n.language?.isNotEmpty == true) n.language!,
                  n.text ?? '',
                ].join('\n'),
                textDirection: TextDirection.ltr,
                style: const TextStyle(fontFamily: 'monospace'),
              ),
            ),
          );
        case WikiNodeType.rule:
          return const Divider();
        case WikiNodeType.table:
          return table(n);
        default:
          return Text.rich(inline(n));
      }
    }

    final blocks = document.index.blocks;
    final list = SliverList.builder(
      itemCount: blocks.length,
      addAutomaticKeepAlives: false,
      itemBuilder: (_, index) => Padding(
        padding: const EdgeInsets.only(bottom: ShSharedTokens.spaceItem),
        child: block(document.nodes[blocks[index].rootNodeIndex]),
      ),
    );
    final start = initialBlock;
    return start == null ? list : _AnchoredList(start, delegate: list.delegate);
  }
}

// Seed the normal variable-height sliver at the requested block. A large
// jumpTo on a plain SliverList would build every intervening block (including
// its images) just to discover its height. Flutter lays out both ways from
// this seed, correcting the estimated prefix as earlier blocks are measured.
class _AnchoredList extends SliverList {
  const _AnchoredList(this.start, {required super.delegate});
  final int start;
  @override
  RenderSliverList createRenderObject(BuildContext context) =>
      _AnchoredRenderList(
        start,
        childManager: context as SliverMultiBoxAdaptorElement,
      );
}

class _AnchoredRenderList extends RenderSliverList {
  _AnchoredRenderList(this.start, {required super.childManager});
  int? start;

  @override
  bool addInitialChild({int index = 0, double layoutOffset = 0}) {
    final target = start;
    start = null;
    if (target == null) {
      return super.addInitialChild(index: index, layoutOffset: layoutOffset);
    }
    return super.addInitialChild(
      index: target,
      layoutOffset: constraints.scrollOffset,
    );
  }
}
