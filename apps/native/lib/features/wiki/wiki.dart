import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../../core/wiki_index.dart';
import '../moderation/rules.dart' show allows;
import 'ast_renderer.dart';
import 'comparison.dart';
import 'reader.dart';
import 'revision_image.dart';

part 'editor.dart';
part 'markdown.dart';
part 'history.dart';
part 'workspace.dart';

typedef DirectoryRow = ({WikiEntry page, int depth});

List<DirectoryRow> directory(List<WikiEntry> pages) {
  final groups = <String?, List<WikiEntry>>{};
  final ids = pages.map((p) => p.id).toSet();
  final visited = <String>{};
  for (final p in pages) {
    (groups[ids.contains(p.parentId) ? p.parentId : null] ??= []).add(p);
  }
  final result = <DirectoryRow>[];
  void walk(String? id, int depth) {
    final group = groups[id];
    if (group == null || depth >= 6) return;
    group.sort((a, b) {
      final order = a.sortOrder.compareTo(b.sortOrder);
      return order == 0 ? a.id.compareTo(b.id) : order;
    });
    for (final p in group) {
      if (!visited.add(p.id)) continue;
      result.add((page: p, depth: depth));
      walk(p.id, depth + 1);
    }
  }

  walk(null, 0);
  return result;
}

Widget wiki(BuildContext c) {
  final school = c.school, api = c.session.api;
  if (!wikiSchool.hasMatch(school)) return box(Text(c.tr('wiki.unavailable')));
  return _wikiContent(
    (request) async {
      try {
        final (schools, tree) = await (
          api.listSchools(),
          api.getSchoolWikiTree(
            school: school,
            cancelToken: request.cancelToken,
          ),
        ).wait;
        return (schools ?? const <SchoolSummary>[], tree);
      } on ParallelWaitError<Object, (AsyncError?, AsyncError?)> catch (e) {
        // A 403 can invalidate its sibling request before recheck finishes.
        // Prefer the original denial with its eligibility headers.
        final (schools, tree) = e.errors;
        final failure = statusOf(schools?.error) == 403
            ? schools!
            : tree ?? schools!;
        Error.throwWithStackTrace(failure.error, failure.stackTrace);
      }
    },
    (data, _) => _Directory(school, data.$1, data.$2),
    key: ValueKey(school),
    retainOnLocaleChange: true,
  );
}

Widget wikiPage(BuildContext c) {
  final school = c.school, code = c.param('code'), anchor = c.param('anchor');
  if (!wikiSchool.hasMatch(school) || !wikiCode.hasMatch(code)) {
    return box(Text(c.tr('wiki.unavailable')));
  }
  final session = c.session;
  return _wikiContent(
    (operation) async {
      final request = session.captureRead(school, code, 'current');
      final page = await session.api.getSchoolWikiPage(
        school: school,
        shortCode: code,
        cancelToken: operation.cancelToken,
      );
      if (page.school != school || page.shortCode != code) {
        throw const FormatException();
      }
      if (!operation.active || !session.accepts(request)) {
        throw StateError('Expired Wiki page');
      }
      final scope = session.captureRead(school, code, page.revision.id);
      final index = await session.scopedRead(
        scope,
        () => indexWiki(wikiMetadata(page.nodes)),
        () => operation.active,
      );
      return WikiDocument(page, index);
    },
    (doc, reload) => WikiReader(
      doc,
      anchor,
      reload: reload,
      key: ValueKey(doc.page.revision.id),
    ),
    key: ValueKey((school, code)),
    retainOnLocaleChange: true,
    retainWhenCovered: true,
  );
}

Widget _wikiContent<T>(
  Future<T> Function(PreviewCancellation) load,
  Widget Function(T, VoidCallback) display, {
  Key? key,
  bool retainOnLocaleChange = false,
  bool retainWhenCovered = false,
}) => ScopedRouteContent.load(
  load,
  display,
  key: key,
  pausedMessage: 'wiki.paused',
  retainOnLocaleChange: retainOnLocaleChange,
  retainWhenCovered: retainWhenCovered,
);

class _Directory extends StatefulWidget {
  const _Directory(this.school, this.schools, this.tree);
  final String school;
  final List<SchoolSummary> schools;
  SchoolSummary? get current =>
      schools.where((s) => s.slug == school).firstOrNull;
  final WikiTree tree;
  @override
  State<_Directory> createState() => _DirectoryState();
}

class _DirectoryState extends State<_Directory> {
  String section = '', campus = '', query = '';
  final field = TextEditingController();
  Timer? debounce;
  String get school => widget.school;
  late final api = context.session.api;
  void search(String input) {
    debounce?.cancel();
    if (mounted && query != input.trim()) setState(() => query = input.trim());
  }

  @override
  void dispose() {
    debounce?.cancel();
    field.dispose();
    super.dispose();
  }

  Widget entries(WikiTree tree, Map<String, String> labels) {
    final rows = directory(tree.pages);
    if (rows.isEmpty) return box(ShEmptyState(context.tr('common.empty')));
    return SliverList.builder(
      itemCount: rows.length,
      itemBuilder: (context, index) {
        final row = rows[index];
        final label = labels[row.page.sectionId];
        return Padding(
          padding: EdgeInsetsDirectional.only(start: row.depth * 16.0),
          child: ListTile(
            leading: const ShIcon(ShIconName.fileText),
            title: Text(row.page.title),
            subtitle: label == null ? null : Text(label),
            onTap: () => visit(row.page.shortCode),
          ),
        );
      },
    );
  }

