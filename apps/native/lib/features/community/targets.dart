part of 'posts.dart';

const _coreChannels = {
  'square': ['course', 'resource', 'campus', 'market', 'team'],
  'mutual_aid': ['errand', 'agency'],
};
Map<String, String> _channels(
  BuildContext c,
  CommunityMeta? meta,
  String zone,
) {
  return {
    for (final entry in _coreChannels.entries)
      if (zone.isEmpty || zone == entry.key)
        for (final ch in entry.value) ch: c.tr('community.$ch'),
    for (final spec
        in meta?.extensionChannels ?? const <CommunityChannelSpec>[])
      if (zone.isEmpty || zone == spec.zone)
        spec.channel: c.tr(
          spec.labelKey.isEmpty ? 'community.${spec.channel}' : spec.labelKey,
        ),
  };
}

typedef _Target = ({String id, String name});
typedef _Link = ({String kind, String id, String name});
const _none = (kind: '', id: '', name: '');
Set<String> _kinds(BuildContext c, CommunityMeta meta, String zone) => {
  if (c.session.capabilities.contains('catalog')) ...['course', 'teacher'],
  if (c.session.capabilities.contains('resources')) 'resource',
  for (final spec in meta.extensionChannels)
    if (zone.isEmpty || spec.zone == zone) ...?spec.linkedKinds,
};
Map<String, String> _targetLabels(
  BuildContext c,
  CommunityMeta meta,
  String zone,
) {
  final valid = _kinds(c, meta, zone);
  return {
    for (final kind in ['course', 'teacher', 'resource'])
      if (valid.contains(kind)) kind: c.tr('search.kinds.$kind'),
    for (final ext in c.extensions)
      for (final entry in ext.communityTargets.entries)
        if (valid.contains(entry.key)) entry.key: c.tr(entry.value.labelKey),
  };
}

Future<Slice<_Target>> _targets(
  BuildContext c,
  String school,
  String kind, {
  String? query,
  String? id,
  String? cursor,
}) async {
  final api = c.session.api, limit = id == null ? 20 : 1;
  final q = query == null || query.trim().isEmpty
      ? null
      : String.fromCharCodes(
          query.trim().runes.take(kind == 'resource' ? 200 : 128),
        );
  if (school.isEmpty) return (items: <_Target>[], next: null);
  switch (kind) {
    case 'course':
      if (!c.session.capabilities.contains('catalog')) {
        return (items: <_Target>[], next: null);
      }
      final page = await api.listSchoolCourses(
        school: school,
        q: q,
        id: id,
        limit: limit,
        cursor: cursor,
      );
      return (
        items: [for (final item in page.items) (id: item.id, name: item.name)],
        next: page.nextCursor,
      );
    case 'teacher':
      if (!c.session.capabilities.contains('catalog')) {
        return (items: <_Target>[], next: null);
      }
      final page = await api.listSchoolTeachers(
        school: school,
        q: q,
        id: id,
        limit: limit,
        cursor: cursor,
      );
      return (
        items: [for (final item in page.items) (id: item.id, name: item.name)],
        next: page.nextCursor,
      );
    case 'resource':
      if (!c.session.capabilities.contains('resources')) {
        return (items: <_Target>[], next: null);
      }
      final page = await api.browseResources(
        school: school,
        q: q,
        id: id,
        limit: limit,
        cursor: cursor,
      );
      return (
        items: [
          for (final item in page.items)
            (id: item.id, name: item.version.title),
        ],
        next: page.nextCursor,
      );
    default:
      for (final ext in c.extensions) {
        final provider = ext.communityTargets[kind];
        if (provider != null) {
          return (items: await provider.search(c, school, q, id), next: null);
        }
      }
      return (items: <_Target>[], next: null);
  }
}

class _LinkedTarget extends StatefulWidget {
  const _LinkedTarget(
    this.school,
    this.meta,
    this.zone,
    this.value,
    this.onChanged,
  );
  final String school, zone;
  final CommunityMeta meta;
  final _Link value;
  final ValueChanged<_Link> onChanged;
  @override
  State<_LinkedTarget> createState() => _LinkedTargetState();
}

class _LinkedTargetState extends State<_LinkedTarget> {
  String? query;
  @override
  void didUpdateWidget(_LinkedTarget oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.school != widget.school ||
        oldWidget.value.kind != widget.value.kind) {
      query = null;
    }
  }

  @override
  Widget build(BuildContext c) {
    final link = widget.value, school = widget.school, kind = link.kind;
    final choices = _targetLabels(c, widget.meta, widget.zone);
    return StackList([
      Choice(c.tr('community.link'), kind, {
        '': c.tr('common.notSpecified'),
        ...choices,
        if (kind.isNotEmpty && !choices.containsKey(kind))
          kind: c.tr('common.unknown'),
      }, (k) => widget.onChanged((kind: k, id: '', name: ''))),
      if (link.id.isNotEmpty)
        Row(
          children: [
            Expanded(
              child: link.name.isNotEmpty || !choices.containsKey(kind)
                  ? Text(link.name.isEmpty ? c.tr('common.unknown') : link.name)
                  : Load(
                      () => _targets(c, school, kind, id: link.id),
                      (items, _) => Text(
                        items.items
                                .where((i) => i.id == link.id)
                                .firstOrNull
                                ?.name ??
                            c.tr('common.unknown'),
                      ),
                      key: ValueKey((school, kind, link.id)),
                    ),
            ),
            IconButton(
              tooltip: c.tr('common.remove'),
              onPressed: () => widget.onChanged(_none),
              icon: const ShIcon(ShIconName.x),
            ),
          ],
        ),
      if (choices.containsKey(kind)) ...[
        ShSearchField(
          key: ValueKey((school, kind)),
          hint: c.tr('common.searchOptions'),
          onSubmit: (v) => setState(() => query = v),
        ),
        if (query != null)
          ChoicePages<_Target>(
            (cursor) => _targets(c, school, kind, query: query, cursor: cursor),
            (items) => Column(
              children: [
                if (items.isEmpty) Text(c.tr('common.noOptionMatch')),
                for (final item in items)
                  ListTile(
                    title: Text(item.name),
                    onTap: () {
                      setState(() => query = null);
                      widget.onChanged((
                        kind: kind,
                        id: item.id,
                        name: item.name,
                      ));
                    },
                  ),
              ],
            ),
            key: ValueKey((school, kind, query)),
          ),
      ],
    ]);
  }
}
