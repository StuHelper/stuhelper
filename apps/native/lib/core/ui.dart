import 'dart:async';

import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../l10n/localizations.dart';
import '../platform/file_bridge.dart';
import 'api_client.dart';
import 'surfaces.dart';
import '../theme/app_theme.dart';
import 'router.dart';
import 'extensions.dart';
import 'session_controller.dart';

export 'package:material_ui/material_ui.dart'
    hide Notification, SearchController;
export 'package:go_router/go_router.dart';

export '../api/generated/api.dart' hide Page;
export '../l10n/localizations.dart';
export 'api_client.dart';
export 'scoped_image.dart';
export 'scoped_route_content.dart';
export 'surfaces.dart';
export 'validators.dart';
export '../theme/app_theme.dart';
export 'extensions.dart';
export 'session_controller.dart';

class AppScope extends InheritedWidget {
  const AppScope({
    super.key,
    required this.session,
    this.extensions = const [],
    required super.child,
  });
  final SessionController session;
  final List<StuHelperNativeExtension> extensions;
  @override
  bool updateShouldNotify(AppScope oldWidget) => true;
}

extension CampusContext on BuildContext {
  SessionController get session =>
      getInheritedWidgetOfExactType<AppScope>()!.session;
  List<StuHelperNativeExtension> get extensions =>
      getInheritedWidgetOfExactType<AppScope>()?.extensions ?? const [];
  String param(String name) =>
      GoRouterState.of(this).uri.queryParameters[name] ?? '';
  String get school {
    final uri = GoRouterState.of(this).uri;
    final name = uri.pathSegments.lastOrNull;
    if (roots.contains(name) && name != 'me') return session.http.school;
    final target =
        routes[name] ??
        extensions
            .map((e) => e.routes[name])
            .whereType<AppRouteMeta>()
            .firstOrNull;
    if (target == null) return uri.queryParameters['school'] ?? '';
    return target.queryFor(session, uri.queryParameters)['school'] ?? '';
  }

  String route(String name, [Map<String, String> params = const {}]) {
    final target = meta(name);
    final query = target.queryFor(session, params);
    // Selecting an object inside its own school-bound picker replaces that
    // page. Keep the picker's URI scope only for this same-route transition.
    if (target.currentWhenUntargeted &&
        !params.containsKey('school') &&
        GoRouterState.of(this).uri.pathSegments.lastOrNull == name &&
        school.isNotEmpty) {
      query['school'] = school;
    }
    return Uri(
      path: routePath(this, name),
      queryParameters: query.isEmpty ? null : query,
    ).toString();
  }

  void visit(String name, [Map<String, String> params = const {}]) {
    if (name == 'auth') session.cancelIntent();
    final location = route(name, params);
    // A school redirect must not push another copy of the campus root.
    if (roots.contains(name) ||
        session.member &&
            meta(name).needsSchool(
              session,
              Uri.parse(location).queryParameters['school'],
            )) {
      go(location);
    } else {
      push<void>(location);
    }
  }

  void toast(String key) => ScaffoldMessenger.of(this)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(tr(key))));
}

Future<bool> confirm(
  BuildContext context,
  String message, {
  String? detail,
}) async =>
    await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        scrollable: true,
        title: detail == null ? null : Text(c.tr(message)),
        content: Text(detail ?? c.tr(message)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(c).pop(false),
            child: Text(c.tr('common.cancel')),
          ),
          FilledButton(
            onPressed: () {
              if (ModalRoute.isCurrentOf(c) == true) Navigator.of(c).pop(true);
            },
            child: Text(c.tr('common.confirm')),
          ),
        ],
      ),
    ) ??
    false;

class Run extends StatefulWidget {
  const Run(this.text, this.action, {super.key, this.filled = false})
    : exportAction = null;
  const Run.export(
    this.text,
    this.exportAction, {
    super.key,
    this.filled = false,
  }) : action = null;
  final Future<void> Function(UserExport)? exportAction;
  final String text;
  final Future<void> Function()? action;
  final bool filled;
  @override
  State<Run> createState() => _RunState();
}

class _RunState extends State<Run> {
  UserExport? _export;

  @override
  void dispose() {
    unawaited(_export?.cancel());
    super.dispose();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (widget.exportAction != null && !TickerMode.valuesOf(context).enabled) {
      unawaited(_export?.cancel());
    }
  }

