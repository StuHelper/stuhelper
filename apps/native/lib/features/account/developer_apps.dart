part of 'grants.dart';

typedef _Pane = ({String title, String label, WidgetBuilder content});

class _DeveloperApps extends StatefulWidget {
  const _DeveloperApps();
  @override
  State<_DeveloperApps> createState() => _DeveloperAppsState();
}

/// One active editor or operation for the entire page, including lazy list
/// items which may be disposed while a mutation is in flight.
class _DeveloperAppsState extends State<_DeveloperApps> {
  late final session = context.session;
  ApiClient get api => session.api;
  final panes = <_Pane>[];
  PreviewCancellation requests = PreviewCancellation();
  bool busy = false, leaving = false;
  VoidCallback? retry;
  _Secret? receipt;
  bool get locked => busy || retry != null;

  @override
  void dispose() {
    requests.cancel();
    receipt = null;
    retry = null;
    panes.clear();
    super.dispose();
  }

  void resetRequests() {
    requests.cancel();
    requests = PreviewCancellation();
  }

  void resetScroll() {
    FocusScope.of(context).unfocus();
    final position = Scrollable.of(context).position;
    if (position.hasPixels) position.jumpTo(0);
  }

  void open(String title, String label, WidgetBuilder content) {
    if (locked) return;
    resetScroll();
    setState(() {
      panes.add((title: title, label: label, content: content));
      resetRequests();
    });
  }

  void back() {
    if (busy) return;
    resetScroll();
    setState(() {
      if (retry != null && !leaving) {
        leaving = true;
        return;
      }
      if (receipt != null) {
        receipt = null;
      } else if (panes.isNotEmpty) {
        panes.removeLast();
      }
      retry = null;
      leaving = false;
      resetRequests();
    });
  }

  void confirmAction(String title, String label, VoidCallback confirm) => open(
    title,
    '',
    (c) => box(
      ShCard(
        StackList([
          Text(label, textDirection: TextDirection.ltr),
          Wrap(
            children: [
              TextButton(onPressed: back, child: Text(c.tr('common.cancel'))),
              FilledButton(
                onPressed: confirm,
                child: Text(c.tr('common.confirm')),
              ),
            ],
          ),
        ]),
      ),
    ),
  );

  // Pin the first key and the immutable generated body to the retry closure.
  // An acknowledgement has no idempotency header; re-read its state instead.
  Future<void> submit<T>(
    Future<T> Function(String key) send,
    String? message, {
    bool pop = false,
    bool deleting = false,
    bool replay = true,
    ValueChanged<T>? success,
  }) async {
    if (locked) return;
    final key = nonce();
    final scope = session.captureRead('', 'developerApps', requests);
    bool current() =>
        mounted &&
        _available(context, 'developerApps') &&
        _ownsWrite(session, scope) &&
        requests.active &&
        identical(requests, scope.resourceRevision) &&
        ModalRoute.of(context)?.isCurrent != false;

    void refresh() {
      resetScroll();
      setState(() {
        if (pop && panes.isNotEmpty) panes.removeLast();
        retry = null;
        busy = false;
        resetRequests();
      });
    }

    Future<void> attempt() async {
      if (busy || !current()) return;
      setState(() {
        busy = true;
        retry = null;
      });
      final T result;
      try {
        result = await _OpenPageState.write(context, () => send(key));
      } catch (error) {
        if (!mounted || !current()) return;
        final status = statusOf(error);
        if (status == 404 && deleting) {
          refresh();
          if (message != null) context.toast(message);
          return;
        }
        if (_uncertain(error) && replay) {
          resetScroll();
          setState(() {
            busy = false;
            retry = attempt;
          });
          return;
        }
        if (status == 409 || status == 404 || !replay) {
          refresh();
        } else {
          setState(() => busy = false);
        }
        context.toast(problemKey(error));
        return;
      }
      if (!mounted || !current()) return;
      refresh();
      if (message != null) context.toast(message);
      success?.call(result);
    }

    await attempt();
  }