  void visit(String code) =>
      context.visit('wikiPage', {'school': school, 'code': code});
  @override
  Widget build(BuildContext context) {
    final c = context, current = widget.current;
    final labels = {
      for (final s in widget.tree.sections)
        s.id: [
          if (s.navGroup.isNotEmpty) s.navGroup,
          s.names[c.session.http.locale] ?? s.names['zh-CN'] ?? s.slug,
        ].join(' · '),
    };
    final sectionId = section.isEmpty ? null : section;
    final campusSlug = campus.isEmpty ? null : campus;
    final q = query;
    return slivers([
      box(
        StackList([
          if (current != null && widget.schools.length > 1)
            Choice(
              c.tr('catalog.school'),
              school,
              {for (final s in widget.schools) s.slug: s.name},
              (next) {
                if (next != school) c.visit('wiki', {'school': next});
              },
            )
          else
            Text(
              current?.name ?? school,
              style: Theme.of(c).textTheme.headlineSmall,
            ),
          Wrap(
            children: [
              TextButton.icon(
                onPressed: () => c.visit('wikiWorkspace', {'school': school}),
                icon: const ShIcon(ShIconName.penLine),
                label: Text(c.tr('wiki.mine')),
              ),
              TextButton(
                onPressed: () => c.visit('wikiWorkspace', {
                  'school': school,
                  'tab': 'reports',
                }),
                child: Text(c.tr('wiki.reports')),
              ),
              if (!c.session.closing && labels.isNotEmpty)
                Load(
                  () => api.getMyWikiWorkspace(
                    extra: NoStoreReceipt().extra,
                    school: school,
                  ),
                  (work, _) => _newButton(c, school, work),
                ),
            ],
          ),
          TextFormField(
            controller: field,
            decoration: InputDecoration(
              floatingLabelBehavior: FloatingLabelBehavior.auto,
              labelText: c.tr('wiki.search'),
              counterText: '',
              suffixIcon: query.isEmpty
                  ? null
                  : IconButton(
                      icon: const ShIcon(ShIconName.x),
                      tooltip: c.tr('common.clearSearch'),
                      onPressed: () {
                        field.clear();
                        search('');
                      },
                    ),
            ),
            maxLength: 150,
            textInputAction: TextInputAction.search,
            onChanged: (v) {
              debounce?.cancel();
              debounce = Timer(
                const Duration(milliseconds: 300),
                () => search(v),
              );
            },
            onFieldSubmitted: search,
          ),
          FilledButton(
            onPressed: () => search(field.text),
            child: Text(c.tr('common.search')),
          ),
          if (labels.isNotEmpty)
            Choice(c.tr('wiki.section'), section, {
              '': c.tr('common.all'),
              for (final s in widget.tree.sections)
                s.id: '${labels[s.id]} (${s.pageCount})',
            }, (v) => setState(() => section = v)),
          if (current != null && current.campuses.isNotEmpty)
            Choice(c.tr('catalog.campus'), campus, {
              '': c.tr('catalog.allCampuses'),
              for (final campus in current.campuses) campus.slug: campus.name,
            }, (v) => setState(() => campus = v)),
        ]),
      ),
      if (q.isEmpty) ...[
        box(ShSectionHeader(c.tr('wiki.directory'))),
        if (sectionId == null && campusSlug == null)
          entries(widget.tree, labels)
        else
          Load.sliver(
            () => api.getSchoolWikiTree(
              school: school,
              sectionId: sectionId,
              campus: campusSlug,
            ),
            (tree, _) => entries(tree, labels),
            key: ValueKey((section, campus)),
          ),
        box(ShSectionHeader(c.tr('catalog.byRecent'))),
        Pages<WikiEntry>(
          (cursor) async {
            final result = await api.listSchoolWikiRecent(
              school: school,
              sectionId: sectionId,
              campus: campusSlug,
              cursor: cursor,
            );
            return (items: result.items, next: result.nextCursor);
          },
          (p, _) => Tile(
            p.title,
            caption: [
              labels[p.sectionId],
              c.date(p.publishedAt),
            ].whereType<String>().join(' · '),
            onTap: () => visit(p.shortCode),
          ),
          key: ValueKey((section, campus, 'recent')),
        ),
      ] else ...[
        box(
          Text(c.tr('search.results'), style: Theme.of(c).textTheme.titleLarge),
        ),
        Pages<WikiSearchHit>(
          (cursor) async {
            final result = await api.searchSchoolWiki(
              school: school,
              sectionId: sectionId,
              campus: campusSlug,
              q: q,
              cursor: cursor,
            );
            return (items: result.items, next: result.nextCursor);
          },
          (p, _) => Tile(
            p.title,
            caption: p.sectionName,
            onTap: () => visit(p.shortCode),
          ),
          key: ValueKey((section, campus, q)),
        ),
      ],
    ]);
  }
}
