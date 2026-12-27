import 'dart:async';

import 'package:flutter/foundation.dart' show listEquals;
import 'package:flutter/services.dart' show Clipboard, ClipboardData;

import '../../core/ui.dart';

part 'app_webhooks.dart';
part 'developer_apps.dart';
part 'oauth_authorize.dart';

bool _uncertain(Object error) =>
    statusOf(error) == null || statusOf(error)! >= 500;

String _translated(BuildContext c, String group, String value) {
  final key = 'openPlatform.$group.$value';
  final label = c.tr(key);
  return label == key ? value : label;
}

bool _available(BuildContext c, String route) =>
    c.session.member && c.allowed(route);

// A cache-only invalidation accompanies the shared transport's negotiated
// refresh or challenge. Keep the approved write bound to the same account,
// permissions and active view; it never populates a reusable cache.
bool _ownsWrite(SessionController session, ReadScope scope) =>
    session.foreground.value &&
    session.http.principal == scope.principal &&
    session.sessionEpoch == scope.sessionEpoch &&
    session.schoolEpoch == scope.schoolEpoch &&
    session.denialEpoch == scope.denialEpoch &&
    session.sensitive.value == scope.sensitiveGeneration &&
    session.http.locale == scope.locale;

Widget _authorizeEntry(BuildContext c, [VoidCallback? reload]) => ShCompactRow(
  c.title('oauthAuthorize'),
  icon: Icons.verified_user_outlined,
  onTap: () async {
    final session = c.session;
    final scope = session.captureRead('', 'oauthAuthorize', 0);
    await c.push<void>(c.route('oauthAuthorize'));
    if (c.mounted &&
        session.accepts(scope) &&
        _available(c, 'oauthAuthorize')) {
      reload?.call();
    }
  },
);

Widget developerApps(BuildContext c) => const _OpenPage(developer: true);

Widget oauthAuthorize(BuildContext c) =>
    _OpenPage(developer: false, key: ObjectKey(GoRouterState.of(c).uri));

/// Drop the entire form, retry closure, and any one-time credential together.
/// Never rebuild an authorization decision from a stale preview on resume.
class _OpenPage extends StatefulWidget {
  const _OpenPage({required this.developer, super.key});
  final bool developer;

  @override
  State<_OpenPage> createState() => _OpenPageState();
}

class _OpenPageState extends State<_OpenPage> {
  late final session = context.session;
  late ReadScope read = session.captureRead('', 'open_platform', 0);
  bool fresh = true;
  int generation = 0;

  static Future<T> write<T>(
    BuildContext context,
    Future<T> Function() send,
  ) async {
    final page = context.findAncestorStateOfType<_OpenPageState>()!;
    final session = page.session;
    void revalidate() {
      if (page.mounted && _ownsWrite(session, page.read)) {
        page.read = session.captureRead('', 'open_platform', 0);
      }
    }

    session.cacheChanges.addListener(revalidate);
    try {
      return await send();
    } finally {
      session.cacheChanges.removeListener(revalidate);
    }
  }

  @override
  Widget build(BuildContext c) => ListenableBuilder(
    listenable: Listenable.merge([
      session.mediaChanges,
      session.foreground,
      session.navigation,
    ]),
    builder: (c, _) {
      Widget wrap(Widget body) => widget.developer ? box(body) : body;
      final next = session.captureRead('', 'open_platform', 0);
      if (!session.foreground.value) {
        read = next;
        fresh = false;
        return wrap(const SizedBox.shrink());
      }
      if (!TickerMode.valuesOf(c).enabled ||
          ModalRoute.isCurrentOf(c) == false) {
        fresh = false;
        return wrap(const SizedBox.shrink());
      }
      if (!_available(
            c,
            widget.developer ? 'developerApps' : 'oauthAuthorize',
          ) ||
          read.sessionEpoch != next.sessionEpoch ||
          read.principal != next.principal ||
          !widget.developer && session.closing) {
        return wrap(
          ShEmptyState(
            c.tr(session.member ? 'error.forbidden' : 'account.signInHint'),
          ),
        );
      }
      if (read.denialEpoch != next.denialEpoch) {
        return wrap(
          ShEmptyState(
            c.tr('error.forbidden'),
            action: TextButton(
              onPressed: () => setState(() {
                fresh = false;
                read = session.captureRead('', 'open_platform', 0);
              }),
              child: Text(c.tr('common.retry')),
            ),
          ),
        );
      }
      if (read != next) {
        generation++;
        fresh = false;
        read = next;
      }
      return KeyedSubtree(
        key: ValueKey((generation, session.closing)),
        child: widget.developer
            ? const _DeveloperApps()
            : _Authorization(request: fresh ? GoRouterState.of(c).uri : null),
      );
    },
  );
}