  void appReceipt(OAuthApp app, {String? expectedId}) {
    if (app.clientType != OAuthAppClientType.confidential) return;
    if (app.ownerId != session.user?.id ||
        expectedId != null && app.id != expectedId ||
        app.state == OAuthAppState.revoked) {
      context.toast('error.invalid');
      return;
    }
    setState(
      () => receipt = _Secret(
        '${app.name} (${app.clientId})',
        app.clientSecret,
        'openPlatform.developers.secretReplayHint',
      ),
    );
  }

  void webhookReceipt(OAuthWebhook hook, String appId, {String? expectedId}) {
    if (hook.appId != appId || expectedId != null && hook.id != expectedId) {
      context.toast('error.invalid');
      return;
    }
    setState(
      () => receipt = _Secret(
        hook.url,
        hook.signingSecret,
        'openPlatform.webhooks.secretReplayHint',
      ),
    );
  }

  void editApp([OAuthApp? app]) => open(
    app == null
        ? 'openPlatform.developers.createApp'
        : 'openPlatform.developers.editApp',
    app?.clientId ?? '',
    (_) => box(_AppForm(this, app)),
  );

  Widget apps(BuildContext c) => slivers([
    box(
      StackList([
        Text(c.tr('openPlatform.developers.subtitle')),
        if (!session.closing) ...[
          _authorizeEntry(c),
          FilledButton.icon(
            onPressed: editApp,
            icon: const Icon(Icons.add),
            label: Text(c.tr('openPlatform.developers.createApp')),
          ),
        ],
      ]),
    ),
    Pages<OAuthApp>(
      (cursor) async {
        final page = await api.listMyDeveloperApps(
          cancelToken: requests.cancelToken,
          cursor: cursor,
          limit: 20,
        );
        if (page.items.any(
          (app) =>
              app.ownerId != session.user?.id ||
              app.clientSecret?.isNotEmpty == true,
        )) {
          throw const FormatException();
        }
        return (items: page.items, next: page.nextCursor);
      },
      (app, _) => appCard(c, app),
      emptyKey: 'openPlatform.developers.empty',
    ),
  ]);

  Widget appCard(BuildContext c, OAuthApp app) {
    final public = app.clientType == OAuthAppClientType.public;
    final revoked = app.state == OAuthAppState.revoked;
    final label = '${app.name} (${app.clientId})';
    return ShCard(
      StackList([
        ShCompactRow(
          app.name,
          icon: Icons.apps,
          caption: c.tr('openPlatform.states.${app.state.value}'),
        ),
        SelectableText(app.clientId, textDirection: TextDirection.ltr),
        if (app.description.isNotEmpty) Text(app.description),
        if (app.decisionReason.isNotEmpty)
          Text(
            c.tr('openPlatform.developers.decisionReason', {
              'reason': app.decisionReason,
            }),
          ),
        Text(c.tr('openPlatform.clientTypes.${app.clientType.value}')),
        if (!public && app.secretPrefix.isNotEmpty)
          Text(
            '${c.tr('openPlatform.developers.secretPrefix')}  ${app.secretPrefix}…',
          ),
        Wrap(
          spacing: ShSharedTokens.spaceItem,
          children: [
            for (final scope in app.allowedScopes)
              Chip(label: Text(_translated(c, 'scopes', scope))),
          ],
        ),
        Text(
          c.date(app.updatedAt),
          style: TextStyle(color: c.secondary, fontSize: ShSharedTokens.textSm),
        ),
        Wrap(
          children: [
            // The session notice endpoints are only for public clients. Their
            // obligations to acknowledge deletions survive app revocation.
            if (public)
              TextButton(
                onPressed: () => open(
                  'openPlatform.notices.title',
                  label,
                  _notices(this, app.id),
                ),
                child: Text(c.tr('openPlatform.notices.title')),
              ),
            if (!revoked && !session.closing) ...[
              TextButton(
                onPressed: () => editApp(app),
                child: Text(c.tr('openPlatform.developers.editApp')),
              ),
              if (!public)
                TextButton(
                  onPressed: () => confirmAction(
                    'openPlatform.developers.rotateSecret',
                    label,
                    () => submit(
                      (key) => api.rotateDeveloperAppSecret(
                        cancelToken: requests.cancelToken,
                        id: app.id,
                        idempotencyKey: key,
                      ),
                      'openPlatform.developers.secretRotated',
                      pop: true,
                      success: (result) =>
                          appReceipt(result, expectedId: app.id),
                    ),
                  ),
                  child: Text(c.tr('openPlatform.developers.rotateSecret')),
                ),
            ],
            if (!revoked) ...[
              TextButton(
                onPressed: () => open(
                  'openPlatform.webhooks.title',
                  label,
                  (c) => _webhooks(c, this, app),
                ),
                child: Text(c.tr('openPlatform.webhooks.title')),
              ),
              TextButton(
                onPressed: () => confirmAction(
                  'openPlatform.developers.revokeApp',
                  label,
                  () => submit(
                    (_) => api.revokeDeveloperApp(
                      cancelToken: requests.cancelToken,
                      id: app.id,
                    ),
                    'openPlatform.developers.revoked',
                    deleting: true,
                    pop: true,
                  ),
                ),
                child: Text(c.tr('openPlatform.developers.revokeApp')),
              ),
            ],
          ],
        ),
      ]),
    );
  }

