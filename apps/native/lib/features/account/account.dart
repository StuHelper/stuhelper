import 'dart:async';

import '../../core/ui.dart';
import 'public_profile.dart';

export 'public_profile.dart' show publicProfile;

Widget settings(BuildContext c) {
  final s = c.session;
  Widget section(String key, List<Widget> rows) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      ShSectionHeader(c.tr(key)),
      ShCard(Column(children: rows), inset: 4),
    ],
  );
  return Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      if (s.member)
        section('security.title', [
          c.routeRow(
            'profile',
            Icons.person_outline,
            label: c.tr('me.profilePrivacy'),
          ),
          c.routeRow('devices', Icons.devices_outlined),
          if (c.allowed('grants'))
            c.routeRow('grants', Icons.verified_user_outlined),
          for (final e in c.entries(MobileSlot.settingsSections)) c.slotRow(e),
          c.routeRow(
            'profile',
            Icons.person_remove_outlined,
            label: c.tr(
              s.closing
                  ? 'security.closure.cancel'
                  : 'security.closure.request',
            ),
            params: {'tab': 'closure'},
          ),
        ])
      else
        ShCard(c.routeRow('auth', Icons.login), inset: 0),
      section('me.appearanceLanguage', [
        Padding(
          padding: const EdgeInsets.all(6),
          child: Choice(
            c.tr('common.language'),
            s.locale.value,
            nativeLanguageNames,
            s.language,
          ),
        ),
        Padding(
          padding: const EdgeInsets.all(6),
          child: Choice(c.tr('account.menu.appearance'), s.theme.value, {
            ThemeMode.light: c.tr('account.menu.themeLight'),
            ThemeMode.dark: c.tr('account.menu.themeDark'),
            ThemeMode.system: c.tr('account.menu.themeSystem'),
          }, (v) => s.theme.value = v),
        ),
      ]),
      if (c.allowed('notifications'))
        ShCard(
          c.routeRow(
            'notifications',
            Icons.notifications_outlined,
            label: c.tr('notifications.preferences.title'),
            params: {'tab': 'preferences'},
          ),
          inset: 0,
        ),
      if (c.enabled('legalReading'))
        section('me.legalPrivacy', [
          for (final slug in ['terms', 'privacy'])
            c.routeRow(
              'legalReading',
              Icons.article_outlined,
              label: c.tr('consent.documents.$slug'),
              params: {'slug': slug, 'tab': 'status'},
            ),
          if (s.member)
            c.routeRow(
              'consent',
              Icons.done_all,
              label: c.tr('privacy.agreements'),
              params: {'tab': 'agreements'},
            ),
        ]),
      if (c.allowed('feedback'))
        ShCard(
          c.routeRow(
            'feedback',
            Icons.help_outline,
            label: c.tr('me.helpFeedback'),
          ),
          inset: 0,
        ),
      if (c.allowed('developerApps'))
        ShCard(c.routeRow('developerApps', Icons.code), inset: 0),
      if (s.member) Run(c.tr('auth.logout'), s.logout),
    ],
  );
}

Widget profile(BuildContext c) {
  final s = c.session;
  return ValueListenableBuilder(
    valueListenable: s.foreground,
    builder: (context, foreground, _) => !foreground || !s.member
        ? const SizedBox.shrink()
        : Load(
            s.api.myProfile,
            (p, reload) => _ProfileForm(p, reload, key: ObjectKey(p)),
            protectedContent: true,
          ),
  );
}

class _ProfileForm extends StatefulWidget {
  const _ProfileForm(this.initial, this.reload, {super.key});
  final Profile initial;
  final VoidCallback reload;

  @override
  State<_ProfileForm> createState() => _ProfileFormState();
}

Map<String, String> _fields(Profile p) => {
  'username': p.username,
  'display_name': p.displayName,
  'avatar_url':
      (p.avatarAssetId?.isNotEmpty ?? false) || p.avatarUrl.startsWith('/')
      ? ''
      : p.avatarUrl,
  'bio': p.bio,
  'preferred_school': p.preferredSchool,
  'preferred_locale': p.preferredLocale,
};

