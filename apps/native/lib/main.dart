import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'core/extensions.dart';
import 'core/router.dart';
import 'core/ui.dart';
import 'theme/app_theme.dart';

export 'core/extensions.dart'
    show
        StuHelperNativeExtension,
        StuHelperNativeMeEntry,
        createStuHelperApp;

void main() => runApp(createStuHelperApp());

class StuHelperApp extends ConsumerStatefulWidget {
  const StuHelperApp({super.key, this.extensions = const []});
  final List<StuHelperNativeExtension> extensions;
  @override
  ConsumerState<StuHelperApp> createState() => _AppState();
}

class _AppState extends ConsumerState<StuHelperApp> {
  late final s = ref.read(sessionProvider.notifier);
  @override
  void initState() {
    super.initState();
    unawaited(s.start());
  }

  @override
  Widget build(BuildContext context) {
    ref.watch(sessionProvider);
    return AppScope(
      session: s,
      child: ListenableBuilder(
        listenable: Listenable.merge([s.navigation, s.locale, s.theme]),
        builder: (_, _) => _Shell(
          s,
          extensions: widget.extensions,
          key: ValueKey(s.sessionEpoch),
        ),
      ),
    );
  }
}

class _Shell extends StatefulWidget {
  const _Shell(this.session, {this.extensions = const [], super.key});
  final SessionController session;
  final List<StuHelperNativeExtension> extensions;
  @override
  State<_Shell> createState() => _ShellState();
}

class _ShellState extends State<_Shell> {
  late final router = createRouter(
    widget.session,
    extensions: widget.extensions,
  );
  @override
  void dispose() {
    router.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => MaterialApp.router(
    onGenerateTitle: (c) => c.tr('brand.name'),
    routerConfig: router,
    debugShowCheckedModeBanner: false,
    theme: lightTheme,
    darkTheme: darkTheme,
    themeMode: widget.session.theme.value,
    locale: widget.session.locale.value,
    supportedLocales: dictionaries.keys,
    localizationsDelegates: const [
      StuHelperLocalizationsDelegate(),
      ...GlobalMaterialLocalizations.delegates,
    ],
  );
}
