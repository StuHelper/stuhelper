part of 'grants.dart';

// Parse with Dart's URI implementation. Only the public/native authorization
// flow may use the HTTP loopback exception. Never pass a raw link to the OS.
Uri? _webUri(String raw, {bool allowLoopback = false, bool homepage = false}) {
  if (RegExp(
    r'[\s\\<>\x00-\x1f\x7f-\x9f]|%0[ad]|%(?![a-f0-9]{2})',
    caseSensitive: false,
  ).hasMatch(raw)) {
    return null;
  }
  final uri = Uri.tryParse(raw);
  if (uri == null ||
      uri.host.isEmpty ||
      uri.userInfo.isNotEmpty ||
      !homepage && uri.hasFragment ||
      uri.port < 1 ||
      uri.port > 65535) {
    return null;
  }
  final authority = raw.split(RegExp('[/?#]')).elementAtOrNull(2) ?? '';
  if (authority.isEmpty ||
      authority.contains('@') ||
      authority.contains('%') ||
      authority.endsWith(':')) {
    return null;
  }
  if (uri.scheme == 'https') return uri;
  if (!allowLoopback || uri.scheme != 'http') return null;
  if (uri.host == 'localhost' || uri.host == '::1') return uri;
  try {
    final ip = Uri.parseIPv4Address(uri.host);
    if (ip.first == 127 && ip.join('.') == uri.host) return uri;
  } on FormatException {
    return null;
  }
  return null;
}

class _AuthorizationRequest {
  const _AuthorizationRequest(
    this.clientId,
    this.redirect,
    this.scope,
    this.state,
    this.challenge,
  );

  final String clientId, redirect, scope, state, challenge;

  static _AuthorizationRequest? parse(Uri? uri) {
    if (uri == null || uri.hasFragment) return null;
    try {
      final query = uri.queryParametersAll;
      if (query.values.any((v) => v.length != 1)) return null;
      String field(String key) => query[key]?.single.trim() ?? '';
      final clientId = field('client_id');
      final redirect = field('redirect_uri');
      final scope = field('scope');
      // State is opaque. In particular, whitespace is part of its value.
      final state = query['state']?.single ?? '';
      final challenge = field('code_challenge');
      if (clientId.length < 8 ||
          clientId.length > 80 ||
          redirect.length < 8 ||
          redirect.length > 512 ||
          _webUri(redirect, allowLoopback: true) == null ||
          field('response_type') != 'code' ||
          scope.isEmpty ||
          scope.length > 256 ||
          state.runes.length < 8 ||
          state.runes.length > 256 ||
          !RegExp(r'^[A-Za-z0-9_-]{43,128}$').hasMatch(challenge) ||
          field('code_challenge_method') != 'S256') {
        return null;
      }
      return _AuthorizationRequest(clientId, redirect, scope, state, challenge);
    } on FormatException {
      return null;
    }
  }

  Future<AuthorizePreview> preview(
    ApiClient api,
    PreviewCancellation operation,
  ) => api.previewOAuthAuthorize(
    cancelToken: operation.cancelToken,
    clientId: clientId,
    redirectUri: redirect,
    responseType: PreviewOAuthAuthorizeResponseType.code,
    scope: scope,
    state: state,
    codeChallenge: challenge,
    codeChallengeMethod: PreviewOAuthAuthorizeCodeChallengeMethod.s256,
  );

  bool matches(AuthorizePreview result) {
    final requested = scope.split(' ').where((s) => s.isNotEmpty).toSet();
    return result.clientId == clientId &&
        result.redirectUri == redirect &&
        result.state == state &&
        result.requestedScopes.isNotEmpty &&
        result.requestedScopes.length <= 16 &&
        result.requestedScopes.length == requested.length &&
        result.requestedScopes.toSet().containsAll(requested);
  }

