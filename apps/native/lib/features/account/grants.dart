import '../../core/ui.dart';

Widget grants(BuildContext c) => Load(
  c.session.api.listMyOAuthGrants,
  (grants, reload) => StackList([
    Text(c.tr('openPlatform.authorizedApps.subtitle')),
    if (grants == null || grants.isEmpty)
      Text(c.tr('openPlatform.authorizedApps.empty')),
    for (final grant in grants ?? const <AuthorizedGrant>[])
      _GrantCard(grant, reload, key: ValueKey(grant.grantId)),
  ]),
);

class _GrantCard extends StatefulWidget {
  const _GrantCard(this.grant, this.reload, {super.key});
  final AuthorizedGrant grant;
  final VoidCallback reload;
  @override
  State<_GrantCard> createState() => _GrantCardState();
}

class _GrantCardState extends State<_GrantCard> {
  final selected = <String>{};
  bool busy = false;
  @override
  void didUpdateWidget(_GrantCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    selected.retainAll(widget.grant.scopes);
  }

  Future<void> revoke({required bool partial}) async {
    if (busy) return;
    final g = widget.grant;
    final scopes = partial ? selected.toList() : null;
    if (scopes != null &&
        (scopes.isEmpty || scopes.length >= g.scopes.length)) {
      return;
    }
    setState(() => busy = true);
    try {
      final ok = await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          scrollable: true,
          title: Text(g.name),
          content: Text(
            [
              c.tr(
                partial
                    ? 'openPlatform.authorizedApps.partialConfirm'
                    : 'openPlatform.authorizedApps.fullConfirm',
              ),
              ...?scopes,
            ].join('\n'),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(c),
              child: Text(c.tr('common.cancel')),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(c, true),
              child: Text(c.tr('common.confirm')),
            ),
          ],
        ),
      );
      if (ok != true || !mounted) return;
      await context.session.api.revokeMyOAuthGrant(
        id: g.appId,
        grantId: g.grantId,
        scopes: scopes,
      );
      if (mounted) {
        if (partial) setState(selected.clear);
        context.toast(
          partial
              ? 'openPlatform.authorizedApps.scopeRevoked'
              : 'openPlatform.authorizedApps.revoked',
        );
      }
      widget.reload();
    } catch (e) {
      if (statusOf(e) == 409) widget.reload();
      rethrow;
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    final g = widget.grant;
    return Tile(
      g.name,
      caption: [
        g.description,
        g.homepageUrl,
        g.clientId,
        c.tr('openPlatform.states.${g.appState.value}'),
        c.date(g.updatedAt),
      ].where((v) => v.isNotEmpty).join('\n'),
      actions: [
        for (final scope in g.scopes)
          CheckboxListTile(
            title: Text(scope),
            subtitle:
                c.tr('openPlatform.scopes.$scope') ==
                    'openPlatform.scopes.$scope'
                ? null
                : Text(c.tr('openPlatform.scopes.$scope')),
            value: selected.contains(scope),
            onChanged: busy || g.scopes.length < 2
                ? null
                : (v) => setState(() {
                    if (v == true) {
                      selected.add(scope);
                    } else {
                      selected.remove(scope);
                    }
                  }),
          ),
        if (g.scopes.length > 1)
          Run(
            c.tr('openPlatform.authorizedApps.partial'),
            busy || selected.isEmpty || selected.length >= g.scopes.length
                ? null
                : () => revoke(partial: true),
          ),
        Run(
          c.tr('openPlatform.authorizedApps.revoke'),
          busy ? null : () => revoke(partial: false),
        ),
      ],
    );
  }
}

Widget developerApps(BuildContext c) => Pages<OAuthApp>(
  (cursor) async {
    final page = await c.session.api.listMyDeveloperApps(cursor: cursor);
    return (items: page.items, next: page.nextCursor);
  },
  (app, _) => ShCard(
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ShCompactRow(
          app.name,
          icon: Icons.apps,
          caption: c.tr('openPlatform.states.${app.state.value}'),
        ),
        if (app.description.isNotEmpty) Text(app.description),
        if (app.decisionReason.isNotEmpty)
          Text(
            c.tr('openPlatform.developers.decisionReason', {
              'reason': app.decisionReason,
            }),
          ),
        Text(
          c.tr('openPlatform.clientTypes.${app.clientType.value}'),
          style: TextStyle(color: c.secondary),
        ),
        Wrap(
          spacing: 6,
          children: [
            for (final scope in app.allowedScopes)
              Chip(label: Text(c.tr('openPlatform.scopes.$scope'))),
          ],
        ),
        Text(
          c.date(app.updatedAt),
          style: TextStyle(color: c.secondary, fontSize: ShSharedTokens.textSm),
        ),
      ],
    ),
  ),
  emptyKey: 'openPlatform.developers.empty',
);
