import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'core/router.dart';
import 'core/ui.dart';

export 'core/extensions.dart'
    show
        DefaultSchoolResolver,
        ProtectedContentBuilder,
        NativeBinaryEndpointSpec,
        StuHelperNativeExtension,
        NativeSlotEntry,
        NativeSlotStatus,
        MobileIcon,
        MobileSlot,
        createStuHelperApp,
        extensionsProvider;

void main() => runApp(createStuHelperApp());

class StuHelperApp extends ConsumerStatefulWidget {
  const StuHelperApp({
    super.key,
    this.extensions = const [],
    this.clock = DateTime.now,
  });
  final DateTime Function() clock;
  final List<StuHelperNativeExtension> extensions;
  @override
  ConsumerState<StuHelperApp> createState() => _AppState();
}

class _AppState extends ConsumerState<StuHelperApp> {
  late final s = ref.read(sessionProvider.notifier);
  @override
  void initState() {
    super.initState();
    configureStuHelperImageCache();
    unawaited(s.start());
  }

  @override
  Widget build(BuildContext context) {
    ref.watch(sessionProvider);
    final extensions = widget.extensions.isNotEmpty
        ? widget.extensions
        : ref.watch(extensionsProvider);
    return AppScope(
      session: s,
      clock: widget.clock,
      extensions: extensions,
      child: ListenableBuilder(
        listenable: Listenable.merge([s.navigation, s.locale, s.theme]),
        builder: (_, _) =>
            _Shell(s, extensions: extensions, key: ValueKey(s.sessionEpoch)),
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
  late final navigation = NativeRouter(widget.session, widget.extensions);
  GoRouter get router => navigation.router;
  @override
  void initState() {
    super.initState();
    widget.session.readingRequired.addListener(openReading);
  }

  void openReading() {
    final session = widget.session;
    final slug = session.readingRequired.value;
    if (slug == null) return;
    final target = Uri(path: '/legalReading', queryParameters: {'slug': slug});
    unawaited(
      router.push<void>(target.toString()).whenComplete(() {
        if (mounted) session.readingRequired.value = null;
      }),
    );
  }

  @override
  void dispose() {
    widget.session.readingRequired.removeListener(openReading);
    navigation.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final extraBundles = [
      for (final ext in widget.extensions)
        if (ext.i18nBundles.isNotEmpty) ext.i18nBundles,
    ];
    final overlays = [
      for (final ext in widget.extensions)
        if (ext.overlayBuilder != null) ext.overlayBuilder!,
    ];
    return MaterialApp.router(
      onGenerateTitle: (c) => c.tr('brand.name'),
      routerConfig: router,
      debugShowCheckedModeBanner: false,
      theme: lightTheme,
      darkTheme: darkTheme,
      themeMode: widget.session.theme.value,
      locale: widget.session.locale.value,
      supportedLocales: dictionaries.keys,
      localizationsDelegates: [
        StuHelperLocalizationsDelegate(extraBundles: extraBundles),
        ...GlobalMaterialLocalizations.delegates,
      ],
      builder: (context, child) {
        var current = child ?? const SizedBox.shrink();
        for (final buildOverlay in overlays) {
          current = buildOverlay(context, current);
        }
        final s = widget.session;
        return ListenableBuilder(
          listenable: Listenable.merge([s.resumeError, s.foreground]),
          child: current,
          builder: (context, child) {
            final error = s.resumeError.value;
            return Stack(
              fit: StackFit.expand,
              children: [
                Offstage(
                  offstage: error != null || (s.inSystemPicker && !s.foreground.value),
                  child: child,
                ),
                if (error != null)
                  Material(
                    child: SafeArea(
                      child: Center(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(context.tr(error)),
                            FilledButton(
                              onPressed: s.resume,
                              child: Text(context.tr('common.retry')),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
              ],
            );
          },
        );
      },
    );
  }
}
