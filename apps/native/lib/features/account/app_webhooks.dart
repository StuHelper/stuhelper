part of 'grants.dart';

Widget _webhooks(BuildContext c, _DeveloperAppsState page, OAuthApp app) {
  void edit([OAuthWebhook? hook]) => page.open(
    hook == null ? 'openPlatform.webhooks.add' : 'openPlatform.webhooks.edit',
    hook?.url ?? app.name,
    (_) => box(_WebhookForm(page, app.id, hook)),
  );

  void deliveries(OAuthWebhook hook) => page.open(
    'openPlatform.webhooks.deliveries',
    hook.url,
    (_) => _Deliveries(app.id, hook.id),
  );

  final api = page.api;
  return slivers([
    if (!page.session.closing)
      box(
        FilledButton.icon(
          onPressed: edit,
          icon: const ShIcon(ShIconName.plus),
          label: Text(c.tr('openPlatform.webhooks.add')),
        ),
      ),
    Load.sliver(
      () async =>
          await api.listAppWebhooks(
            cancelToken: page.requests.cancelToken,
            id: app.id,
          ) ??
          const <OAuthWebhook>[],
      (hooks, _) => box(
        StackList([
          if (hooks.isEmpty) ShEmptyState(c.tr('openPlatform.webhooks.empty')),
          for (final hook in hooks)
            ShCard(
              StackList([
                Text(hook.url, textDirection: TextDirection.ltr),
                Text(
                  c.tr(
                    hook.enabled
                        ? 'openPlatform.webhooks.enabled'
                        : 'openPlatform.webhooks.disabled',
                  ),
                ),
                if (hook.description.isNotEmpty) Text(hook.description),
                Wrap(
                  spacing: ShSharedTokens.spaceItem,
                  children: [
                    for (final event in hook.events)
                      Chip(label: Text(_translated(c, 'webhookEvents', event))),
                  ],
                ),
                Wrap(
                  children: [
                    if (!page.session.closing) ...[
                      TextButton(
                        onPressed: () => edit(hook),
                        child: Text(c.tr('openPlatform.webhooks.edit')),
                      ),
                      TextButton(
                        onPressed: () => page.submit(
                          (key) => api.updateAppWebhook(
                            cancelToken: page.requests.cancelToken,
                            id: app.id,
                            webhookId: hook.id,
                            idempotencyKey: key,
                            body: UpdateWebhookBody(
                              expectedRevision: hook.revision,
                              enabled: !hook.enabled,
                            ),
                          ),
                          'openPlatform.webhooks.saved',
                        ),
                        child: Text(
                          c.tr(
                            hook.enabled
                                ? 'openPlatform.webhooks.disable'
                                : 'openPlatform.webhooks.enable',
                          ),
                        ),
                      ),
                      TextButton(
                        onPressed: () => page.confirmChange(
                          'openPlatform.developers.rotateSecret',
                          hook.url,
                          () => page.submit(
                            (key) => api.rotateAppWebhookSecret(
                              cancelToken: page.requests.cancelToken,
                              id: app.id,
                              webhookId: hook.id,
                              idempotencyKey: key,
                            ),
                            'openPlatform.webhooks.secretRotated',
                            success: (result) => page.webhookReceipt(
                              result,
                              app.id,
                              expectedId: hook.id,
                            ),
                          ),
                        ),
                        child: Text(
                          c.tr('openPlatform.developers.rotateSecret'),
                        ),
                      ),
                      if (app.state == OAuthAppState.active && hook.enabled)
                        TextButton(
                          onPressed: () => page.submit(
                            (key) => api.testAppWebhook(
                              cancelToken: page.requests.cancelToken,
                              id: app.id,
                              webhookId: hook.id,
                              idempotencyKey: key,
                            ),
                            'openPlatform.webhooks.testQueued',
                            success: (_) => deliveries(hook),
                          ),
                          child: Text(c.tr('openPlatform.webhooks.sendTest')),
                        ),
                    ],
                    TextButton(
                      onPressed: () => deliveries(hook),
                      child: Text(c.tr('openPlatform.webhooks.deliveries')),
                    ),
                    TextButton(
                      onPressed: () => page.confirmChange(
                        'openPlatform.webhooks.delete',
                        hook.url,
                        () => page.submit(
                          (_) => api.deleteAppWebhook(
                            cancelToken: page.requests.cancelToken,
                            id: app.id,
                            webhookId: hook.id,
                          ),
                          'openPlatform.webhooks.deleted',
                          deleting: true,
                        ),
                      ),
                      child: Text(c.tr('openPlatform.webhooks.delete')),
                    ),
                  ],
                ),
              ]),
            ),
        ]),
      ),
    ),
  ]);
}

class _WebhookForm extends StatefulWidget {
  const _WebhookForm(this.page, this.appId, this.hook);
  final _DeveloperAppsState page;
  final String appId;
  final OAuthWebhook? hook;
  @override
  State<_WebhookForm> createState() => _WebhookFormState();
}