class _ProfileFormState extends State<_ProfileForm> {
  late final s = context.session;
  late final epoch = s.sessionEpoch;
  late final generation = s.sensitive.value;
  late Profile p = widget.initial;
  late final draft = _fields(p);
  bool busy = false, preview = false, closing = false, acknowledge = false;
  String phrase = '';
  double? progress;
  PreviewCancellation? uploadRequest;

  @override
  void dispose() {
    uploadRequest?.cancel();
    super.dispose();
  }

  bool get active =>
      mounted &&
      s.member &&
      epoch == s.sessionEpoch &&
      generation == s.sensitive.value &&
      s.foreground.value;

  Map<String, String> get changes {
    final current = _fields(p);
    final changed = <String, String>{};
    for (final e in draft.entries) {
      final value = e.key == 'bio' ? e.value : e.value.trim();
      if (current[e.key] != value) changed[e.key] = value;
    }
    return changed;
  }

  void apply(Profile next, {required bool keepDraft}) {
    final edits = keepDraft ? changes : <String, String>{};
    setState(() {
      draft
        ..addAll(_fields(next))
        ..addAll(edits);
      p = next;
      preview = false;
    });
  }

  Future<void> perform(Future<void> Function() action) async {
    if (busy || !active) return;
    setState(() => busy = true);
    try {
      await action();
    } catch (error) {
      if (mounted && active && (uploadRequest?.active ?? true)) {
        context.toast(problemKey(error));
      }
    } finally {
      if (mounted) {
        setState(() {
          busy = false;
          progress = null;
          uploadRequest = null;
        });
      }
    }
  }

  Future<void> patch(ProfileInputBody body, {bool keepDraft = true}) async {
    if (!active || s.closing || p.closureEffectiveAt != null) return;
    final Profile next;
    try {
      next = await s.api.updateProfile(body: body);
    } catch (error) {
      if (!mounted || !active) return;
      if (statusOf(error) == 429 && body.username != null) {
        context.toast('profile.cooldown');
        return;
      }
      if (statusOf(error) != 409) rethrow;
      final latest = await s.api.myProfile();
      if (!mounted || !active) return;
      apply(latest, keepDraft: true);
      context.toast(
        body.username != null && latest.profileRevision == body.expectedRevision
            ? 'profile.taken'
            : 'error.conflict',
      );
      return;
    }
    if (!mounted || !active) return;
    apply(next, keepDraft: keepDraft);
    context.toast('profile.saved');
    if (body.username != null || body.displayName != null) await s.recheck();
  }

  Future<void> save() async {
    final edit = changes;
    final avatar = edit['avatar_url'] ?? '';
    final uri = Uri.tryParse(avatar);
    if (!usernamePattern.hasMatch(draft['username']!.trim()) ||
        draft['display_name']!.trim().isEmpty ||
        draft['display_name']!.trim().runes.length > 80 ||
        draft['bio']!.runes.length > 500 ||
        draft['preferred_school']!.trim().runes.length > 100 ||
        avatar.isNotEmpty &&
            (uri == null ||
                !avatar.startsWith('https://') ||
                uri.host.isEmpty ||
                uri.userInfo.isNotEmpty ||
                uri.hasFragment ||
                avatar.length > 1024 ||
                RegExp(r'\s').hasMatch(avatar))) {
      throw const FormatException();
    }
    await patch(
      ProfileInputBody(
        expectedRevision: p.profileRevision,
        username: edit['username'],
        displayName: edit['display_name'],
        avatarUrl: edit['avatar_url'],
        bio: edit['bio'],
        preferredSchool: edit['preferred_school'],
        preferredLocale: edit['preferred_locale'] == null
            ? null
            : ProfileInputBodyPreferredLocale.fromJson(
                edit['preferred_locale'],
              ),
      ),
      keepDraft: false,
    );
  }

