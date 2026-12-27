import '../../core/ui.dart';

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
    return StackList([
      CircleAvatar(
        radius: 32,
        backgroundColor: context.soft,
        child: Icon(Icons.school_outlined, size: 36, color: context.accent),
      ),
      Text(
        context.tr('brand.name'),
        textAlign: TextAlign.center,
        style: Theme.of(context).textTheme.headlineLarge,
      ),
      ValueListenableBuilder(
        valueListenable: session.loginError,
        builder: (c, key, _) =>
            key == null ? const SizedBox.shrink() : Text(c.tr(key)),
      ),
      if (session.capabilities.contains('auth.oidc'))
        Run(
          context.tr('capability.auth.oidc'),
          signingIn ? null : () => signIn(true),
          filled: true,
        ),
      for (final extension in context.extensions)
        ?extension.loginBuilder?.call(context),
      if (session.capabilities.contains('auth.local')) ...[
        Input(context.tr('auth.username'), (v) => name = v),
        Input(
          context.tr('auth.password'),
          (v) => password = v,
          secret: true,
          key: ValueKey(revision),
        ),
        Run(
          context.tr('auth.login'),
          signingIn ? null : () => signIn(false),
          filled: true,
        ),
      ],
      if (!session.capabilities.any(
            const {'auth.oidc', 'auth.local'}.contains,
          ) &&
          !context.extensions.any((e) => e.loginBuilder != null))
        Text(context.tr('notFound.disabled')),
      if (session.capabilities.isEmpty)
        Run(context.tr('common.retry'), session.start),
      TextButton(
        onPressed: () => context.visit('settings'),
        child: Text(context.tr('common.language')),
      ),
    ]);
  }
}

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
          Run(context.tr('auth.logout'), s.logout),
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
      icon: entry.icon.data,
      onTap: () => open(s.http.school),
    );
  }
  return ExpansionTile(
    leading: Icon(entry.icon.data),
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

  Future<void> submit() async {
    final s = context.session;
    final epoch = s.sessionEpoch;
    final terms = widget.terms;
    if (!agree ||
        sending ||
        terms.accepted ||
        terms.documents.isEmpty ||
        s.user?.consentRequired != true) {
      return;
    }
    final pending = terms.documents.where((doc) => !doc.accepted);
    final items = [
      for (final doc in pending.isNotEmpty ? pending : terms.documents)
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
    return StackList([
      Text(c.tr('consent.title'), style: Theme.of(c).textTheme.titleLarge),
      for (final doc in terms.documents)
        ShCard(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              ListTile(
                contentPadding: EdgeInsets.zero,
                onTap: !legal || sending
                    ? null
                    : () => c.visit('legalReading', {
                        'slug': doc.documentKey,
                        'tab': 'status',
                      }),
                title: Text(
                  doc.title.isNotEmpty
                      ? doc.title
                      : c.tr('consent.documents.${doc.documentKey}'),
                ),
                subtitle: Text(
                  c.tr('consent.version', {'version': doc.version}),
                ),
                trailing: doc.accepted
                    ? const Icon(Icons.check_circle_outline)
                    : null,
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
      if (terms.accepted)
        Text(c.tr('consent.allAccepted'))
      else if (terms.documents.isNotEmpty) ...[
        CheckboxListTile(
          value: agree,
          onChanged: sending ? null : (v) => setState(() => agree = v == true),
          title: Text(
            c.tr('consent.agree', {'name': c.tr('consent.documents.terms')}),
          ),
        ),
        Run(
          c.tr('consent.submit'),
          agree && !sending ? submit : null,
          filled: true,
        ),
        Text(c.tr('consent.decline')),
      ],
    ]);
  }
}
