import '../../core/ui.dart';

class LanguagePill extends StatelessWidget {
  const LanguagePill({super.key});
  @override
  Widget build(BuildContext c) {
    final s = c.session;
    return ValueListenableBuilder(
      valueListenable: s.locale,
      builder: (c, value, _) => TextButton.icon(
        style: TextButton.styleFrom(
          backgroundColor: const Color(0x29ffffff),
          foregroundColor: Colors.white,
          side: const BorderSide(color: Colors.white24, width: .5),
          minimumSize: const Size(0, 30),
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        ),
        onPressed: () async {
          final chosen = await ShOptionSheet.open(
            c,
            c.tr('common.language'),
            value,
            nativeLanguageNames,
          );
          if (c.mounted && chosen != null) s.language(chosen);
        },
        iconAlignment: IconAlignment.end,
        icon: const ShIcon(ShIconName.chevronDown, size: 13),
        label: Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 5,
          children: [
            const ShIcon(ShIconName.globe, size: 14),
            Text(
              nativeLanguageNames[value] ?? c.tr('common.language'),
              style: const TextStyle(fontSize: 12.5),
            ),
          ],
        ),
      ),
    );
  }
}

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});
  @override
  State<LoginScreen> createState() => _LoginState();
}

class _LoginState extends State<LoginScreen> {
  String name = '', password = '';
  bool signingIn = false;
  int revision = 0;
  late final session = context.session;

  @override
  void initState() {
    super.initState();
    session.foreground.addListener(clearPassword);
  }

  void clearPassword() {
    if (session.foreground.value) return;
    setState(() {
      password = '';
      revision++;
    });
  }

  @override
  void dispose() {
    session.foreground.removeListener(clearPassword);
    super.dispose();
  }

  Future<void> signIn(bool oidc) async {
    if (signingIn ||
        !session.foreground.value ||
        !session.capabilities.contains(oidc ? 'auth.oidc' : 'auth.local')) {
      return;
    }
    setState(() => signingIn = true);
    try {
      if (oidc) {
        await session.beginOidc();
      } else {
        await session.local(name.trim(), password);
      }
    } finally {
      if (mounted) setState(() => signingIn = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = context;
    final oidc = session.capabilities.contains('auth.oidc');
    final local = session.capabilities.contains('auth.local');
    final extra = [for (final ext in c.extensions) ?ext.loginBuilder?.call(c)];
    const shape = StadiumBorder();
    Widget signButton(bool primary) => Theme(
      data: Theme.of(c).copyWith(
        filledButtonTheme: FilledButtonThemeData(
          style: FilledButton.styleFrom(
            minimumSize: const Size(0, 44),
            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            backgroundColor: primary ? c.tokens.buttonFill : c.tokens.label,
            foregroundColor: primary
                ? c.tokens.onAccent
                : c.dark
                ? c.tokens.bg
                : Colors.white,
            shape: shape,
            textStyle: Theme.of(c).textTheme.bodyMedium
                ?.copyWith(fontSize: 15, fontWeight: FontWeight.w500),
          ),
        ),
      ),
      child: Run(
        c.tr(primary ? 'capability.auth.oidc' : 'auth.login'),
        signingIn ? null : () => signIn(primary),
        filled: true,
        prefix: primary ? ShIconName.shieldCheck : null,
      ),
    );
    return ConstrainedBox(
      constraints: BoxConstraints(
        minHeight:
            (MediaQuery.sizeOf(c).height -
                    MediaQuery.viewInsetsOf(c).bottom -
                    MediaQuery.paddingOf(c).bottom -
                    16)
                .clamp(0, double.infinity),
      ),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(
                decoration: const BoxDecoration(gradient: ShGradients.hero),
                child: SafeArea(
                  bottom: false,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Padding(
                        padding: const EdgeInsets.fromLTRB(18, 6, 18, 0),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              mainAxisAlignment: MainAxisAlignment.spaceBetween,
                              children: [
                                ShGlassButton(
                                  const ShIcon(
                                    ShIconName.chevronLeft,
                                    size: 18,
                                  ),
                                  MaterialLocalizations.of(c).backButtonTooltip,
                                  () {
                                    if (c.canPop()) {
                                      c.pop();
                                    } else {
                                      c.go('/campus');
                                    }
                                  },
                                ),
                                const Flexible(child: LanguagePill()),
                              ],
                            ),
                            const SizedBox(height: 20),
                            Container(
                              width: 48,
                              height: 48,
                              alignment: Alignment.center,
                              decoration: BoxDecoration(
                                color: Colors.white24,
                                border: Border.all(
                                  color: Colors.white30,
                                  width: .5,
                                ),
                                borderRadius: BorderRadius.circular(14),
                              ),
                              child: const ShIcon(
                                ShIconName.bookOpen,
                                size: 24,
                                filled: true,
                                color: Colors.white,
                              ),
                            ),
                            const SizedBox(height: 12),
                            Text(
                              c.tr('mobile.loginWelcome'),
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 21,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              c.tr('mobile.tagline'),
                              style: const TextStyle(
                                color: Color(0xd1ffffff),
                                fontSize: 12.5,
                              ),
                            ),
                            const SizedBox(height: 14),
                          ],
                        ),
                      ),
                      Container(
                        height: 14,
                        decoration: BoxDecoration(
                          color: c.surface,
                          borderRadius: const BorderRadius.vertical(
                            top: Radius.circular(18),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(18, 6, 18, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    ValueListenableBuilder(
                      valueListenable: session.loginError,
                      builder: (c, key, _) => key == null
                          ? const SizedBox.shrink()
                          : Padding(
                              padding: const EdgeInsets.only(bottom: 12),
                              child: Text(
                                c.tr(key),
                                style: TextStyle(color: c.tokens.danger),
                              ),
                            ),
                    ),
                    if (oidc) signButton(true),
                    if (extra.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 10),
                        child: Theme(
                          data: Theme.of(c).copyWith(
                            filledButtonTheme: FilledButtonThemeData(
                              style: FilledButton.styleFrom(
                                backgroundColor: c.tokens.surfaceSunken,
                                foregroundColor: c.tokens.label,
                                minimumSize: const Size(44, 42),
                                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                                side: BorderSide(
                                  color: c.tokens.borderOutline,
                                  width: .5,
                                ),
                                shape: shape,
                              ),
                            ),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            spacing: 8,
                            children: extra,
                          ),
                        ),
                      ),
                    if (local) ...[
                      if (oidc || extra.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 14),
                          child: Row(
                            spacing: 12,
                            children: [
                              const Expanded(child: ShHairline()),
                              Expanded(
                                flex: 2,
                                child: Text(
                                  c.tr('mobile.credentials'),
                                  textAlign: TextAlign.center,
                                  style: Theme.of(c).textTheme.bodySmall
                                      ?.copyWith(color: c.tokens.label3),
                                ),
                              ),
                              const Expanded(child: ShHairline()),
                            ],
                          ),
                        ),
                      Theme(
                        data: Theme.of(c).copyWith(
                          inputDecorationTheme: Theme.of(c).inputDecorationTheme
                              .copyWith(
                                constraints: const BoxConstraints(
                                  minHeight: 44,
                                ),
                                enabledBorder: OutlineInputBorder(
                                  borderRadius: BorderRadius.circular(10),
                                  borderSide: BorderSide.none,
                                ),
                              ),
                        ),
                        child: Column(
                          spacing: 8,
                          children: [
                            Input(
                              c.tr('auth.username'),
                              (v) => name = v,
                              inlineIcon: ShIconName.user,
                            ),
                            Input(
                              c.tr('auth.password'),
                              (v) => password = v,
                              secret: true,
                              key: ValueKey(revision),
                              inlineIcon: ShIconName.lock,
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 16),
                      signButton(false),
                    ],
                    if (!oidc && !local && extra.isEmpty)
                      Text(c.tr('notFound.disabled')),
                    if (session.capabilities.isEmpty)
                      Run(c.tr('common.retry'), session.start),
                  ],
                ),
              ),
            ],
          ),
          if (c.enabled('legalReading')) const ShLegalLinks(),
        ],
      ),
    );
  }
}