  Future<void> upload() async {
    if (!s.capabilities.contains('media')) return;
    final school = s.schoolEpoch;
    final file = await s.picker.pick(image: true);
    if (!mounted || file == null || !active || s.schoolEpoch != school) return;
    if (file.size <= 0 || file.size > 5 << 20) {
      context.toast('error.payload_too_large');
      return;
    }
    final request = uploadRequest = PreviewCancellation();
    setState(() => progress = 0);
    final id = await s.http.upload(
      file,
      CreateUploadBodyPurpose.profileAvatar,
      schoolSlug: '',
      cancellation: request,
      progress: (n) {
        if (active && request.active) setState(() => progress = n / file.size);
      },
    );
    if (!active || !request.active || s.schoolEpoch != school) return;
    await patch(
      ProfileInputBody(expectedRevision: p.profileRevision, avatarAssetId: id),
    );
  }

  Future<void> closure(bool cancel) async {
    if (cancel) {
      if (!await confirm(context, 'security.closure.cancel') || !active) return;
      await s.api.cancelClosure();
    } else {
      if (!closing ||
          !acknowledge ||
          phrase.trim() != context.tr('security.closure.phrase')) {
        return;
      }
      await s.api.requestClosure();
    }
    if (!mounted || !active) return;
    context.toast(
      cancel ? 'security.closure.cancelled' : 'security.closure.requested',
    );
    await s.recheck();
    if (active) widget.reload();
  }

  Widget input(String key, String label, {bool multiline = false}) => Input(
    context.tr(label),
    (value) => setState(() => draft[key] = value),
    key: ValueKey((key, p.profileRevision)),
    initial: draft[key]!,
    multiline: multiline,
  );

  Widget toggle(String key, bool value, {bool card = false}) => SwitchListTile(
    value: value,
    onChanged: busy
        ? null
        : (v) => perform(
            () => patch(
              ProfileInputBody(
                expectedRevision: p.profileRevision,
                groupCardConsent: card
                    ? GroupCardConsentPatch.fromJson({key: v})
                    : null,
                privacySettings: card ? null : PrivacyPatch.fromJson({key: v}),
              ),
            ),
          ),
    title: Text(context.tr(card ? 'privacy.groupCard.$key' : 'profile.$key')),
  );