class _WebhookFormState extends State<_WebhookForm> {
  late final hook = widget.hook;
  late String description = hook?.description ?? '';
  late final events =
      hook?.events.toSet() ?? {'webhook.test', 'oauth.grant.revoked'};
  String url = '';
  bool invalid = false;

  void save() {
    final api = widget.page.api;
    final appId = widget.appId;
    final target = hook;
    if (events.isEmpty || widget.page.locked) return;
    if (target == null) {
      final endpoint = checkedWebUri(url.trim());
      if (endpoint == null || endpoint.port != 443 || url.trim().length < 10) {
        setState(() => invalid = true);
        return;
      }
      final body = CreateWebhookBody(
        url: url.trim(),
        description: description.trim().isEmpty ? null : description.trim(),
        events: events.toList(),
      );
      unawaited(
        widget.page.submit(
          (key) => api.createAppWebhook(
            cancelToken: widget.page.requests.cancelToken,
            id: appId,
            idempotencyKey: key,
            body: body,
          ),
          'openPlatform.webhooks.created',
          pop: true,
          success: (result) => widget.page.webhookReceipt(result, appId),
        ),
      );
    } else {
      final body = UpdateWebhookBody(
        expectedRevision: target.revision,
        description: description.trim(),
        events: events.toList(),
      );
      unawaited(
        widget.page.submit(
          (key) => api.updateAppWebhook(
            cancelToken: widget.page.requests.cancelToken,
            id: appId,
            webhookId: target.id,
            idempotencyKey: key,
            body: body,
          ),
          'openPlatform.webhooks.saved',
          pop: true,
        ),
      );
    }
  }

  @override
  Widget build(BuildContext c) {
    final locked = widget.page.locked;
    return ShCard(
      StackList([
        if (hook == null)
          _field(
            c,
            'openPlatform.webhooks.url',
            url,
            (v) => url = v,
            locked: locked,
            length: 512,
            url: true,
          ),
        if (invalid) Text(c.tr('error.invalid')),
        _field(
          c,
          'openPlatform.fields.description',
          description,
          (v) => description = v,
          locked: locked,
          length: 200,
        ),
        Text(c.tr('openPlatform.webhooks.events')),
        for (final event in [
          'webhook.test',
          'oauth.grant.revoked',
          'open_platform.app.approved',
          'open_platform.app.suspended',
        ])
          _option(
            c,
            'webhookEvents',
            event,
            events,
            locked ? null : () => setState(() {}),
          ),
        FilledButton(
          onPressed: locked || events.isEmpty ? null : save,
          child: Text(
            c.tr(hook == null ? 'openPlatform.webhooks.add' : 'common.save'),
          ),
        ),
      ]),
    );
  }
}

class _Deliveries extends StatefulWidget {
  const _Deliveries(this.appId, this.webhookId);
  final String appId, webhookId;
  @override
  State<_Deliveries> createState() => _DeliveriesState();
}

class _DeliveriesState extends State<_Deliveries> {
  final request = PreviewCancellation();
  Timer? timer;
  final latest = <String, WebhookDelivery>{};
  int polls = 0, revision = 0, loadedPages = 1;
  bool inFlight = false, pending = false;

  @override
  void dispose() {
    request.cancel();
    timer?.cancel();
    super.dispose();
  }

  void refresh() {
    if (inFlight) return;
    timer?.cancel();
    setState(() => revision++);
  }

  Future<Slice<WebhookDelivery>> fetch(String? cursor) async {
    final session = context.session;
    final scope = _accountScope(session);
    final version = revision;
    bool active() =>
        mounted && revision == version && _ownsWrite(session, scope);
    timer?.cancel();
    inFlight = true;
    final first = cursor == null;
    final count = first ? loadedPages : 1;
    final rows = <WebhookDelivery>[];
    var received = 0;
    try {
      // Keep the user's current depth during a poll. Cursors can change when
      // a new event arrives, so walk forward from the freshly loaded page.
      for (var i = 0; i < count; i++) {
        final page = await session.api.listAppWebhookDeliveries(
          cancelToken: request.cancelToken,
          id: widget.appId,
          webhookId: widget.webhookId,
          cursor: cursor,
          limit: 20,
        );
        if (!active()) throw StateError('Expired delivery list');
        rows.addAll(page.items);
        received++;
        cursor = page.nextCursor;
        if (cursor == null || cursor.isEmpty) break;
      }
      loadedPages = first ? received : loadedPages + received;
      pending =
          !first && pending ||
          rows.any(
            (item) =>
                item.status == WebhookDeliveryStatus.pending ||
                item.status == WebhookDeliveryStatus.retrying,
          );
      // Refresh pending entries on the head page without invalidating
      // the cursor or re-requesting every page of historical deliveries.
      if (first) latest.clear();
      if (pending && polls < 10) {
        Future<void> poll() async {
          if (!active() || inFlight) return;
          polls++;
          try {
            final page = await session.api.listAppWebhookDeliveries(
              cancelToken: request.cancelToken,
              id: widget.appId,
              webhookId: widget.webhookId,
              limit: 20,
            );
            if (!active()) return;
            setState(() {
              latest.addEntries(
                page.items.map((item) => MapEntry(item.id, item)),
              );
              pending = page.items.any(
                (item) =>
                    item.status == WebhookDeliveryStatus.pending ||
                    item.status == WebhookDeliveryStatus.retrying,
              );
            });
            if (pending && polls < 10) {
              timer = Timer(const Duration(seconds: 3), poll);
            }
          } catch (error) {
            if (mounted && active()) context.toast(problemKey(error));
          }
        }

        timer = Timer(const Duration(seconds: 3), poll);
      }
      return (items: rows, next: cursor);
    } finally {
      inFlight = false;
    }
  }