Widget _consentInset(Widget child) =>
    Padding(padding: const EdgeInsets.symmetric(horizontal: 16), child: child);

Widget consent(BuildContext c) {
  final s = c.session;
  return ValueListenableBuilder(
    valueListenable: s.foreground,
    builder: (context, foreground, _) {
      if (!foreground ||
          s.user == null ||
          !TickerMode.valuesOf(context).enabled) {
        return const SizedBox.shrink();
      }
      final pending = s.user!.consentRequired;
      return StackList([
        Load(
          s.api.consents,
          (terms, refresh) =>
              _ConsentForm(terms, refresh, key: ObjectKey(terms)),
        ),
        if (pending) ...[
          for (final item in context.entries(MobileSlot.homeServices))
            if (context.meta(item.route).consentExempt)
              _consentService(context, item),
          _consentInset(Run(context.tr('auth.logout'), s.logout)),
        ],
      ]);
    },
  );
}

// A pending consent must keep its original destination and school preference.
// Opening a service only scopes this one URI, even after a cold restore.
Widget _consentService(BuildContext c, NativeSlotEntry entry) {
  final s = c.session;
  final meta = c.meta(entry.route);
  if (!meta.schoolScoped) return c.slotRow(entry);
  void open(String school) {
    if (!s.foreground.value ||
        s.user?.consentRequired != true ||
        !c.allowed(entry.route) ||
        school.isEmpty) {
      return;
    }
    c.visit(entry.route, {...entry.params, 'school': school});
  }

  if (s.http.school.isNotEmpty) {
    return ShCompactRow(
      c.slotTitle(entry),
      icon: entry.icon.glyph,
      onTap: () => open(s.http.school),
    );
  }
  return ExpansionTile(
    leading: ShIcon(entry.icon.glyph),
    title: Text(c.slotTitle(entry)),
    subtitle: Text(c.tr('home.chooseSchool')),
    children: [
      Load<List<SchoolSummary>?>(
        () async =>
            s.schools.isNotEmpty ? s.schools : await s.api.listSchools(),
        (rows, _) {
          final active = [
            for (final row in rows ?? const <SchoolSummary>[])
              if (row.status == 'active' && row.slug.isNotEmpty) row,
          ];
          if (active.isEmpty) return ShEmptyState(c.tr('common.empty'));
          return ConstrainedBox(
            constraints: BoxConstraints(
              maxHeight: MediaQuery.sizeOf(c).height * .38,
            ),
            child: ListView.builder(
              primary: false,
              itemCount: active.length,
              itemBuilder: (_, index) => ListTile(
                title: Text(active[index].name),
                onTap: () => open(active[index].slug),
              ),
            ),
          );
        },
      ),
    ],
  );
}