  @override
  Widget build(BuildContext c) {
    final accountOnly =
        c.param('tab') == 'closure' ||
        c.param('section') == 'account' ||
        c.param('section') == 'closure' ||
        c.param('tab') == 'account';
    final schools = {
      for (final school in s.schools)
        if (school.status == 'active') school.slug: school.name,
    };
    final dirty = changes.isNotEmpty;
    final canEdit = !accountOnly && p.closureEffectiveAt == null && !s.closing;
    final nameState = p.displayNameReviewState.value;
    final avatarState = p.avatarReviewState.value;
    final canClear =
        p.avatarUrl.isNotEmpty ||
        p.avatarAssetId != null ||
        p.pendingAvatarAssetId != null;
    final school = draft['preferred_school']!;
    final confirmation = c.tr('security.closure.phrase');
    return PopScope(
      canPop: !dirty && !busy,
      onPopInvokedWithResult: (popped, _) async {
        if (popped || busy || !dirty) return;
        if (await confirm(c, 'common.leaveUnsaved') &&
            c.mounted &&
            c.canPop()) {
          c.pop();
        }
      },
      child: StackList([
        if (canEdit) ...[
          Row(
            children: [
              ProfileAvatar(
                username: p.username,
                name: p.displayName,
                url: p.avatarUrl,
                revision: p.avatarAssetId,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TextButton(
                  onPressed: busy
                      ? null
                      : () =>
                            c.visit('publicProfile', {'username': p.username}),
                  child: Text(
                    '@${p.username}',
                    textDirection: TextDirection.ltr,
                  ),
                ),
              ),
            ],
          ),
          Text(
            c.tr(dirty ? 'profile.previewSavedOnly' : 'profile.previewHint'),
          ),
          OutlinedButton.icon(
            icon: Icon(preview ? Icons.close : Icons.visibility_outlined),
            onPressed: busy ? null : () => setState(() => preview = !preview),
            label: Text(c.tr(preview ? 'common.close' : 'profile.preview')),
          ),
          if (preview) PublicProfileCard(p.username, preview: true),
          AbsorbPointer(
            absorbing: busy,
            child: StackList([
              input('username', 'auth.username'),
              if (p.usernameChangedAt case final changed?)
                Text(c.tr('profile.changed', {'time': c.date(changed)})),
              input('display_name', 'profile.name'),
              if (nameState.isNotEmpty)
                Text(c.tr('profile.reviewState.$nameState')),
              if (p.pendingDisplayName case final name?) Text(name),
              Wrap(
                children: [
                  if (s.capabilities.contains('media'))
                    Run(
                      c.tr('profile.uploadAvatar'),
                      busy ? null : () => perform(upload),
                    ),
                  if (canClear)
                    Run(
                      c.tr('profile.clearAvatar'),
                      busy
                          ? null
                          : () => perform(
                              () => patch(
                                ProfileInputBody(
                                  expectedRevision: p.profileRevision,
                                  clearAvatar: true,
                                ),
                              ),
                            ),
                    ),
                ],
              ),
              if (progress != null) LinearProgressIndicator(value: progress),
              if (avatarState.isNotEmpty)
                Text(c.tr('profile.reviewState.$avatarState')),
              input('avatar_url', 'profile.avatar'),
              input('bio', 'profile.bio', multiline: true),
              Choice<String>(
                c.tr('profile.school'),
                schools.containsKey(school) ? school : '',
                {'': c.tr('profile.otherSchool'), ...schools},
                (value) => setState(() => draft['preferred_school'] = value),
              ),
              if (!schools.containsKey(school))
                input('preferred_school', 'profile.otherSchool'),
              Choice<String>(
                c.tr('profile.locale'),
                draft['preferred_locale'],
                {
                  for (final entry in nativeLanguageNames.entries)
                    entry.key.toLanguageTag(): entry.value,
                },
                (value) => setState(() => draft['preferred_locale'] = value),
              ),
            ]),
          ),
          if (progress != null)
            TextButton(
              onPressed: uploadRequest?.cancel,
              child: Text(c.tr('common.cancel')),
            ),
          if (dirty) Text(c.tr('profile.unsaved')),
          Run(
            c.tr('profile.save'),
            busy ? null : () => perform(save),
            filled: true,
          ),
          ShSectionHeader(c.tr('profile.privacy')),
          Text(c.tr('profile.visibilityHint')),
          for (final field in p.privacySettings.toJson().entries)
            toggle(field.key, field.value as bool),
          ShSectionHeader(c.tr('privacy.groupCardTitle')),
          Text(c.tr('privacy.groupCardHint')),
          for (final field in p.groupCardConsent.toJson().entries)
            toggle(field.key, field.value as bool, card: true),
          const Divider(),
        ] else ...[
          ShSectionHeader(c.tr('security.title')),
          Text('@${p.username}', textDirection: TextDirection.ltr),
          c.routeRow('devices', Icons.devices_outlined),
          if (c.allowed('grants'))
            c.routeRow('grants', Icons.verified_user_outlined),
        ],
        ShSectionHeader(c.tr('security.closure.title')),
        Text(c.tr('security.closure.hint')),
        if (p.closureEffectiveAt case final time?) ...[
          Text(c.tr('profile.effective', {'time': c.date(time)})),
          Run(
            c.tr('security.closure.cancel'),
            busy ? null : () => perform(() => closure(true)),
          ),
        ] else if (!closing)
          TextButton(
            onPressed: busy ? null : () => setState(() => closing = true),
            child: Text(c.tr('security.closure.request')),
          )
        else ...[
          Text(c.tr('profile.grace')),
          CheckboxListTile(
            value: acknowledge,
            onChanged: busy
                ? null
                : (v) => setState(() => acknowledge = v == true),
            title: Text(c.tr('security.closure.scope')),
          ),
          Input(
            c.tr('security.closure.typeToConfirm', {'phrase': confirmation}),
            (value) => setState(() => phrase = value),
          ),
          Run(
            c.tr('security.closure.submit'),
            busy || !acknowledge || phrase.trim() != confirmation
                ? null
                : () => perform(() => closure(false)),
          ),
          TextButton(
            onPressed: busy
                ? null
                : () => setState(() {
                    closing = acknowledge = false;
                    phrase = '';
                  }),
            child: Text(c.tr('common.cancel')),
          ),
        ],
        Run(c.tr('auth.logout'), busy ? null : s.logout),
      ]),
    );
  }
}

