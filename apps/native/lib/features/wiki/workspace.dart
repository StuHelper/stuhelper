part of 'wiki.dart';

Widget _newButton(BuildContext c, String school, WikiWorkspace work) {
  if (c.session.closing || work.editMode == WikiWorkspaceEditMode.readOnly) {
    return const SizedBox.shrink();
  }
  return FilledButton.icon(
    icon: const ShIcon(ShIconName.plus),
    onPressed: () => c.visit('wikiEditor', {'school': school}),
    label: Text(c.tr('wiki.new')),
  );
}

String _decision(String action, [String? state]) => switch (action) {
  'approve' => 'wiki.approved',
  'reject' => 'resources.rejected',
  'superseded' => 'wiki.superseded',
  'hide' => 'wiki.hidden',
  'withdrawn' => 'wiki.withdrawn',
  '' when state != 'failed' => 'resources.pending',
  _ => 'wiki.closed',
};

Widget wikiWorkspace(BuildContext c) {
  final school = c.school, api = c.session.api;
  if (!wikiSchool.hasMatch(school)) return box(Text(c.tr('wiki.unavailable')));
  final reports = c.param('tab') == 'reports';
  Widget heading() => box(
    Wrap(
      spacing: ShSharedTokens.spaceItem,
      children: [
        for (final report in [false, true])
          ChoiceChip(
            label: Text(c.tr(report ? 'wiki.reports' : 'wiki.mine')),
            selected: reports == report,
            onSelected: (selected) {
              if (selected) {
                c.replace(
                  c.route('wikiWorkspace', {
                    'school': school,
                    if (report) 'tab': 'reports',
                  }),
                );
              }
            },
          ),
      ],
    ),
  );
  if (reports) {
    return _wikiContent(
      (op) => api.listMyWikiReports(
        extra: NoStoreReceipt().extra,
        school: school,
        cancelToken: op.cancelToken,
      ),
      (first, _) => slivers([
        heading(),
        Pages<WikiReport>(
          (cursor) async {
            final page = cursor == null
                ? first
                : await api.listMyWikiReports(
                    extra: NoStoreReceipt().extra,
                    school: school,
                    cursor: cursor,
                  );
            return (items: page.items, next: page.nextCursor);
          },
          (item, _) => Tile(
            item.title?.isNotEmpty == true
                ? item.title!
                : c.tr('wiki.unavailable'),
            caption: [
              item.ticketNo,
              c.tr(_decision(item.decisionAction, item.state)),
              c.date(item.createdAt),
            ].join(' · '),
            onTap:
                item.title?.isNotEmpty == true &&
                    wikiCode.hasMatch(item.shortCode ?? '')
                ? () => c.visit('wikiPage', {
                    'school': school,
                    'code': item.shortCode!,
                  })
                : null,
          ),
        ),
      ]),
      key: ValueKey((school, reports)),
    );
  }
  return _wikiContent(
    (op) => api.getMyWikiWorkspace(
      extra: NoStoreReceipt().extra,
      school: school,
      cancelToken: op.cancelToken,
    ),
    (work, reload) => slivers([
      heading(),
      box(
        Wrap(
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(c.tr('wiki.${work.editMode.value}')),
            IconButton(
              tooltip: c.tr('common.refresh'),
              icon: const ShIcon(ShIconName.refreshCw),
              onPressed: reload,
            ),
            if (!c.session.closing &&
                work.editMode != WikiWorkspaceEditMode.readOnly)
              Load(
                () => api.listSchoolWikiSections(school: school),
                (sections, _) => sections.items.isEmpty
                    ? const SizedBox.shrink()
                    : _newButton(c, school, work),
              ),
          ],
        ),
      ),
      if (work.items.isEmpty) box(ShEmptyState(c.tr('common.empty'))),
      SliverList.builder(
        itemCount: work.items.length,
        itemBuilder: (context, index) {
          final item = work.items[index], id = item.submissionId;
          final valid =
              wikiCode.hasMatch(item.shortCode) &&
              (id != null
                  ? wikiId.hasMatch(id)
                  : wikiId.hasMatch(item.draftId ?? ''));
          return Tile(
            item.title.trim().isNotEmpty
                ? item.title
                : context.tr('academic.editor.untitled'),
            caption: [
              item.shortCode,
              context.date(item.updatedAt),
              context.tr(
                item.draftId != null
                    ? 'wiki.draft'
                    : _decision(item.decisionAction),
              ),
            ].join(' · '),
            onTap: valid
                ? () => context.visit('wikiEditor', {
                    'school': school,
                    'code': item.shortCode,
                    'id': ?id,
                  })
                : null,
          );
        },
      ),
    ]),
    key: ValueKey((school, reports)),
  );
}

class _Proposal extends StatefulWidget {
  const _Proposal(this.school, this.code, this.id, this.withdraw, {super.key});
  final String school, code, id;
  final VoidCallback? withdraw;
  @override
  State<_Proposal> createState() => _ProposalState();
}

class _ProposalState extends State<_Proposal> {
  final request = PreviewCancellation();
  bool expanded = false;
  @override
  void dispose() {
    request.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final c = context;
    return Load.sliver(
      () async {
        final item = await c.session.api.getMyWikiSubmission(
          extra: NoStoreReceipt().extra,
          school: widget.school,
          id: widget.id,
          cancelToken: request.cancelToken,
        );
        if (item.id != widget.id || item.shortCode != widget.code) {
          throw const FormatException();
        }
        return item;
      },
      (item, _) {
        final images = item.imageIds ?? const <String>[];
        return slivers([
          box(
            Tile(
              [
                c.tr('quick.taskKind.wiki_submit'),
                item.ticketNo,
                c.tr(_decision(item.decisionAction, item.state)),
              ].join(' · '),
              caption: [
                item.title,
                item.summary,
                c.date(item.submittedAt),
              ].whereType<String>().join(' · '),
              menu: IconButton(
                tooltip: c.tr('quick.taskKind.wiki_submit'),
                icon: RotatedBox(
                  quarterTurns: expanded ? 2 : 0,
                  child: const ShIcon(ShIconName.chevronDown),
                ),
                onPressed: () => setState(() => expanded = !expanded),
              ),
              onTap: () => setState(() => expanded = !expanded),
              actions: [
                if (item.state == 'waiting')
                  TextButton(
                    onPressed: widget.withdraw,
                    child: Text(c.tr('resources.withdraw')),
                  ),
              ],
            ),
          ),
          if (expanded) ...[
            if (item.markdown != null)
              box(
                SelectableText(
                  item.markdown!,
                  style: const TextStyle(fontFamily: 'monospace'),
                ),
              ),
            SliverList.builder(
              itemCount: images.length,
              itemBuilder: (context, index) =>
                  submissionImage(context, widget.school, item, images[index]),
            ),
          ],
        ]);
      },
    );
  }
}