  AuthorizeDecisionBody body(bool approve, Set<String> selected) =>
      AuthorizeDecisionBody(
        clientId: clientId,
        redirectUri: redirect,
        responseType: AuthorizeDecisionBodyResponseType.code,
        scope: scope,
        state: state,
        codeChallenge: challenge,
        codeChallengeMethod: AuthorizeDecisionBodyCodeChallengeMethod.s256,
        decision: approve
            ? AuthorizeDecisionBodyDecision.approve
            : AuthorizeDecisionBodyDecision.deny,
        grantedScopes: approve ? selected.toList() : null,
      );

  Uri? callback(String raw, bool approve) {
    final expected = Uri.parse(redirect);
    final actual = _webUri(raw, allowLoopback: true);
    if (actual == null ||
        actual.origin != expected.origin ||
        actual.path != expected.path) {
      return null;
    }
    try {
      final query = actual.queryParametersAll;
      if (query.keys.any(
        const {'access_token', 'refresh_token', 'id_token'}.contains,
      )) {
        return null;
      }
      for (final original in expected.queryParametersAll.entries) {
        if (!listEquals(query[original.key], original.value)) return null;
      }
      if (!listEquals(query['state'], [state])) return null;
      if (approve) {
        final codes = query['code'];
        if (query.containsKey('error') ||
            codes == null ||
            codes.length != 1 ||
            codes.single.isEmpty) {
          return null;
        }
      } else if (query.containsKey('code') ||
          !listEquals(query['error'], const ['access_denied'])) {
        return null;
      }
      return actual;
    } on FormatException {
      return null;
    }
  }
}

class _Authorization extends StatefulWidget {
  const _Authorization({this.request});
  final Uri? request;

  @override
  State<_Authorization> createState() => _AuthorizationState();
}

class _AuthorizationState extends State<_Authorization> {
  late _AuthorizationRequest? request = _AuthorizationRequest.parse(
    widget.request,
  );
  late bool invalid = widget.request?.hasQuery == true && request == null;
  String link = '';
  String? terminal;
  final preview = PreviewCancellation();

  @override
  void dispose() {
    preview.cancel();
    request = null;
    link = '';
    super.dispose();
  }

  void review() {
    final uri = _webUri(link.trim(), allowLoopback: true);
    final parsed =
        uri != null &&
            uri.origin == context.session.origin &&
            uri.path == '/oauth/authorize'
        ? _AuthorizationRequest.parse(uri)
        : null;
    setState(() {
      invalid = parsed == null;
      request = parsed;
      if (parsed != null) link = '';
    });
  }

  void finish(String message) => setState(() {
    request = null;
    terminal = message;
  });

  @override
  Widget build(BuildContext c) {
    if (terminal != null) {
      return StackList([
        if (terminal!.isNotEmpty) Text(c.tr(terminal!)),
        c.routeRow('grants', Icons.verified_user_outlined),
      ]);
    }
    final q = request;
    if (q == null) {
      return StackList([
        if (invalid) Text(c.tr('openPlatform.authorize.invalidParams')),
        TextFormField(
          decoration: InputDecoration(
            labelText: c.tr('openPlatform.authorize.paste'),
          ),
          enableSuggestions: false,
          autocorrect: false,
          keyboardType: TextInputType.url,
          textDirection: TextDirection.ltr,
          onChanged: (value) => link = value,
          onFieldSubmitted: (_) => review(),
        ),
        FilledButton(
          onPressed: review,
          child: Text(c.tr('openPlatform.authorize.preview')),
        ),
      ]);
    }
    return Load(
      () => q.preview(c.session.api, preview),
      (preview, _) => q.matches(preview)
          ? _Consent(q, preview, finish)
          : Text(c.tr('openPlatform.authorize.invalidParams')),
    );
  }
}

class _Consent extends StatefulWidget {
  const _Consent(this.request, this.preview, this.finish);
  final _AuthorizationRequest request;
  final AuthorizePreview preview;
  final ValueChanged<String> finish;