Widget grants(BuildContext c) => Load(
  c.session.api.listMyOAuthGrants,
  (grants, reload) => StackList([
    Text(c.tr('openPlatform.authorizedApps.subtitle')),
    if (_available(c, 'oauthAuthorize') && !c.session.closing)
      _authorizeEntry(c, reload),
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
  Future<void> Function()? retry;
  final request = PreviewCancellation();

  @override
  void dispose() {
    request.cancel();
    retry = null;
    super.dispose();
  }

  @override
  void didUpdateWidget(_GrantCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    selected.retainAll(widget.grant.scopes);
    if (!listEquals(oldWidget.grant.scopes, widget.grant.scopes)) {
      retry = null;
    }
  }

  Future<bool> confirmRevocation(
    AuthorizedGrant grant,
    List<String>? scopes,
  ) async {
    final navigator = Navigator.of(context, rootNavigator: true);
    final session = context.session;
    final dialog = DialogRoute<bool>(
      context: context,
      builder: (c) => AlertDialog(
        scrollable: true,
        title: Text(grant.name),
        content: Text(
          [
            c.tr(
              scopes == null
                  ? 'openPlatform.authorizedApps.fullConfirm'
                  : 'openPlatform.authorizedApps.partialConfirm',
            ),
            for (final scope in scopes ?? const <String>[])
              _translated(c, 'scopes', scope),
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
    void discard() {
      if (dialog.isActive) navigator.removeRoute(dialog);
    }

    session.sensitive.addListener(discard);
    session.foreground.addListener(discard);
    try {
      return await navigator.push(dialog) == true;
    } finally {
      session.sensitive.removeListener(discard);
      session.foreground.removeListener(discard);
    }
  }

  Future<void> revoke({required bool partial}) async {
    if (busy || retry != null) return;
    final g = widget.grant;
    final scopes = partial ? selected.toList() : null;
    if (scopes != null &&
        (scopes.isEmpty || scopes.length >= g.scopes.length)) {
      return;
    }
    final session = context.session;
    final scope = session.captureRead('', g.appId, g.grantId);
    bool current() =>
        mounted &&
        _ownsWrite(session, scope) &&
        ModalRoute.of(context)?.isCurrent != false &&
        widget.grant.grantId == g.grantId &&
        listEquals(g.scopes, widget.grant.scopes);

    Future<void> send() async {
      if (!current() || busy) return;
      setState(() => busy = true);
      try {
        try {
          await session.api.revokeMyOAuthGrant(
            cancelToken: request.cancelToken,
            id: g.appId,
            grantId: g.grantId,
            scopes: scopes,
          );
        } catch (error) {
          if (!current()) return;
          if (_uncertain(error)) {
            setState(() => retry = send);
            return;
          }
          if (statusOf(error) != 404) {
            retry = null;
            if (statusOf(error) == 409) widget.reload();
            rethrow;
          }
        }
        if (!mounted || !current()) return;
        retry = null;
        selected.clear();
        context.toast(
          partial
              ? 'openPlatform.authorizedApps.scopeRevoked'
              : 'openPlatform.authorizedApps.revoked',
        );
        widget.reload();
      } finally {
        if (mounted) setState(() => busy = false);
      }
    }

    setState(() => busy = true);
    final bool ok;
    try {
      ok = await confirmRevocation(g, scopes);
    } finally {
      if (mounted) setState(() => busy = false);
    }
    if (ok) await send();
  }

  @override
  Widget build(BuildContext c) {
    final g = widget.grant;
    final locked = busy || retry != null;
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
            title: Text(scope, textDirection: TextDirection.ltr),
            subtitle: _translated(c, 'scopes', scope) == scope
                ? null
                : Text(_translated(c, 'scopes', scope)),
            value: selected.contains(scope),
            onChanged: locked || g.scopes.length < 2
                ? null
                : (v) => setState(() {
                    if (v == true) {
                      selected.add(scope);
                    } else {
                      selected.remove(scope);
                    }
                  }),
          ),
        if (retry != null) ...[
          Text(c.tr('common.uncertain')),
          Run(c.tr('common.retryOriginal'), busy ? null : retry),
        ],
        if (g.scopes.length > 1)
          Run(
            c.tr('openPlatform.authorizedApps.partial'),
            locked || selected.isEmpty || selected.length >= g.scopes.length
                ? null
                : () => revoke(partial: true),
          ),
        Run(
          c.tr('openPlatform.authorizedApps.revoke'),
          locked ? null : () => revoke(partial: false),
        ),
      ],
    );
  }
}
