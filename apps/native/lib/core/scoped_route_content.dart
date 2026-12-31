import 'ui.dart';

/// Retire a route's content and pending work as one unit. Account forms may
/// survive negotiated credential rotation, but never a change of owner.
class ScopedRouteContent<T> extends StatefulWidget {
  const ScopedRouteContent(
    this.route,
    this.child, {
    super.key,
    this.initialChild,
    this.keepFormWhenCovered = false,
    this.sliver = true,
    this.schoolScoped = false,
    this.resetOnCacheChange = true,
    this.allowClosing = true,
  }) : load = null,
       display = null,
       pausedMessage = null,
       retainOnLocaleChange = false,
       retainWhenCovered = false;

  const ScopedRouteContent.load(
    this.load,
    this.display, {
    super.key,
    required this.pausedMessage,
    this.retainOnLocaleChange = false,
    this.retainWhenCovered = false,
    this.schoolScoped = true,
    this.resetOnCacheChange = true,
  }) : route = null,
       child = null,
       initialChild = null,
       keepFormWhenCovered = false,
       allowClosing = true,
       sliver = true;

  final String? route, pausedMessage;
  final Widget? child, initialChild;
  final bool keepFormWhenCovered;
  final bool sliver, schoolScoped, resetOnCacheChange, allowClosing;
  final bool retainOnLocaleChange, retainWhenCovered;
  final Future<T> Function(PreviewCancellation)? load;
  final Widget Function(T, VoidCallback)? display;

  @override
  State<ScopedRouteContent<T>> createState() => _ScopedRouteContentState<T>();
}

class _ScopedRouteContentState<T> extends State<ScopedRouteContent<T>> {
  late final session = context.session;
  late final (int, String) owner;
  late final changes = Listenable.merge([
    session.mediaChanges,
    session.foreground,
    session.navigation,
  ]);
  int get currentGeneration =>
      widget.schoolScoped ? session.sensitive.value : session.accountGeneration;
  late int generation, syncedCacheEpoch, denialEpoch;
  late String locale;
  PreviewCancellation? pending;
  bool initial = true, paused = false, loading = false, readerReady = false;
  int reloadKey = 0;
  Object? denial;

  @override
  void initState() {
    super.initState();
    // Capture ownership before a response can invalidate this subtree.
    owner = (session.sessionEpoch, session.http.principal);
    generation = currentGeneration;
    syncedCacheEpoch = session.cacheEpoch;
    denialEpoch = session.denialEpoch;
    locale = session.http.locale;
    changes.addListener(clear);
  }

  void clear() => setState(() {
    if (!session.foreground.value) {
      if (session.inSystemPicker) return;
      initial = false;
      paused = widget.pausedMessage != null;
      denial = null;
      pending?.cancel();
      denialEpoch = session.denialEpoch;
    } else if (generation != currentGeneration) {
      initial = false;
      if (widget.pausedMessage != null) {
        if (syncedCacheEpoch != session.cacheEpoch &&
            denialEpoch == session.denialEpoch) {
          pending?.cancel();
          paused = true;
          denial = null;
        }
      } else {
        generation = currentGeneration;
      }
    }
    if (!widget.retainOnLocaleChange && locale != session.http.locale) {
      locale = session.http.locale;
      initial = false;
      reloadKey++;
    }
    if (widget.resetOnCacheChange &&
        !loading &&
        syncedCacheEpoch != session.cacheEpoch) {
      syncedCacheEpoch = session.cacheEpoch;
      reloadKey++;
    }
  });

  Future<T> load() async {
    final attempt = generation;
    loading = true;
    pending?.cancel();
    readerReady = false;
    final operation = pending = PreviewCancellation();
    bool active() => mounted && operation.active;
    Future<T> read() {
      syncedCacheEpoch = session.cacheEpoch;
      return widget.load!(operation);
    }

    try {
      // Let an in-flight token refresh or challenge finish before re-reading.
      final scope = (session.cacheEpoch, session.http.locale);
      late T value;
      try {
        value = await read();
      } on StateError {
        if (!active() ||
            generation != currentGeneration ||
            scope == (session.cacheEpoch, session.http.locale)) {
          rethrow;
        }
        value = await read();
      }
      if (!active()) throw StateError('Expired route operation');
      // Directory requests can finish on the rotated token without a second read.
      syncedCacheEpoch = session.cacheEpoch;
      readerReady = widget.retainWhenCovered;
      return value;
    } catch (error) {
      // The client clears sensitive widgets at response headers, before the
      // decoded 403 reaches this future. Ignore late failures after a retry.
      if (active() &&
          statusOf(error) == 403 &&
          !paused &&
          generation == attempt &&
          currentGeneration == attempt + 1) {
        setState(() => denial = error);
      }
      rethrow;
    } finally {
      if (pending == operation) loading = false;
    }
  }

  void retry() {
    if (!mounted || !session.foreground.value || !session.member) return;
    setState(() {
      denial = null;
      initial = false;
      generation = currentGeneration;
      syncedCacheEpoch = session.cacheEpoch;
      denialEpoch = session.denialEpoch;
      paused = false;
    });
  }

  @override
  void dispose() {
    pending?.cancel();
    changes.removeListener(clear);
    super.dispose();
  }

  // An opaque overlay can cover the current page without changing the
  // navigator's page stack. Keep only a completed reader in that case.
  // Navigating to another page still retires the old document and reads.
  bool get coveredReader {
    if (!readerReady) return false;
    final route = ModalRoute.of(context);
    return route != null &&
        !route.isCurrent &&
        route.settings == Navigator.of(context).widget.pages.lastOrNull;
  }

  @override
  Widget build(BuildContext context) {
    Widget wrap(Widget body) => widget.sliver ? box(body) : body;
    if (!TickerMode.valuesOf(context).enabled &&
        !coveredReader &&
        !widget.keepFormWhenCovered) {
      pending?.cancel();
      readerReady = false;
      initial = false;
      return wrap(const SizedBox.shrink());
    }
    if (!session.foreground.value && !paused && !session.inSystemPicker) {
      return wrap(const SizedBox.shrink());
    }
    if (owner != (session.sessionEpoch, session.http.principal) ||
        !session.member ||
        (!widget.allowClosing && session.closing) ||
        widget.route != null && !context.allowed(widget.route!)) {
      initial = false;
      return wrap(
        ShEmptyState(
          context.tr(session.member ? 'error.forbidden' : 'account.signInHint'),
        ),
      );
    }
    if (paused ||
        denialEpoch != session.denialEpoch ||
        generation != currentGeneration) {
      final error = denial;
      final fallback = StackList([
        Text(
          context.tr(
            paused
                ? widget.pausedMessage!
                : error == null
                ? 'error.forbidden'
                : problemKey(error),
          ),
        ),
        if (error != null) ...extensionErrorActions(context, error, retry),
        TextButton(onPressed: retry, child: Text(context.tr('common.retry'))),
      ]);
      return wrap(paused ? fallback : scopedDenial(context, fallback));
    }
    final key = ValueKey((generation, reloadKey, session.closing));
    final content = widget.load != null
        ? Load.sliver(load, widget.display!, key: key)
        : KeyedSubtree(
            key: key,
            child: initial ? widget.initialChild ?? widget.child! : widget.child!,
          );
    return widget.sliver
        ? SliverOffstage(offstage: !session.foreground.value, sliver: content)
        : Offstage(offstage: !session.foreground.value, child: content);
  }
}