  @override
  State<_Consent> createState() => _ConsentState();
}

class _ConsentState extends State<_Consent> {
  late final selected = widget.preview.requestedScopes.toSet();
  bool busy = false;
  String? errorKey;
  final decision = PreviewCancellation();

  @override
  void dispose() {
    decision.cancel();
    super.dispose();
  }

  Future<void> decide(bool approve) async {
    final session = context.session;
    if (busy ||
        !_available(context, 'oauthAuthorize') ||
        !session.foreground.value ||
        ModalRoute.of(context)?.isCurrent == false ||
        session.closing ||
        approve && selected.isEmpty) {
      return;
    }
    final request = widget.request;
    final read = session.captureRead('', widget.preview.appId, request);
    bool current() =>
        mounted &&
        _available(context, 'oauthAuthorize') &&
        !session.closing &&
        _ownsWrite(session, read) &&
        ModalRoute.of(context)?.isCurrent != false &&
        identical(widget.request, request);

    setState(() {
      busy = true;
      errorKey = null;
    });
    final AuthorizeDecisionResult result;
    try {
      final body = request.body(approve, selected);
      result = await _OpenPageState.write(
        context,
        () => session.api.decideOAuthAuthorize(
          cancelToken: decision.cancelToken,
          body: body,
        ),
      );
    } catch (error) {
      if (!current()) return;
      // A one-time challenge has no replay-safe mutation key. An unknown
      // outcome must never expose another submit action for this request.
      if (_uncertain(error)) {
        widget.finish('openPlatform.authorize.uncertainHint');
      } else {
        setState(() {
          busy = false;
          errorKey = problemKey(error);
        });
      }
      return;
    }
    if (!current()) return;
    final callback = request.callback(result.redirectTo, approve);
    if (callback == null) {
      widget.finish('openPlatform.authorize.invalidParams');
      return;
    }
    try {
      await session.browser.open(callback);
      if (current()) widget.finish('');
    } catch (_) {
      if (current()) widget.finish('openPlatform.authorize.uncertainHint');
    }
  }

  @override
  Widget build(BuildContext c) {
    final preview = widget.preview;
    return ShCard(
      StackList([
        Text(preview.name, style: Theme.of(c).textTheme.titleMedium),
        Text(preview.clientId, textDirection: TextDirection.ltr),
        if (preview.description.isNotEmpty) Text(preview.description),
        if (preview.homepageUrl.isNotEmpty)
          Text(preview.homepageUrl, textDirection: TextDirection.ltr),
        Text(
          c.tr('openPlatform.authorize.redirectNotice', {
            'uri': '\u2066${preview.redirectUri}\u2069',
          }),
        ),
        if (preview.alreadyGrantedScopes.isNotEmpty)
          Text(
            [
              c.tr('openPlatform.authorizedApps.title'),
              for (final item in preview.alreadyGrantedScopes)
                _translated(c, 'scopes', item),
            ].join('\n'),
          ),
        Text(c.tr('openPlatform.authorize.requestedScopes')),
        for (final scope in preview.requestedScopes)
          CheckboxListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(_translated(c, 'scopes', scope)),
            value: selected.contains(scope),
            onChanged: busy
                ? null
                : (checked) => setState(() {
                    if (checked == true) {
                      selected.add(scope);
                    } else {
                      selected.remove(scope);
                    }
                  }),
          ),
        if (errorKey != null) Text(c.tr(errorKey!)),
        if (busy) const LinearProgressIndicator(),
        Wrap(
          spacing: ShSharedTokens.spaceItem,
          children: [
            FilledButton(
              onPressed: busy || selected.isEmpty ? null : () => decide(true),
              child: Text(c.tr('openPlatform.authorize.approve')),
            ),
            TextButton(
              onPressed: busy ? null : () => decide(false),
              child: Text(c.tr('openPlatform.authorize.deny')),
            ),
          ],
        ),
      ]),
    );
  }
}