  @override
  Widget build(BuildContext c) => slivers([
    box(
      TextButton.icon(
        onPressed: refresh,
        icon: const ShIcon(ShIconName.refreshCw),
        label: Text(c.tr('common.refresh')),
      ),
    ),
    Pages<WebhookDelivery>(
      fetch,
      key: ValueKey(revision),
      emptyKey: 'openPlatform.webhooks.emptyDeliveries',
      (row, _) {
        final item = latest[row.id] ?? row;
        return Tile(
          _translated(c, 'webhookEvents', item.eventType),
          caption: [
            c.tr('openPlatform.deliveryStates.${item.status.value}'),
            if (item.httpStatus > 0) 'HTTP ${item.httpStatus}',
            if (item.errorCode.isNotEmpty) item.errorCode,
            c.date(item.createdAt),
          ].join('\n'),
        );
      },
    ),
  ]);
}

typedef _Acknowledgement = AcknowledgeNoticeBodyAcknowledgement;
List<_Acknowledgement> _transitions(DeletionNoticeAcknowledgement from) =>
    switch (from) {
      DeletionNoticeAcknowledgement.pending => const [
        _Acknowledgement.received,
        _Acknowledgement.deleted,
      ],
      DeletionNoticeAcknowledgement.received => const [
        _Acknowledgement.retentionException,
        _Acknowledgement.deleted,
      ],
      DeletionNoticeAcknowledgement.retentionException => const [
        _Acknowledgement.deleted,
      ],
      DeletionNoticeAcknowledgement.deleted => const [],
    };

// A lazy list may unmount a row on scroll or after a sibling is submitted.
// Drafts belong only to this open pane and the exact acknowledgment stage.
WidgetBuilder _notices(_DeveloperAppsState page, String appId) {
  final drafts = <(String, DeletionNoticeAcknowledgement), String>{};
  return (_) => Pages<DeletionNotice>(
    (cursor) async {
      final notices = await page.api.listDeveloperAppDeletionNotices(
        cancelToken: page.requests.cancelToken,
        id: appId,
        cursor: cursor,
        limit: 20,
      );
      return (items: notices.items, next: notices.nextCursor);
    },
    (notice, _) => _Notice(page, notice, drafts, key: ValueKey(notice.id)),
    emptyKey: 'openPlatform.notices.empty',
  );
}

class _Notice extends StatelessWidget {
  const _Notice(this.page, this.item, this.drafts, {super.key});
  final _DeveloperAppsState page;
  final DeletionNotice item;
  final Map<(String, DeletionNoticeAcknowledgement), String> drafts;

  (String, DeletionNoticeAcknowledgement) get stage =>
      (item.id, item.acknowledgement);
  String get note => drafts[stage] ?? '';

  void acknowledge(_Acknowledgement acknowledgement) {
    final api = page.api;
    final body = AcknowledgeNoticeBody(
      acknowledgement: acknowledgement,
      ackNote: note.trim().isEmpty ? null : note.trim(),
    );
    unawaited(
      page.submit(
        (_) => api.acknowledgeDeveloperAppDeletionNotice(
          cancelToken: page.requests.cancelToken,
          id: item.appId,
          noticeId: item.id,
          body: body,
        ),
        null,
        replay: false,
        success: (_) => drafts.remove(stage),
      ),
    );
  }

  @override
  Widget build(BuildContext c) {
    final transitions = _transitions(item.acknowledgement);
    return ShCard(
      StackList([
        Text(
          c.tr('openPlatform.notices.${item.acknowledgement.value}'),
          style: Theme.of(c).textTheme.titleMedium,
        ),
        Text(c.date(item.createdAt)),
        Text(item.reason),
        SelectableText(item.userRef, textDirection: TextDirection.ltr),
        Wrap(
          spacing: ShSharedTokens.spaceItem,
          children: [
            for (final scope in item.scopes)
              Chip(label: Text(_translated(c, 'scopes', scope))),
          ],
        ),
        if (item.acknowledgedAt != null) Text(c.date(item.acknowledgedAt!)),
        if (item.ackNote.isNotEmpty) Text(item.ackNote),
        if (transitions.isNotEmpty) ...[
          _field(
            c,
            'openPlatform.notices.note',
            note,
            (v) => drafts[stage] = v,
            locked: page.locked,
            length: 500,
          ),
          Wrap(
            children: [
              for (final next in transitions)
                TextButton(
                  onPressed: page.locked ? null : () => acknowledge(next),
                  child: Text(c.tr('openPlatform.notices.${next.value}')),
                ),
            ],
          ),
        ],
      ]),
    );
  }
}
