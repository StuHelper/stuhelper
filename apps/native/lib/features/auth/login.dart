import '../../core/ui.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});
  @override
  State<LoginScreen> createState() => _LoginState();
}

class _LoginState extends State<LoginScreen> {
  String name = '', password = '';
  @override
  Widget build(BuildContext context) {
    final session = context.session;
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
          session.beginOidc,
          filled: true,
        ),
      for (final extension in context.extensions)
        ?extension.loginBuilder?.call(context),
      if (session.capabilities.contains('auth.local')) ...[
        Input(context.tr('auth.username'), (v) => name = v),
        Input(context.tr('auth.password'), (v) => password = v, secret: true),
        Run(
          context.tr('auth.login'),
          () => session.local(name.trim(), password),
          filled: true,
        ),
      ],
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
  return Load(s.api.consents, (terms, refresh) {
    var agree = false;
    return StatefulBuilder(
      builder: (context, set) => StackList([
        Text(c.tr('consent.title'), style: Theme.of(c).textTheme.titleLarge),
        for (final doc in terms.documents)
          ListTile(
            contentPadding: EdgeInsets.zero,
            onTap: () => c.visit('legalReading', {'slug': doc.documentKey}),
            trailing: Tooltip(
              message: c.tr('legal.readFull'),
              child: const Icon(Icons.chevron_right),
            ),
            title: Text(
              doc.title.isNotEmpty
                  ? doc.title
                  : c.tr('consent.documents.${doc.documentKey}'),
            ),
            subtitle: Text(c.tr('consent.version', {'version': doc.version})),
          ),
        if (terms.accepted)
          Text(c.tr('consent.allAccepted'))
        else ...[
          CheckboxListTile(
            value: agree,
            onChanged: (v) => set(() => agree = v!),
            title: Text(
              c.tr('consent.agree', {'name': c.tr('consent.documents.terms')}),
            ),
          ),
          Run(
            c.tr('consent.submit'),
            !agree
                ? null
                : () async {
                    final pending = [
                      for (final doc in terms.documents)
                        if (!doc.accepted)
                          AcceptConsentItem(
                            documentKey: doc.documentKey,
                            version: doc.version,
                          ),
                    ];
                    final items = pending.isNotEmpty
                        ? pending
                        : [
                            for (final doc in terms.documents)
                              AcceptConsentItem(
                                documentKey: doc.documentKey,
                                version: doc.version,
                              ),
                          ];
                    try {
                      await s.api.acceptTerms(
                        body: AcceptInputBody(documents: items),
                      );
                    } catch (error) {
                      if (statusOf(error) != 409) rethrow;
                      if (context.mounted) {
                        context.toast('error.conflict');
                        refresh();
                      }
                      return;
                    }
                    await s.recheck();
                  },
            filled: true,
          ),
          Text(c.tr('consent.decline')),
        ],
        if (!terms.accepted) Run(c.tr('auth.logout'), s.logout),
      ]),
    );
  });
}