Widget devices(BuildContext c) {
  final s = c.session;
  return ValueListenableBuilder(
    valueListenable: s.foreground,
    builder: (context, foreground, _) {
      if (!foreground || !s.member || !TickerMode.valuesOf(context).enabled) {
        return const SizedBox.shrink();
      }
      return Load(
        () => s.api.listMySessions(extra: NoStoreReceipt().extra),
        (rows, reload) => _Devices(rows ?? const [], reload),
        protectedContent: true,
      );
    },
  );
}

class _Devices extends StatefulWidget {
  const _Devices(this.rows, this.reload);
  final List<DeviceSession> rows;
  final VoidCallback reload;

  @override
  State<_Devices> createState() => _DevicesState();
}

class _DevicesState extends State<_Devices> {
  late final s = context.session;
  late final owner = s.user?.id;
  late final epoch = s.sessionEpoch;
  Timer? expiry;
  String? code;
  int generation = 0;
  int visibleCount = 20;
  bool busy = false;
  bool get active =>
      mounted &&
      s.member &&
      s.foreground.value &&
      s.user?.id == owner &&
      epoch == s.sessionEpoch;
  bool get wechat =>
      active && !s.closing && s.capabilities.contains('auth.wechat_mp');

  @override
  void initState() {
    super.initState();
    s.sensitive.addListener(forget);
    s.navigation.addListener(recheck);
  }

  void recheck() {
    if (!wechat) forget();
    if (mounted) setState(() {});
  }

  void forget() {
    generation++;
    expiry?.cancel();
    expiry = null;
    if (mounted && code != null) setState(() => code = null);
  }

  @override
  void dispose() {
    s.sensitive.removeListener(forget);
    s.navigation.removeListener(recheck);
    expiry?.cancel();
    super.dispose();
  }

  Future<void> run({bool bind = false, String? id}) async {
    if (busy || !active) return;
    forget();
    final ticket = generation;
    setState(() => busy = true);
    try {
      if (bind) {
        if (!wechat) return;
        final data = await s.api.createWechatBindCode(
          extra: NoStoreReceipt().extra,
        );
        if (!mounted ||
            !wechat ||
            ticket != generation ||
            ModalRoute.isCurrentOf(context) == false) {
          return;
        }
        if (data.bindCode.isEmpty || data.expiresIn <= 0) {
          throw const FormatException();
        }
        setState(() => code = data.bindCode);
        expiry = Timer(Duration(seconds: data.expiresIn), forget);
        return;
      }
      if (!widget.rows.any(
        (row) => !row.current && (id == null || row.id == id),
      )) {
        return;
      }
      if (!await confirm(
            context,
            id == null ? 'devices.confirmOthers' : 'devices.confirmOne',
          ) ||
          !active ||
          ticket != generation) {
        return;
      }
      if (id == null) {
        await s.api.revokeOtherSessions();
      } else {
        await s.api.revokeMySession(id: id);
      }
      if (active && ticket == generation) widget.reload();
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext c) => StackList([
    if (wechat)
      ShCard(
        StackList([
          Run(c.tr('devices.bind'), busy ? null : () => run(bind: true)),
          if (code != null) ...[
            Text(c.tr('devices.hint')),
            Text(
              code!,
              textDirection: TextDirection.ltr,
              style: Theme.of(c).textTheme.titleLarge,
            ),
          ],
        ]),
      ),
    for (final d in widget.rows.take(visibleCount))
      Tile(
        [
          if (d.deviceLabel.isNotEmpty) d.deviceLabel,
          c.tr('devices.${d.clientKind.value}'),
        ].join(' · '),
        caption: [c.date(d.createdAt), c.date(d.expiresAt)].join(' – '),
        actions: [
          if (d.current)
            Text(c.tr('devices.current'))
          else
            Run(c.tr('devices.revoke'), busy ? null : () => run(id: d.id)),
        ],
      ),
    if (widget.rows.length > visibleCount)
      OutlinedButton(
        onPressed: busy ? null : () => setState(() => visibleCount += 20),
        child: Text(c.tr('common.loadMore')),
      ),
    if (widget.rows.any((d) => !d.current))
      Run(c.tr('devices.others'), busy ? null : () => run()),
  ]);
}