  bool busy = false;
  Future<void> run() async {
    if (busy) return;
    setState(() => busy = true);
    try {
      final export = widget.exportAction;
      if (export == null) {
        await NativeRouteBody.run(context, widget.action!);
      } else {
        final intent = _export = UserExport();
        await NativeRouteBody.run(context, () => export(intent));
      }
    } catch (e) {
      if (mounted) context.toast(problemKey(e));
    } finally {
      _export = null;
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final onTap = busy || (widget.action == null && widget.exportAction == null)
        ? null
        : run;
    final text = Text(
      busy ? context.tr('common.loading') : widget.text,
      textAlign: TextAlign.center,
    );
    return widget.filled
        ? FilledButton(onPressed: onTap, child: text)
        : TextButton(onPressed: onTap, child: text);
  }
}

List<Widget> extensionErrorActions(
  BuildContext context,
  Object error,
  VoidCallback retry,
) => [
  for (final ext in context.extensions)
    ?ext.errorActionBuilder?.call(context, error, retry),
];

class Load<T> extends StatefulWidget {
  const Load(
    this.load,
    this.display, {
    super.key,
    this.protectedContent,
    this.fallback,
  }) : sliver = false;
  const Load.sliver(
    this.load,
    this.display, {
    super.key,
    this.protectedContent,
    this.fallback,
  }) : sliver = true;
  final Widget? fallback;
  // Set false when the display supplies narrower explicit content scopes.
  final bool? protectedContent;
  final bool sliver;
  final Future<T> Function() load;
  final Widget Function(T, VoidCallback) display;
  @override
  State<Load<T>> createState() => _LoadState<T>();
}

class _LoadState<T> extends State<Load<T>> {
  Future<T>? future;
  int? authorization;
  bool protect = false;
  Future<T> start() {
    final route = context.findAncestorWidgetOfExactType<NativeRouteBody>();
    protect = widget.protectedContent ?? route?.protectedContent ?? false;
    if (protect ||
        route?.protectedContent == true ||
        route?.sensitive == true ||
        route?.schoolScoped == true) {
      authorization = context.session.denialEpoch;
    }
    return Future.sync(() => NativeRouteBody.run(context, widget.load));
  }

  void refresh() {
    if (mounted) {
      setState(() {
        future = null;
      });
    }
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<T>(
    future: future ??= start(),
    builder: (context, snapshot) {
      Widget wrap(Widget child) => widget.sliver ? box(child) : child;
      if (snapshot.connectionState != ConnectionState.done) {
        return wrap(widget.fallback ?? const LinearProgressIndicator());
      }
      if (snapshot.hasError) {
        return wrap(widget.fallback ?? ShErrorCard(snapshot.error!, refresh));
      }
      Widget display() => widget.display(snapshot.data as T, refresh);
      if (authorization == null ||
          context.findAncestorWidgetOfExactType<ProtectedContentScope>() !=
              null) {
        return display();
      }
      return ValueListenableBuilder(
        valueListenable: context.session.sensitive,
        builder: (c, _, _) {
          if (authorization != context.session.denialEpoch) {
            return wrap(
              TextButton(onPressed: refresh, child: Text(c.tr('common.retry'))),
            );
          }
          final child = display();
          if (!protect || child is ProtectedContentScope) return child;
          return widget.sliver
              ? ProtectedContentScope.sliver(child: child)
              : ProtectedContentScope(child: child);
        },
      );
    },
  );
}

typedef Slice<T> = ({List<T> items, String? next});

class Pages<T> extends StatefulWidget {
  const Pages(
    this.fetch,
    this.tile, {
    super.key,
    this.columns = 1,
    this.emptyKey = 'common.empty',
  });
  final int columns;
  final String emptyKey;
  final Future<Slice<T>> Function(String?) fetch;
  final Widget Function(T, VoidCallback) tile;
  @override
  State<Pages<T>> createState() => _PagesState<T>();
}

class _PagesState<T> extends State<Pages<T>> {
  int generation = 0;
  final rows = <T>[];
  String? cursor;
  bool loading = false;
  Object? rawError;
  SessionController? owner;
  int? version;

  @override
  void initState() {
    super.initState();
    final route = context.findAncestorWidgetOfExactType<NativeRouteBody>();
    if (route != null &&
        (route.sensitive || route.schoolScoped || route.protectedContent)) {
      owner = context.session;
      owner!.sensitive.addListener(invalidate);
    }
    load();
  }

  void invalidate() {
    if (version == owner?.denialEpoch) return;
    setState(() {
      rows.clear();
      cursor = null;
    });
  }