  @override
  Widget build(BuildContext c) {
    final panel = panes.lastOrNull;
    final secret = receipt;
    return PopScope(
      canPop: !locked && panel == null && secret == null,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) back();
      },
      child: secret != null
          ? box(_SecretBox(secret, back))
          : slivers([
              box(
                StackList([
                  if (panel != null) ...[
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: TextButton.icon(
                        onPressed: busy ? null : back,
                        icon: const Icon(Icons.arrow_back),
                        label: Text(c.tr('common.back')),
                      ),
                    ),
                    Text(
                      c.tr(panel.title),
                      style: Theme.of(c).textTheme.titleMedium,
                    ),
                    if (panel.label.isNotEmpty) Text(panel.label),
                  ],
                  if (busy) const LinearProgressIndicator(),
                  if (retry != null)
                    ShCard(
                      StackList([
                        Text(
                          c.tr(
                            leaving
                                ? 'common.leaveUncertain'
                                : 'common.uncertain',
                          ),
                        ),
                        Wrap(
                          children: [
                            TextButton(
                              onPressed: leaving
                                  ? () => setState(() => leaving = false)
                                  : back,
                              child: Text(c.tr('common.cancel')),
                            ),
                            FilledButton(
                              onPressed: leaving ? back : retry,
                              child: Text(
                                c.tr(
                                  leaving
                                      ? 'common.confirm'
                                      : 'common.retryOriginal',
                                ),
                              ),
                            ),
                          ],
                        ),
                      ]),
                    ),
                ]),
              ),
              SliverIgnorePointer(
                ignoring: locked,
                sliver: KeyedSubtree(
                  key: ObjectKey(requests),
                  child: (panel?.content ?? apps)(c),
                ),
              ),
            ]),
    );
  }
}

class _Secret {
  const _Secret(this.label, this.value, this.replayKey);
  final String label, replayKey;
  final String? value;
}

class _SecretBox extends StatefulWidget {
  const _SecretBox(this.secret, this.close);
  final _Secret secret;
  final VoidCallback close;
  @override
  State<_SecretBox> createState() => _SecretBoxState();
}

