import '../../core/ui.dart';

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
              params: {'slug': slug},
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
  return Load(
    s.api.myProfile,
    (p, reload) => _ProfileForm(p, reload, key: ObjectKey(p)),
  );
}

class _ProfileForm extends StatefulWidget {
  const _ProfileForm(this.initial, this.reload, {super.key});

  final Profile initial;
  final VoidCallback reload;

  @override
  State<_ProfileForm> createState() => _ProfileFormState();
}

class _ProfileFormState extends State<_ProfileForm> {
  late Profile p = widget.initial;

  @override
  Widget build(BuildContext c) {
    final s = c.session;
    final reload = widget.reload;
    final initialAvatar =
        (p.avatarAssetId?.isNotEmpty ?? false) || p.avatarUrl.startsWith('/')
        ? ''
        : p.avatarUrl;
    var name = p.displayName,
        bio = p.bio,
        username = p.username,
        avatar = initialAvatar;
    var showAvatar = p.privacySettings.showAvatar,
        showSchool = p.privacySettings.showSchool,
        showBio = p.privacySettings.showBio,
        showBadge = p.privacySettings.showBadge,
        showDepartment = p.privacySettings.showDepartment,
        showGrade = p.privacySettings.showGrade,
        showReviews = p.privacySettings.showReviews,
        showResources = p.privacySettings.showResources;
    var gcSchool = p.groupCardConsent.school,
        gcGrade = p.groupCardConsent.grade,
        gcDepartment = p.groupCardConsent.department,
        gcName = p.groupCardConsent.name,
        gcStudentId = p.groupCardConsent.studentId,
        gcGender = p.groupCardConsent.gender,
        gcNickname = p.groupCardConsent.nickname;
    return StatefulBuilder(
      key: ValueKey(p.profileRevision),
      builder: (context, set) => StackList([
        if (c.param('tab') != 'closure') ...[
          Input(c.tr('auth.username'), (v) => username = v, initial: username),
          Input(c.tr('profile.name'), (v) => name = v, initial: name),
          Input(c.tr('profile.avatar'), (v) => avatar = v, initial: avatar),
          Input(
            c.tr('profile.bio'),
            (v) => bio = v,
            multiline: true,
            initial: bio,
          ),
          Text(c.tr('privacy.title'), style: Theme.of(c).textTheme.titleLarge),
          SwitchListTile(
            value: showAvatar,
            onChanged: (v) => set(() => showAvatar = v),
            title: Text(c.tr('profile.show_avatar')),
          ),
          SwitchListTile(
            value: showSchool,
            onChanged: (v) => set(() => showSchool = v),
            title: Text(c.tr('profile.show_school')),
          ),
          SwitchListTile(
            value: showBio,
            onChanged: (v) => set(() => showBio = v),
            title: Text(c.tr('profile.show_bio')),
          ),
          SwitchListTile(
            value: showBadge,
            onChanged: (v) => set(() => showBadge = v),
            title: Text(c.tr('profile.show_badge')),
          ),
          SwitchListTile(
            value: showDepartment,
            onChanged: (v) => set(() => showDepartment = v),
            title: Text(c.tr('profile.show_department')),
          ),
          SwitchListTile(
            value: showGrade,
            onChanged: (v) => set(() => showGrade = v),
            title: Text(c.tr('profile.show_grade')),
          ),
          SwitchListTile(
            value: showReviews,
            onChanged: (v) => set(() => showReviews = v),
            title: Text(c.tr('profile.show_reviews')),
          ),
          SwitchListTile(
            value: showResources,
            onChanged: (v) => set(() => showResources = v),
            title: Text(c.tr('profile.show_resources')),
          ),
          Text(
            c.tr('privacy.groupCardTitle'),
            style: Theme.of(c).textTheme.titleMedium,
          ),
          SwitchListTile(
            value: gcSchool,
            onChanged: (v) => set(() => gcSchool = v),
            title: Text(c.tr('privacy.groupCard.school')),
          ),
          SwitchListTile(
            value: gcGrade,
            onChanged: (v) => set(() => gcGrade = v),
            title: Text(c.tr('privacy.groupCard.grade')),
          ),
          SwitchListTile(
            value: gcDepartment,
            onChanged: (v) => set(() => gcDepartment = v),
            title: Text(c.tr('privacy.groupCard.department')),
          ),
          SwitchListTile(
            value: gcName,
            onChanged: (v) => set(() => gcName = v),
            title: Text(c.tr('privacy.groupCard.name')),
          ),
          SwitchListTile(
            value: gcStudentId,
            onChanged: (v) => set(() => gcStudentId = v),
            title: Text(c.tr('privacy.groupCard.student_id')),
          ),
          SwitchListTile(
            value: gcGender,
            onChanged: (v) => set(() => gcGender = v),
            title: Text(c.tr('privacy.groupCard.gender')),
          ),
          SwitchListTile(
            value: gcNickname,
            onChanged: (v) => set(() => gcNickname = v),
            title: Text(c.tr('privacy.groupCard.nickname')),
          ),
          Run(c.tr('profile.save'), () async {
            final trimmedAvatar = avatar.trim();
            final Profile updated;
            try {
              updated = await s.api.updateProfile(
                body: ProfileInputBody(
                  expectedRevision: p.profileRevision,
                  username: username != p.username ? username : null,
                  displayName: name,
                  bio: bio,
                  avatarUrl: trimmedAvatar != initialAvatar
                      ? trimmedAvatar
                      : null,
                  preferredLocale: ProfileInputBodyPreferredLocale.fromJson(
                    s.http.locale,
                  ),
                  privacySettings: PrivacyPatch(
                    showAvatar: showAvatar,
                    showSchool: showSchool,
                    showBio: showBio,
                    showBadge: showBadge,
                    showDepartment: showDepartment,
                    showGrade: showGrade,
                    showReviews: showReviews,
                    showResources: showResources,
                  ),
                  groupCardConsent: GroupCardConsentPatch(
                    school: gcSchool,
                    grade: gcGrade,
                    department: gcDepartment,
                    name: gcName,
                    studentId: gcStudentId,
                    gender: gcGender,
                    nickname: gcNickname,
                  ),
                ),
              );
            } catch (error) {
              if (statusOf(error) != 409) rethrow;
              if (c.mounted) {
                c.toast('error.conflict');
                reload();
              }
              return;
            }
            if (!mounted) return;
            setState(() => p = updated);
            await s.recheck();
            if (c.mounted) c.toast('profile.saved');
          }, filled: true),
          const Divider(),
        ],
        Text(c.tr('security.closure.hint')),
        if (p.closureEffectiveAt case final time?) ...[
          Text(c.date(time)),
          Run(c.tr('security.closure.cancel'), () async {
            await s.api.cancelClosure();
            await s.recheck();
            reload();
          }),
        ] else
          Run(c.tr('security.closure.request'), () async {
            final phrase = c.tr('security.closure.phrase');
            if (await prompt(
                      c,
                      c.tr('security.closure.typeToConfirm', {
                        'phrase': phrase,
                      }),
                    ) !=
                    phrase ||
                !c.mounted) {
              return;
            }
            await s.api.requestClosure();
            await s.recheck();
            reload();
          }),
        Run(c.tr('auth.logout'), s.logout),
      ]),
    );
  }
}

Widget devices(BuildContext c) {
  final s = c.session;
  return Load(
    s.api.listMySessions,
    (rows, reload) => StackList([
      for (final device in rows ?? <DeviceSession>[])
        Tile(
          device.deviceLabel.isEmpty
              ? c.tr('devices.${device.clientKind.value}')
              : device.deviceLabel,
          caption: c.date(device.createdAt),
          actions: [
            if (device.current)
              Text(c.tr('devices.current'))
            else
              Run(c.tr('devices.revoke'), () async {
                if (await confirm(c, 'devices.confirmOne') && c.mounted) {
                  await s.api.revokeMySession(id: device.id);
                  reload();
                }
              }),
          ],
        ),
      Run(c.tr('devices.others'), () async {
        if (await confirm(c, 'devices.confirmOthers') && c.mounted) {
          await s.api.revokeOtherSessions();
          reload();
        }
      }),
    ]),
  );
}