  @override
  void dispose() {
    owner?.sensitive.removeListener(invalidate);
    super.dispose();
  }

  Future<void> load({bool reset = false}) async {
    if (!reset && loading) return;
    final id = ++generation;
    version = owner?.denialEpoch;
    setState(() {
      if (reset) {
        rows.clear();
        cursor = null;
      }
      loading = true;
      rawError = null;
    });
    try {
      final page = await NativeRouteBody.run(
        context,
        () => widget.fetch(cursor),
      );
      if (mounted && generation == id && version == owner?.denialEpoch) {
        rows.addAll(page.items);
        cursor = page.next;
      }
    } catch (e) {
      if (mounted && generation == id) {
        rawError = e;
      }
    } finally {
      if (mounted && generation == id) setState(() => loading = false);
    }
  }

  void refresh() {
    if (mounted) load(reset: true);
  }

  @override
  Widget build(BuildContext context) {
    final columns = widget.columns;
    final count = (rows.length + columns - 1) ~/ columns;
    return SliverList.builder(
      itemCount: count + 1,
      itemBuilder: (c, index) {
        if (index < count) {
          if (columns == 1) return widget.tile(rows[index], refresh);
          return Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: ShSharedTokens.spaceItem,
            children: [
              for (int i = index * columns; i < (index + 1) * columns; i++)
                Expanded(
                  child: i < rows.length
                      ? widget.tile(rows[i], refresh)
                      : const SizedBox.shrink(),
                ),
            ],
          );
        }
        if (loading) return const LinearProgressIndicator();
        if (rawError != null && statusOf(rawError) == 403) {
          return ShErrorCard(rawError!, refresh);
        }
        if (version != owner?.denialEpoch) {
          return TextButton(
            onPressed: refresh,
            child: Text(c.tr('common.retry')),
          );
        }
        if (rawError != null) return ShErrorCard(rawError!, load);
        if (cursor?.isNotEmpty == true) {
          return TextButton(
            onPressed: load,
            child: Text(c.tr('common.loadMore')),
          );
        }
        if (rows.isEmpty) return ShEmptyState(c.tr(widget.emptyKey));
        return const SizedBox.shrink();
      },
    );
  }
}

class StackList extends StatelessWidget {
  const StackList(this.children, {super.key});
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      for (final child in children)
        Padding(
          padding: const EdgeInsetsDirectional.only(
            bottom: ShSharedTokens.spaceItem,
          ),
          child: child,
        ),
    ],
  );
}

class Tile extends StatelessWidget {
  const Tile(
    this.title, {
    super.key,
    this.caption = '',
    this.onTap,
    this.actions = const [],
    this.menu,
  });
  final String title, caption;
  final VoidCallback? onTap;
  final List<Widget> actions;
  final Widget? menu;
  @override
  Widget build(BuildContext context) => ShCard(
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                title,
                style: const TextStyle(
                  fontWeight: FontWeight.w700,
                  fontSize: ShSharedTokens.textTitle,
                ),
              ),
            ),
            ?menu,
          ],
        ),
        if (caption.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
              caption,
              style: TextStyle(
                color: context.secondary,
                fontSize: ShSharedTokens.textSm,
                height: 1.45,
              ),
            ),
          ),
        if (actions.isNotEmpty)
          Wrap(
            spacing: 4,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: actions,
          ),
      ],
    ),
    onTap: onTap,
  );
}

class Choice<T> extends StatelessWidget {
  const Choice(this.label, this.value, this.options, this.select, {super.key});
  final String label;
  final T? value;
  final Map<T, String> options;
  final ValueChanged<T> select;
  @override
  Widget build(BuildContext context) => DropdownButtonFormField<T>(
    key: ValueKey(value),
    initialValue: options.containsKey(value) ? value : null,
    isExpanded: true,
    decoration: InputDecoration(labelText: label),
    items: [
      for (final e in options.entries)
        DropdownMenuItem(
          value: e.key,
          child: Text(e.value, maxLines: 1, overflow: TextOverflow.ellipsis),
        ),
    ],
    onChanged: (v) {
      if (v != null) select(v);
    },
  );
}