class _SecretBoxState extends State<_SecretBox> {
  bool show = false;
  @override
  Widget build(BuildContext c) {
    final secret = widget.secret;
    final value = secret.value;
    return ShCard(
      StackList([
        Text(secret.label, textDirection: TextDirection.ltr),
        if (value == null || value.isEmpty)
          Text(c.tr(secret.replayKey))
        else ...[
          Text(
            c.tr('openPlatform.developers.oneTimeSecretTitle'),
            style: Theme.of(c).textTheme.titleMedium,
          ),
          Text(c.tr('openPlatform.developers.oneTimeSecretHint')),
          if (!show)
            FilledButton(
              onPressed: () => setState(() => show = true),
              child: Text(c.tr('openPlatform.developers.showSecret')),
            )
          else ...[
            SelectableText(value, textDirection: TextDirection.ltr),
            Run(c.tr('openPlatform.common.copy'), () async {
              try {
                await Clipboard.setData(ClipboardData(text: value));
                if (c.mounted) c.toast('openPlatform.common.copied');
              } catch (_) {
                if (c.mounted) c.toast('openPlatform.common.copyFailed');
              }
            }),
          ],
        ],
        TextButton(onPressed: widget.close, child: Text(c.tr('common.close'))),
      ]),
    );
  }
}

Widget _field(
  BuildContext c,
  String key,
  String initial,
  ValueChanged<String> changed, {
  required bool locked,
  int? length,
  int lines = 1,
  bool url = false,
}) => TextFormField(
  initialValue: initial,
  decoration: InputDecoration(
    labelText: c.tr(key),
    border: const OutlineInputBorder(),
  ),
  enabled: !locked,
  maxLength: length,
  minLines: lines,
  maxLines: lines == 1 ? 1 : null,
  autocorrect: false,
  enableSuggestions: false,
  textDirection: url ? TextDirection.ltr : null,
  keyboardType: url && lines == 1 ? TextInputType.url : null,
  onChanged: changed,
);

Widget _option(
  BuildContext c,
  String group,
  String value,
  Set<String> selected,
  VoidCallback? changed,
) => CheckboxListTile(
  contentPadding: EdgeInsets.zero,
  title: Text(_translated(c, group, value)),
  value: selected.contains(value),
  onChanged: changed == null
      ? null
      : (checked) {
          if (checked == true) {
            selected.add(value);
          } else {
            selected.remove(value);
          }
          changed();
        },
);

class _AppForm extends StatefulWidget {
  const _AppForm(this.page, this.app);
  final _DeveloperAppsState page;
  final OAuthApp? app;
  @override
  State<_AppForm> createState() => _AppFormState();
}

class _AppFormState extends State<_AppForm> {
  late final app = widget.app;
  late String name = app?.name ?? '';
  late String description = app?.description ?? '';
  late String homepage = app?.homepageUrl ?? '';
  late String redirects = app?.redirectUris.join('\n') ?? '';
  late bool public = app?.clientType == OAuthAppClientType.public;
  late final scopes =
      app?.allowedScopes.toSet() ?? {'profile:read', 'catalog:read'};
  late final grants =
      app?.grantTypes.toSet() ?? {'authorization_code', 'refresh_token'};
  String? invalid;

