import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../l10n/localizations.dart';
import 'api_client.dart';
import 'extensions.dart';
import 'session_controller.dart';

export 'package:material_ui/material_ui.dart'
    hide Notification, SearchController;
export 'package:go_router/go_router.dart';

export '../api/generated/api.dart' hide Page;
export '../l10n/localizations.dart';
export 'api_client.dart';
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
  String get school => param('school');
  String route(String name, [Map<String, String> params = const {}]) => Uri(
    path: '/$name',
    queryParameters: {if (school.isNotEmpty) 'school': school, ...params},
  ).toString();
  void visit(String name, [Map<String, String> params = const {}]) =>
      push<void>(route(name, params));
  void toast(String key) => ScaffoldMessenger.of(this)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(tr(key))));
}

Future<bool> confirm(BuildContext context, String message) async =>
    await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        scrollable: true,
        content: Text(c.tr(message)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(c).pop(false),
            child: Text(c.tr('common.cancel')),
          ),
          FilledButton(
            onPressed: () => Navigator.of(c).pop(true),
            child: Text(c.tr('common.confirm')),
          ),
        ],
      ),
    ) ??
    false;

class Run extends StatefulWidget {
  const Run(this.text, this.action, {super.key, this.filled = false});
  final String text;
  final Future<void> Function()? action;
  final bool filled;
  @override
  State<Run> createState() => _RunState();
}

class _RunState extends State<Run> {
  bool busy = false;
  Future<void> run() async {
    if (busy) return;
    setState(() => busy = true);
    try {
      await widget.action!();
    } catch (e) {
      if (mounted) context.toast(problemKey(e));
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final onTap = busy || widget.action == null ? null : run;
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
  const Load(this.load, this.display, {super.key});
  final Future<T> Function() load;
  final Widget Function(T, VoidCallback) display;
  @override
  State<Load<T>> createState() => _LoadState<T>();
}

class _LoadState<T> extends State<Load<T>> {
  late Future<T> future = Future.sync(widget.load);
  void refresh() {
    if (mounted) {
      setState(() {
        future = Future.sync(widget.load);
      });
    }
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<T>(
    future: future,
    builder: (context, snapshot) {
      if (snapshot.connectionState != ConnectionState.done) {
        return const Center(child: CircularProgressIndicator());
      }
      if (snapshot.hasError) {
        final error = snapshot.error!;
        return StackList([
          Text(context.tr(problemKey(error))),
          ...extensionErrorActions(context, error, refresh),
          TextButton(
            onPressed: refresh,
            child: Text(context.tr('common.retry')),
          ),
        ]);
      }
      return widget.display(snapshot.data as T, refresh);
    },
  );
}

typedef Slice<T> = ({List<T> items, String? next});

class Pages<T> extends StatefulWidget {
  const Pages(this.fetch, this.tile, {super.key});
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
  String? error;
  Object? rawError;
  @override
  void initState() {
    super.initState();
    load();
  }

  Future<void> load({bool reset = false}) async {
    if (!reset && loading) return;
    final id = ++generation;
    setState(() {
      if (reset) {
        rows.clear();
        cursor = null;
      }
      loading = true;
      error = null;
      rawError = null;
    });
    try {
      final page = await widget.fetch(cursor);
      if (mounted && generation == id) {
        rows.addAll(page.items);
        cursor = page.next;
      }
    } catch (e) {
      if (mounted && generation == id) {
        error = problemKey(e);
        rawError = e;
      }
    } finally {
      if (mounted && generation == id) setState(() => loading = false);
    }
  }

  @override
  Widget build(BuildContext context) => StackList([
    for (final item in rows)
      widget.tile(item, () {
        if (mounted) load(reset: true);
      }),
    if (loading)
      const Center(child: CircularProgressIndicator())
    else if (error != null) ...[
      Text(context.tr(error!)),
      if (rawError != null) ...extensionErrorActions(context, rawError!, load),
      TextButton(onPressed: load, child: Text(context.tr('common.retry'))),
    ] else if (cursor?.isNotEmpty ?? false)
      TextButton(onPressed: load, child: Text(context.tr('common.loadMore')))
    else if (rows.isEmpty)
      Text(context.tr('common.empty')),
  ]);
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
          padding: const EdgeInsetsDirectional.only(bottom: 10),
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
  Widget build(BuildContext context) => Card(
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsetsDirectional.fromSTEB(16, 12, 12, 4),
        child: StackList([
          Row(
            children: [
              Expanded(
                child: Text(
                  title,
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              ?menu,
            ],
          ),
          if (caption.isNotEmpty) Text(caption),
          if (actions.isNotEmpty) Wrap(spacing: 6, children: actions),
        ]),
      ),
    ),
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
  const Filtered(this.content, {super.key});
  final Widget Function(String) content;
  @override
  State<Filtered> createState() => _FilteredState();
}

class _FilteredState extends State<Filtered> {
  String search = '', pending = '';
  @override
  Widget build(BuildContext context) => StackList([
    Input(
      context.tr('search.placeholderShort'),
      (v) => pending = v,
      submit: (v) => setState(() => search = v.trim()),
    ),
    FilledButton(
      onPressed: () => setState(() => search = pending.trim()),
      child: Text(context.tr('common.search')),
    ),
    KeyedSubtree(key: ValueKey(search), child: widget.content(search)),
  ]);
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