class Input extends StatelessWidget {
  const Input(
    this.label,
    this.onChanged, {
    super.key,
    this.initial = '',
    this.multiline = false,
    this.secret = false,
    this.submit,
  });
  final String label, initial;
  final bool multiline, secret;
  final ValueChanged<String> onChanged;
  final ValueChanged<String>? submit;
  @override
  Widget build(BuildContext context) => TextFormField(
    initialValue: initial,
    obscureText: secret,
    enableSuggestions: !secret,
    autocorrect: !secret,
    minLines: multiline ? 3 : 1,
    maxLines: multiline ? null : 1,
    decoration: InputDecoration(
      labelText: label,
      border: const OutlineInputBorder(),
    ),
    onChanged: onChanged,
    onFieldSubmitted: submit,
  );
}

Future<void> panel(BuildContext context, String title, Widget child) =>
    showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      builder: (c) => SingleChildScrollView(
        padding: EdgeInsetsDirectional.fromSTEB(
          16,
          16,
          16,
          16 + MediaQuery.viewInsetsOf(c).bottom,
        ),
        child: StackList([
          Text(title, style: Theme.of(c).textTheme.titleLarge),
          child,
        ]),
      ),
    );

Future<String?> prompt(
  BuildContext context,
  String title, {
  String initial = '',
}) async {
  var value = initial;
  return showDialog<String>(
    context: context,
    builder: (c) => AlertDialog(
      scrollable: true,
      content: Input(
        title,
        (v) => value = v,
        initial: initial,
        multiline: true,
      ),
      actions: [
        TextButton(
          onPressed: () => c.pop(),
          child: Text(c.tr('common.cancel')),
        ),
        FilledButton(
          onPressed: () => Navigator.of(c).pop(value.trim()),
          child: Text(c.tr('common.confirm')),
        ),
      ],
    ),
  );
}

class Filtered extends StatefulWidget {
  const Filtered(this.content, {super.key, this.initial = '', this.hint})
    : sliver = true;
  const Filtered.form(this.content, {super.key, this.hint})
    : sliver = false,
      initial = '';
  final bool sliver;
  final String initial;
  final String? hint;
  final Widget Function(String) content;
  @override
  State<Filtered> createState() => _FilteredState();
}

class _FilteredState extends State<Filtered> {
  late String search = widget.initial;
  @override
  Widget build(BuildContext context) {
    final input = ShSearchField(
      initial: search,
      hint: widget.hint,
      onSubmit: (v) => setState(() => search = v),
    );
    final results = KeyedSubtree(
      key: ValueKey(search),
      child: widget.content(search),
    );
    return widget.sliver
        ? slivers([box(input), results])
        : StackList([input, results]);
  }
}

class ShSearchField extends StatefulWidget {
  const ShSearchField({
    super.key,
    required this.onSubmit,
    this.initial = '',
    this.hint,
  });
  final ValueChanged<String> onSubmit;
  final String initial;
  final String? hint;
  @override
  State<ShSearchField> createState() => _ShSearchState();
}

class _ShSearchState extends State<ShSearchField> {
  late final field = TextEditingController(text: widget.initial);
  @override
  void dispose() {
    field.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.only(bottom: 6),
    child: ValueListenableBuilder(
      valueListenable: field,
      builder: (c, value, _) => TextField(
        controller: field,
        textInputAction: TextInputAction.search,
        decoration: InputDecoration(
          hintText: widget.hint ?? c.tr('common.search'),
          hintMaxLines: 1,
          prefixIcon: IconButton(
            tooltip: c.tr('common.search'),
            icon: const Icon(Icons.search),
            onPressed: () => widget.onSubmit(field.text.trim()),
          ),
          suffixIcon: value.text.isEmpty
              ? null
              : IconButton(
                  tooltip: c.tr('common.clearSearch'),
                  icon: const Icon(Icons.close, size: 18),
                  onPressed: () {
                    field.clear();
                    widget.onSubmit('');
                  },
                ),
          filled: true,
          fillColor: c.surface,
          border: OutlineInputBorder(
            borderSide: BorderSide.none,
            borderRadius: BorderRadius.circular(ShSharedTokens.pill),
          ),
        ),
        onSubmitted: (v) => widget.onSubmit(v.trim()),
      ),
    ),
  );
}

Future<void> showTaskReceipt(BuildContext c, String? taskId) async {
  if (taskId == null || taskId.isEmpty) {
    c.toast('resources.sent');
    return;
  }
  await showDialog<void>(
    context: c,
    builder: (d) => AlertDialog(
      scrollable: true,
      title: Text(d.tr('resources.sent')),
      content: StackList([
        SelectableText(taskId),
        Text(d.tr('common.taskReceipt')),
      ]),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(d),
          child: Text(d.tr('common.close')),
        ),
      ],
    ),
  );
}