  void submit() {
    final uris = redirects
        .split('\n')
        .map((s) => s.trim())
        .where((s) => s.isNotEmpty)
        .toList();
    final home = homepage.trim();
    final text = description.trim();
    final api = widget.page.api;
    final target = app;
    if (name.trim().runes.length < 2 || name.trim().runes.length > 80) {
      setState(() => invalid = 'openPlatform.fields.name');
      return;
    }
    if (home.isNotEmpty && _webUri(home, homepage: true) == null) {
      setState(() => invalid = 'openPlatform.fields.homepageUrl');
      return;
    }
    if (uris.isEmpty && grants.contains('authorization_code') ||
        uris.length > 10 ||
        uris.toSet().length != uris.length ||
        uris.any(
          (uri) =>
              uri.length > 512 || _webUri(uri, allowLoopback: public) == null,
        )) {
      setState(() => invalid = 'openPlatform.fields.redirectUris');
      return;
    }
    if (scopes.isEmpty ||
        grants.isEmpty ||
        public && grants.contains('client_credentials') ||
        grants.contains('refresh_token') &&
            !grants.contains('authorization_code') ||
        scopes.contains('offline_access') &&
            !grants.contains('refresh_token') ||
        !grants.contains('authorization_code') &&
            scopes.any(const {'profile:read', 'schedule:read'}.contains)) {
      setState(() => invalid = 'openPlatform.fields.grantTypes');
      return;
    }
    setState(() => invalid = null);
    if (target == null) {
      final body = CreateOAuthAppBody(
        clientType: public
            ? CreateOAuthAppBodyClientType.public
            : CreateOAuthAppBodyClientType.confidential,
        name: name.trim(),
        description: text.isEmpty ? null : text,
        homepageUrl: home.isEmpty ? null : home,
        redirectUris: uris,
        allowedScopes: scopes.toList(),
        grantTypes: grants.toList(),
      );
      unawaited(
        widget.page.submit(
          (key) => api.createDeveloperApp(
            cancelToken: widget.page.requests.cancelToken,
            idempotencyKey: key,
            body: body,
          ),
          'openPlatform.developers.created',
          pop: true,
          success: public ? null : widget.page.appReceipt,
        ),
      );
    } else {
      final body = UpdateOAuthAppBody(
        expectedRevision: target.revision,
        name: name.trim(),
        description: text,
        homepageUrl: home,
        redirectUris: uris,
        allowedScopes: scopes.toList(),
        grantTypes: grants.toList(),
      );
      unawaited(
        widget.page.submit(
          (key) => api.updateDeveloperApp(
            cancelToken: widget.page.requests.cancelToken,
            id: target.id,
            idempotencyKey: key,
            body: body,
          ),
          'openPlatform.developers.saved',
          pop: true,
        ),
      );
    }
  }

  @override
  Widget build(BuildContext c) {
    final locked = widget.page.locked;
    void changed() => setState(() => invalid = null);
    return ShCard(
      StackList([
        _field(
          c,
          'openPlatform.fields.name',
          name,
          (v) => name = v,
          locked: locked,
          length: 80,
        ),
        _field(
          c,
          'openPlatform.fields.description',
          description,
          (v) => description = v,
          locked: locked,
          length: 500,
          lines: 2,
        ),
        _field(
          c,
          'openPlatform.fields.homepageUrl',
          homepage,
          (v) => homepage = v,
          locked: locked,
          length: 512,
          url: true,
        ),
        Text(c.tr('openPlatform.fields.clientType')),
        if (app == null)
          Wrap(
            spacing: ShSharedTokens.spaceItem,
            children: [
              for (final choice in [false, true])
                ChoiceChip(
                  label: Text(
                    c.tr(
                      choice
                          ? 'openPlatform.clientTypes.public'
                          : 'openPlatform.clientTypes.confidential',
                    ),
                  ),
                  selected: public == choice,
                  onSelected: locked
                      ? null
                      : (_) => setState(() {
                          public = choice;
                          if (public) grants.remove('client_credentials');
                        }),
                ),
            ],
          )
        else
          Text(c.tr('openPlatform.clientTypes.${app!.clientType.value}')),
        _field(
          c,
          'openPlatform.fields.redirectUris',
          redirects,
          (v) => redirects = v,
          locked: locked,
          lines: 3,
          url: true,
        ),
        Text(c.tr('openPlatform.fields.allowedScopes')),
        for (final scope in {
          'profile:read',
          'catalog:read',
          'groups:read',
          'public_reviews:read',
          'schedule:read',
          'offline_access',
          ...?app?.allowedScopes,
        })
          _option(c, 'scopes', scope, scopes, locked ? null : changed),
        Text(c.tr('openPlatform.fields.grantTypes')),
        for (final grant in [
          'authorization_code',
          'refresh_token',
          'client_credentials',
        ])
          _option(
            c,
            'grantTypes',
            grant,
            grants,
            locked || public && grant == 'client_credentials' ? null : changed,
          ),
        if (invalid != null)
          Text('${c.tr(invalid!)} · ${c.tr('error.invalid')}'),
        FilledButton(
          onPressed: locked || scopes.isEmpty || grants.isEmpty ? null : submit,
          child: Text(
            c.tr(
              app == null
                  ? 'openPlatform.developers.createApp'
                  : 'common.submit',
            ),
          ),
        ),
      ]),
    );
  }
}