class _ConsentForm extends StatefulWidget {
  const _ConsentForm(this.terms, this.refresh, {super.key});

  final Terms terms;
  final VoidCallback refresh;

  @override
  State<_ConsentForm> createState() => _ConsentFormState();
}

class _ConsentFormState extends State<_ConsentForm> {
  bool agree = false;
  bool sending = false;

  List<RequiredConsent> get pending =>
      widget.terms.documents.where((d) => !d.accepted).toList();

  Future<void> submit() async {
    final s = context.session;
    final epoch = s.sessionEpoch;
    final terms = widget.terms;
    if (!agree ||
        sending ||
        terms.accepted ||
        pending.isEmpty ||
        s.user?.consentRequired != true) {
      return;
    }
    final items = [
      for (final doc in pending)
        AcceptConsentItem(documentKey: doc.documentKey, version: doc.version),
    ];
    setState(() => sending = true);
    try {
      await s.api.acceptTerms(body: AcceptInputBody(documents: items));
      if (mounted && epoch == s.sessionEpoch) await s.recheck();
    } catch (error) {
      if (statusOf(error) != 409) rethrow;
      if (mounted && epoch == s.sessionEpoch) {
        context.toast('error.conflict');
        setState(() => agree = false);
        widget.refresh();
      }
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    final terms = widget.terms;
    final legal = c.enabled('legalReading');
    String name(RequiredConsent doc) => doc.title.isNotEmpty
        ? doc.title
        : c.tr('consent.documents.${doc.documentKey}');
    final separator =
        const {'zh', 'ja'}.contains(Localizations.localeOf(c).languageCode)
        ? '\u3001'
        : ', ';
    final names = pending
        .map(
          (d) =>
              "${name(d)} (${c.tr('consent.version', {'version': d.version})})",
        )
        .join(separator);
    return StackList([
      Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
        child: ShSectionGroup([
          for (final doc in terms.documents)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    titleTextStyle: Theme.of(c).textTheme.titleMedium,
                    subtitleTextStyle: Theme.of(c).textTheme.bodySmall,
                    onTap: !legal || sending
                        ? null
                        : () => c.visit('legalReading', {
                            'slug': doc.documentKey,
                            'tab': 'status',
                          }),
                    title: Text(name(doc)),
                    subtitle: Text(
                      c.tr('consent.version', {'version': doc.version}),
                    ),
                    trailing: ConstrainedBox(
                      constraints: BoxConstraints(
                        maxWidth: MediaQuery.sizeOf(c).width * .3,
                      ),
                      child: ShStatusPill(
                        c.tr(
                          doc.accepted ? 'consent.accepted' : 'consent.pending',
                        ),
                        tone: doc.accepted ? ShTone.success : ShTone.warning,
                      ),
                    ),
                  ),
                  if (legal)
                    Wrap(
                      children: [
                        TextButton(
                          onPressed: sending
                              ? null
                              : () => c.visit('legalReading', {
                                  'slug': doc.documentKey,
                                  'tab': 'status',
                                }),
                          child: Text(c.tr('legal.readFull')),
                        ),
                        TextButton(
                          onPressed: sending
                              ? null
                              : () => c.visit('legalReading', {
                                  'slug': doc.documentKey,
                                  'tab': 'history',
                                }),
                          child: Text(c.tr('legal.viewVersions')),
                        ),
                      ],
                    ),
                ],
              ),
            ),
        ]),
      ),
      if (terms.accepted || pending.isEmpty && terms.documents.isNotEmpty)
        _consentInset(Text(c.tr('consent.allAccepted')))
      else if (terms.documents.isNotEmpty) ...[
        CheckboxListTile(
          controlAffinity: ListTileControlAffinity.leading,
          contentPadding: const EdgeInsets.symmetric(horizontal: 16),
          value: agree,
          onChanged: sending ? null : (v) => setState(() => agree = v == true),
          title: Text(
            c.tr('consent.agree', {'name': names}),
            style: Theme.of(c).textTheme.bodySmall,
          ),
        ),
        _consentInset(
          Run(
            c.tr('consent.submit'),
            agree && !sending ? submit : null,
            filled: true,
          ),
        ),
        _consentInset(Text(c.tr('consent.decline'))),
      ],
    ]);
  }
}
