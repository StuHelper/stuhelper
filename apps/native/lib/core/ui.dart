import 'dart:async';

import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart' show Bidi, DateFormat;
import 'package:material_ui/material_ui.dart';

import '../l10n/localizations.dart';
import '../platform/file_bridge.dart';
import 'api_client.dart';
import 'surfaces.dart';
import 'scoped_image.dart' show ScopedPreview;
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
export 'router.dart' show ShSidebarDrawer, ShMenuButton;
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
    this.clock = DateTime.now,
    this.extensions = const [],
    required super.child,
  });
  final SessionController session;
  final DateTime Function() clock;
  final List<StuHelperNativeExtension> extensions;
  @override
  bool updateShouldNotify(AppScope oldWidget) => true;
}

extension CampusContext on BuildContext {
  DateTime get displayTime =>
      getInheritedWidgetOfExactType<AppScope>()?.clock() ?? DateTime.now();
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

  void finishPage([String? fallback]) {
    if (canPop()) {
      pop();
    } else {
      go(fallback ?? '/campus');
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
  const Run(
    this.text,
    this.action, {
    super.key,
    this.filled = false,
    this.icon,
    this.solid = false,
    this.compact = false,
    this.prefix,
    this.count,
    this.color,
  }) : exportAction = null;
  const Run.export(
    this.text,
    this.exportAction, {
    super.key,
    this.filled = false,
  }) : action = null,
       icon = null,
       solid = false,
       compact = false,
       prefix = null,
       count = null,
       color = null;
  final Object? icon;
  final bool solid, compact;
  final ShIconName? prefix;
  final int? count;
  final Color? color;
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
    if (_export?.inSystemPicker != true) unawaited(_export?.cancel());
    super.dispose();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (widget.exportAction != null && !TickerMode.valuesOf(context).enabled) {
      if (_export?.inSystemPicker != true) unawaited(_export?.cancel());
    }
  }

  bool busy = false;
  Future<void> run() async {
    if (busy) return;
    final panel = context.findAncestorStateOfType<_EditingPanelState>();
    if (panel != null && !panel.start()) return;
    setState(() => busy = true);
    try {
      final export = widget.exportAction;
      if (export == null) {
        await NativeRouteBody.run(context, widget.action!);
      } else {
        final s = context.session;
        final owner = (
          s.sessionEpoch,
          s.http.principal,
          s.schoolEpoch,
          s.denialEpoch,
        );
        final route = ModalRoute.of(context);
        bool valid() =>
            s.member &&
            !s.closing &&
            route?.isActive != false &&
            owner ==
                (s.sessionEpoch, s.http.principal, s.schoolEpoch, s.denialEpoch);
        final intent = _export = UserExport(
          runSystemPicker: (open) =>
              s.runSystemPicker<void>(open, waitForForeground: false),
          authorizeSave: () async {
            if (!valid()) return false;
            if (!s.foreground.value && !await s.awaitForeground()) return false;
            return valid() && s.foreground.value;
          },
        );
        await NativeRouteBody.run(context, () => export(intent));
      }
    } catch (e) {
      if (mounted) context.toast(problemKey(e));
    } finally {
      panel?.finish();
      _export = null;
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final onTap = busy || (widget.action == null && widget.exportAction == null)
        ? null
        : run;
    final text = Stack(
      alignment: Alignment.center,
      children: [
        Opacity(
          opacity: busy ? 0 : 1,
          child: widget.icon == null
              ? widget.prefix == null
                    ? Text(widget.text, textAlign: TextAlign.center)
                    : Row(
                        mainAxisSize: MainAxisSize.min,
                        spacing: 7,
                        children: [
                          ShIcon(widget.prefix!, size: 17),
                          Flexible(
                            child: Text(
                              widget.text,
                              textAlign: TextAlign.center,
                            ),
                          ),
                        ],
                      )
              : Row(
                  mainAxisSize: MainAxisSize.min,
                  spacing: 5,
                  children: [
                    shGlyph(
                      widget.icon!,
                      size: widget.compact ? 12 : 16,
                      filled: widget.solid,
                    ),
                    if (widget.count != null)
                      Flexible(
                        child: Text(
                          '${widget.count}',
                          style: TextStyle(
                            fontFeatures: tabular,
                            fontSize: widget.compact ? 11 : 13,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                  ],
                ),
        ),
        if (busy)
          TickerMode(
            enabled: ModalRoute.isCurrentOf(context) != false,
            child: SizedBox.square(
              dimension: 16,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                semanticsLabel: context.tr('common.loading'),
              ),
            ),
          ),
      ],
    );
    if (widget.icon != null) {
      return Tooltip(
        message: widget.text,
        child: TextButton(
          style: TextButton.styleFrom(
            foregroundColor: widget.color ?? context.secondary,
            minimumSize: widget.compact
                ? const Size(44, 44)
                : const Size(48, 48),
            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            padding: widget.compact
                ? EdgeInsets.zero
                : const EdgeInsets.symmetric(horizontal: 7),
          ),
          onPressed: onTap,
          child: text,
        ),
      );
    }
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
  }) : sliver = false,
       statusHeader = null;
  const Load.sliver(
    this.load,
    this.display, {
    super.key,
    this.protectedContent,
    this.fallback,
    this.statusHeader,
  }) : sliver = true;
  final Widget? fallback, statusHeader;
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
    if (mounted) setState(() => future = null);
  }

  @override
  Widget build(BuildContext context) => FutureBuilder<T>(
    future: future ??= start(),
    builder: (context, snapshot) {
      Widget wrap(Widget child) {
        if (!widget.sliver) return child;
        if (widget.statusHeader case final header?) {
          return slivers([PinnedHeaderSliver(child: header), box(child)]);
        }
        return box(child);
      }

      final preview =
          context.findAncestorWidgetOfExactType<ScopedPreview>() != null;
      if (snapshot.connectionState != ConnectionState.done) {
        return wrap(widget.fallback ?? ShCardSkeleton(compact: preview));
      }
      if (snapshot.hasError) {
        final error = ShErrorCard(snapshot.error!, refresh);
        if (preview && widget.fallback == null) {
          return LayoutBuilder(
            builder: (c, bounds) {
              if (!bounds.hasBoundedHeight && bounds.maxWidth >= 180) {
                return error;
              }
              return Center(
                child: IconButton(
                  icon: const ShIcon(ShIconName.image),
                  tooltip: c.tr('common.retry'),
                  onPressed: () => panel(
                    c,
                    c.tr(problemKey(snapshot.error!)),
                    Builder(
                      builder: (sheet) => ShErrorCard(snapshot.error!, () {
                        if (sheet.mounted &&
                            ModalRoute.isCurrentOf(sheet) == true) {
                          Navigator.pop(sheet);
                        }
                        if (mounted) refresh();
                      }),
                    ),
                  ),
                ),
              );
            },
          );
        }
        return wrap(widget.fallback ?? error);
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
              TextButton(
                onPressed: refresh,
                child: Text(c.tr('common.retry')),
              ),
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

/// Cursor navigation for a chooser inside an already scrolling form.
/// Only the displayed page is materialized. Replacing the query resets it.
class ChoicePages<T> extends StatefulWidget {
  const ChoicePages(this.fetch, this.display, {super.key});
  final Future<Slice<T>> Function(String?) fetch;
  final Widget Function(List<T>) display;
  @override
  State<ChoicePages<T>> createState() => _ChoicePagesState<T>();
}

class _ChoicePagesState<T> extends State<ChoicePages<T>> {
  final cursors = <String?>[null];
  @override
  Widget build(BuildContext c) => Load<Slice<T>>(
    () => widget.fetch(cursors.last),
    (page, _) => StackList([
      widget.display(page.items),
      if (cursors.length > 1 || page.next?.isNotEmpty == true)
        Wrap(
          alignment: WrapAlignment.center,
          children: [
            if (cursors.length > 1)
              TextButton(
                onPressed: () => setState(cursors.removeLast),
                child: Text(c.tr('common.back')),
              ),
            if (page.next?.isNotEmpty == true && !cursors.contains(page.next))
              TextButton(
                onPressed: () => setState(() => cursors.add(page.next)),
                child: Text(c.tr('common.next')),
              ),
          ],
        ),
    ]),
    key: ValueKey(cursors.last),
  );
}

class Pages<T> extends StatefulWidget {
  const Pages(
    this.fetch,
    this.tile, {
    super.key,
    this.columns = 1,
    this.gridPadding,
    this.grouped = false,
    this.indent = 12,
    this.masonry,
    this.ranked,
    this.groupBy,
    this.onError,
    this.onLoaded,
    this.emptyKey = 'common.empty',
    this.emptyBuilder,
  });
  final int columns;

  /// Insets around multi-column data rows, excluding status and paging controls.
  final EdgeInsetsGeometry? gridPadding;
  final bool grouped;
  final double indent;
  final double Function(T)? masonry;
  final Widget Function(int, Widget)? ranked;
  final String Function(T)? groupBy;
  final ValueChanged<Object?>? onError;
  final VoidCallback? onLoaded;
  final String emptyKey;
  final WidgetBuilder? emptyBuilder;
  final Future<Slice<T>> Function(String?) fetch;
  final Widget Function(T, VoidCallback) tile;
  @override
  State<Pages<T>> createState() => _PagesState<T>();
}

class _PagesState<T> extends State<Pages<T>> {
  int generation = 0;
  final seenCursors = <String>{};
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
    final root = context.findAncestorWidgetOfExactType<ShPageScaffold>()?.root;
    if (root != null ||
        route != null &&
            (route.sensitive || route.schoolScoped || route.protectedContent)) {
      owner = context.session;
      owner!.sensitive.addListener(invalidate);
      owner!.reconfirmed.addListener(recover);
      owner!.foreground.addListener(recover);
    }
    load(initial: true);
  }

  bool discarded = false;
  void recover() {
    final s = owner;
    if (s == null || !discarded || !s.foreground.value || !s.member) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted ||
          !discarded ||
          !s.foreground.value ||
          !s.member ||
          !TickerMode.valuesOf(context).enabled ||
          ModalRoute.isCurrentOf(context) == false ||
          context.findAncestorWidgetOfExactType<ShPageScaffold>()?.active ==
              false) {
        return;
      }
      discarded = false;
      unawaited(s.http.recover(() => load(reset: true)));
    });
  }

  void invalidate() {
    if (version == owner?.denialEpoch) return;
    discarded = discarded || rows.isNotEmpty;
    setState(() {
      rows.clear();
      cursor = null;
      seenCursors.clear();
    });
  }

  @override
  void dispose() {
    owner?.sensitive.removeListener(invalidate);
    owner?.reconfirmed.removeListener(recover);
    owner?.foreground.removeListener(recover);
    super.dispose();
  }

  Future<void> load({bool reset = false, bool initial = false}) async {
    if (!reset && loading) return;
    discarded = false;
    final id = ++generation;
    version = owner?.denialEpoch;
    setState(() {
      if (reset) {
        rows.clear();
        seenCursors.clear();
        cursor = null;
      }
      loading = true;
      rawError = null;
    });
    if (!initial) widget.onError?.call(null);
    try {
      final page = await Future.sync(
        () => NativeRouteBody.run(context, () => widget.fetch(cursor)),
      );
      if (mounted && generation == id && version == owner?.denialEpoch) {
        if (page.next?.isNotEmpty == true && !seenCursors.add(page.next!)) {
          throw const FormatException();
        }
        rows.addAll(page.items);
        cursor = page.next;
        widget.onError?.call(null);
        widget.onLoaded?.call();
      }
    } catch (e) {
      if (mounted &&
          generation == id &&
          (version == owner?.denialEpoch || statusOf(e) == 403)) {
        if (cursor != null && problemKey(e) == 'error.directory_cursor_stale') {
          await load(reset: true);
          return;
        }
        rawError = e;
        widget.onError?.call(e);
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
    // Bound the number of protected previews retained by each lazy child.
    final masonry = widget.masonry;
    final columns = masonry == null ? widget.columns : 10;
    final count = (rows.length + columns - 1) ~/ columns;
    return SliverList.builder(
      itemCount: count + 1,
      itemBuilder: (c, index) {
        if (index >= count - (masonry == null ? 2 : 0) &&
            cursor?.isNotEmpty == true &&
            !loading &&
            rawError == null &&
            version == owner?.denialEpoch &&
            !MediaQuery.accessibleNavigationOf(c)) {
          final id = generation;
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted &&
                generation == id &&
                version == owner?.denialEpoch &&
                TickerMode.valuesOf(context).enabled &&
                ModalRoute.isCurrentOf(context) != false &&
                context
                        .findAncestorWidgetOfExactType<ShPageScaffold>()
                        ?.active !=
                    false &&
                (context
                        .getInheritedWidgetOfExactType<AppScope>()
                        ?.session
                        .foreground
                        .value ??
                    true)) {
              unawaited(load());
            }
          });
        }
        if (index < count) {
          if (masonry != null) {
            final batch = rows.skip(index * columns).take(columns);
            return ShMasonryGrid([
              for (final item in batch)
                (height: masonry(item), child: widget.tile(item, refresh)),
            ]);
          }
          if (columns == 1) {
            var tile = widget.tile(rows[index], refresh);
            if (widget.ranked case final rank?) {
              tile = rank(index, tile);
            }
            if (widget.grouped) {
              return ShGroupItem(
                first: index == 0,
                last: index + 1 == count,
                indent: widget.indent,
                child: tile,
              );
            }
            final group = widget.groupBy;
            if (group == null ||
                index > 0 && group(rows[index - 1]) == group(rows[index])) {
              return tile;
            }
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const ShSectionBand(),
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
                  child: Text(
                    group(rows[index]),
                    style: Theme.of(c).textTheme.bodySmall
                        ?.copyWith(fontWeight: FontWeight.w500),
                  ),
                ),
                tile,
              ],
            );
          }
          final row = IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 7,
              children: [
                for (int i = index * columns; i < (index + 1) * columns; i++)
                  Expanded(
                    child: i < rows.length
                        ? widget.tile(rows[i], refresh)
                        : const SizedBox.shrink(),
                  ),
              ],
            ),
          );
          final padding = widget.gridPadding?.resolve(Directionality.of(c));
          if (padding == null) return row;
          return Padding(
            padding: padding.copyWith(
              top: index == 0 ? padding.top : 0,
              bottom: index == count - 1 ? padding.bottom : 0,
            ),
            child: row,
          );
        }
        if (loading) {
          if (masonry != null || columns > 1) {
            return const Row(
              spacing: 7,
              children: [
                Expanded(child: ShCardSkeleton()),
                Expanded(child: ShCardSkeleton()),
              ],
            );
          }
          return ShCardSkeleton(compact: widget.grouped);
        }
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
        if (rows.isEmpty) {
          return widget.emptyBuilder?.call(c) ??
              ShEmptyState(c.tr(widget.emptyKey));
        }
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
    this.leading,
  });
  final String title, caption;
  final VoidCallback? onTap;
  final List<Widget> actions;
  final Widget? menu, leading;
  @override
  Widget build(BuildContext context) => ShFeedRow(
    Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            if (leading != null) ...[leading!, const SizedBox(width: 8)],
            Expanded(
              child: Text(
                title,
                style: const TextStyle(
                  fontWeight: FontWeight.w500,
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
                fontFeatures: tabular,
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

class ShLabeledField extends StatelessWidget {
  const ShLabeledField(this.label, {super.key, required this.child});
  final String label;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      ExcludeSemantics(
        child: Text(
          label,
          style: Theme.of(context).textTheme.bodySmall
              ?.copyWith(fontSize: 12.5, fontWeight: FontWeight.w500),
        ),
      ),
      const SizedBox(height: 5),
      Semantics(label: label, child: child),
    ],
  );
}

class Choice<T> extends StatelessWidget {
  const Choice(
    this.label,
    this.value,
    this.options,
    this.select, {
    super.key,
    this.enabled = true,
  });
  final String label;
  final T? value;
  final Map<T, String> options;
  final ValueChanged<T> select;
  final bool enabled;
  @override
  Widget build(BuildContext context) => ShLabeledField(
    label,
    child: DropdownButtonFormField<T>(
      key: ValueKey(value),
      initialValue: options.containsKey(value) ? value : null,
      isExpanded: true,
      items: [
        for (final e in options.entries)
          DropdownMenuItem(
            value: e.key,
            child: Text(e.value, maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
      ],
      onChanged: enabled
          ? (v) {
              if (v != null) select(v);
            }
          : null,
    ),
  );
}

class Input extends StatelessWidget {
  const Input(
    this.label,
    this.onChanged, {
    super.key,
    this.initial = '',
    this.multiline = false,
    this.readOnly = false,
    this.secret = false,
    this.inlineIcon,
    this.submit,
    this.validator,
  });
  final FormFieldValidator<String>? validator;
  final String label, initial;
  final bool multiline, secret, readOnly;
  final ShIconName? inlineIcon;
  final ValueChanged<String> onChanged;
  final ValueChanged<String>? submit;
  @override
  Widget build(BuildContext context) => inlineIcon == null
      ? ShLabeledField(label, child: _InputField(this))
      : _InputField(this);
}

class _InputField extends StatefulWidget {
  const _InputField(this.input);
  final Input input;
  @override
  State<_InputField> createState() => _InputFieldState();
}

class _InputFieldState extends State<_InputField> {
  bool reveal = false;
  @override
  Widget build(BuildContext c) {
    final input = widget.input;
    return TextFormField(
      initialValue: input.initial,
      validator: input.validator,
      autovalidateMode: input.validator == null
          ? null
          : AutovalidateMode.onUserInteraction,
      readOnly: input.readOnly,
      obscureText: input.secret && !reveal,
      enableSuggestions: !input.secret,
      autocorrect: !input.secret,
      minLines: input.multiline ? 3 : 1,
      maxLines: input.multiline ? null : 1,
      decoration: InputDecoration(
        prefixIconConstraints: input.inlineIcon == null
            ? null
            : const BoxConstraints.tightFor(width: 40, height: 44),
        suffixIconConstraints: input.inlineIcon == null
            ? null
            : const BoxConstraints.tightFor(width: 40, height: 44),
        hintText: input.inlineIcon == null ? null : input.label,
        prefixIcon: input.inlineIcon == null
            ? null
            : Center(
                widthFactor: 1,
                child: ShIcon(
                  input.inlineIcon!,
                  size: 18,
                  color: c.tokens.label3,
                ),
              ),
        suffixIcon: !input.secret
            ? null
            : IconButton(
                tooltip: c.tr(
                  reveal ? 'common.hidePassword' : 'common.showPassword',
                ),
                icon: ShIcon(
                  reveal ? ShIconName.eye : ShIconName.eyeOff,
                  size: 20,
                ),
                onPressed: () => setState(() => reveal = !reveal),
              ),
      ),
      onChanged: input.onChanged,
      onFieldSubmitted: input.submit,
    );
  }
}

Future<void> editPanel(BuildContext context, String title, Widget child) =>
    showModalBottomSheet<void>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      enableDrag: false,
      builder: (_) => _EditingPanel(title, child),
    );

class _EditingPanel extends StatefulWidget {
  const _EditingPanel(this.title, this.child);
  final String title;
  final Widget child;
  @override
  State<_EditingPanel> createState() => _EditingPanelState();
}

class _EditingPanelState extends State<_EditingPanel> {
  late final _owner = (
    context.session.sessionEpoch,
    context.session.http.principal,
  );
  bool dirty = false, confirming = false, sending = false;

  bool start() {
    final s = context.session;
    if (sending ||
        !s.member ||
        s.closing ||
        !s.foreground.value ||
        _owner != (s.sessionEpoch, s.http.principal)) {
      return false;
    }
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() => sending = true);
    return true;
  }

  void finish() {
    if (mounted) setState(() => sending = false);
  }

  Future<void> leave() async {
    if (sending || confirming || !dirty) return;
    confirming = true;
    try {
      if (await confirm(context, 'common.leaveUnsaved') &&
          mounted &&
          ModalRoute.isCurrentOf(context) == true) {
        Navigator.pop(context);
      }
    } finally {
      confirming = false;
    }
  }

  @override
  Widget build(BuildContext c) => PopScope(
    canPop: !dirty && !sending,
    onPopInvokedWithResult: (popped, _) {
      if (!popped) unawaited(leave());
    },
    child: Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(c).bottom),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: AbsorbPointer(
          absorbing: sending,
          child: Form(
            onChanged: () {
              if (!dirty) setState(() => dirty = true);
            },
            child: StackList([
              Text(widget.title, style: Theme.of(c).textTheme.titleLarge),
              widget.child,
            ]),
          ),
        ),
      ),
    ),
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
    padding: const EdgeInsets.only(bottom: 2),
    child: ValueListenableBuilder(
      valueListenable: field,
      builder: (c, value, _) => TextField(
        controller: field,
        style: Theme.of(c).textTheme.bodySmall,
        textInputAction: TextInputAction.search,
        decoration: InputDecoration(
          hintText: widget.hint ?? c.tr('common.search'),
          hintMaxLines: 1,
          hintStyle: Theme.of(c).textTheme.bodySmall
              ?.copyWith(color: c.tokens.label3),
          prefixIcon: IconButton(
            tooltip: c.tr('common.search'),
            icon: const ShIcon(ShIconName.search, size: 14),
            onPressed: () => widget.onSubmit(field.text.trim()),
          ),
          suffixIcon: value.text.isEmpty
              ? null
              : IconButton(
                  tooltip: c.tr('common.clearSearch'),
                  icon: const ShIcon(ShIconName.x, size: 18),
                  onPressed: () {
                    field.clear();
                    widget.onSubmit('');
                  },
                ),
          filled: true,
          fillColor: c.tokens.fill,
          contentPadding: const EdgeInsets.symmetric(
            horizontal: 12,
            vertical: 4,
          ),
          prefixIconConstraints: const BoxConstraints.tightFor(
            width: 36,
            height: ShSharedTokens.controlSearch,
          ),
          suffixIconConstraints: const BoxConstraints.tightFor(
            width: 36,
            height: ShSharedTokens.controlSearch,
          ),
          enabledBorder: const OutlineInputBorder(
            borderSide: BorderSide.none,
            borderRadius: BorderRadius.all(
              Radius.circular(ShSharedTokens.pill),
            ),
          ),
          focusedBorder: OutlineInputBorder(
            borderSide: BorderSide(color: c.accent, width: 1.5),
            borderRadius: BorderRadius.circular(ShSharedTokens.pill),
          ),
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

String formatBytes(int bytes) {
  if (bytes < 1024) return '$bytes B';
  if (bytes < 1 << 20) {
    return '${(bytes / 1024).toStringAsFixed(1).replaceFirst(RegExp(r'\.0$'), '')} KB';
  }
  if (bytes < 1 << 30) return '${(bytes / (1 << 20)).toStringAsFixed(1)} MB';
  return '${(bytes / (1 << 30)).toStringAsFixed(2)} GB';
}

/// Keep sentence punctuation with user-authored text while aligning the
/// paragraph to the same leading edge as the rest of the card.
class ShContentText extends StatelessWidget {
  const ShContentText(this.value, {super.key, this.maxLines, this.style});
  final String value;
  final int? maxLines;
  final TextStyle? style;
  @override
  Widget build(BuildContext c) {
    final direction = Bidi.startsWithRtl(value)
        ? TextDirection.rtl
        : TextDirection.ltr;
    return Text(
      value,
      textDirection: direction,
      textAlign: direction == Directionality.of(c)
          ? TextAlign.start
          : TextAlign.end,
      maxLines: maxLines,
      overflow: maxLines == null ? null : TextOverflow.ellipsis,
      style: style ?? Theme.of(c).textTheme.bodyMedium,
    );
  }
}

String relativeTime(BuildContext c, DateTime instant) {
  final age = c.displayTime.difference(instant);
  if (!age.isNegative) {
    if (age.inMinutes < 1) return c.tr('common.justNow');
    if (age.inHours < 1) {
      return c.tr('common.minutesAgo', {'count': age.inMinutes});
    }
    if (age.inDays < 1) return c.tr('common.hoursAgo', {'count': age.inHours});
  }
  final local = instant.toLocal();
  final locale = Localizations.localeOf(c).toString();
  return (local.year == c.displayTime.year
          ? DateFormat.MMMd(locale)
          : DateFormat.yMMMd(locale))
      .format(local);
}

// Root-navigator sheets can outlive the school page that opened them.
// Expire both the sheet and any nested option list with their original owner.
Future<T?> showScopedSheet<T>(BuildContext context, WidgetBuilder builder) {
  final s = context.session;
  final owner = (s.sessionEpoch, s.schoolEpoch, s.denialEpoch);
  return showModalBottomSheet<T>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    isScrollControlled: true,
    builder: (sheet) => ListenableBuilder(
      listenable: Listenable.merge([
        s.schoolChanges,
        s.sensitive,
        s.foreground,
      ]),
      builder: (c, child) {
        if (context.mounted &&
            s.foreground.value &&
            owner == (s.sessionEpoch, s.schoolEpoch, s.denialEpoch)) {
          return child!;
        }
        if (ModalRoute.isCurrentOf(c) == true) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (c.mounted && ModalRoute.isCurrentOf(c) == true) {
              Navigator.pop(c);
            }
          });
        }
        return const SizedBox.shrink();
      },
      child: Builder(builder: builder),
    ),
  );
}

abstract final class ShOptionSheet {
  static Future<T?> open<T>(
    BuildContext context,
    String title,
    T? value,
    Map<T, String> options,
  ) => showScopedSheet<T>(
    context,
    (c) => SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const ShSheetHandle(),
            ShSectionHeader(title),
            for (final entry in options.entries)
              ListTile(
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                selected: entry.key == value,
                selectedColor: c.accent,
                selectedTileColor: c.soft,
                title: Text(
                  entry.value,
                  style: TextStyle(
                    fontWeight: entry.key == value
                        ? FontWeight.w500
                        : FontWeight.w400,
                  ),
                ),
                trailing: entry.key == value
                    ? const ShIcon(ShIconName.check)
                    : null,
                onTap: () => Navigator.pop(c, entry.key),
              ),
            const SizedBox(height: 12),
          ],
        ),
      ),
    ),
  );
}

class ShSelectRow<T> extends StatelessWidget {
  const ShSelectRow(
    this.title,
    this.value,
    this.options,
    this.select, {
    super.key,
    this.icon,
    this.slot = 0,
  });
  final String title;
  final T? value;
  final Map<T, String> options;
  final ValueChanged<T> select;
  final Object? icon;
  final int slot;
  @override
  Widget build(BuildContext c) => ShCompactRow(
    title,
    icon: icon,
    value: options[value] ?? c.tr('common.choose'),
    onTap: () async {
      final next = await ShOptionSheet.open(c, title, value, options);
      if (c.mounted && next != null) select(next);
    },
  );
}

class ShFilterButton extends StatelessWidget {
  const ShFilterButton(
    this.count,
    this.open, {
    super.key,
    this.compact = false,
  });
  final bool compact;
  final int count;
  final VoidCallback open;
  @override
  Widget build(BuildContext c) => compact
      ? ShNavButton(
          Badge(
            isLabelVisible: count > 0,
            label: Text('$count'),
            child: const ShIcon(ShIconName.slidersHorizontal, size: 17),
          ),
          c.tr('common.filters'),
          open,
        )
      : TextButton(
          style: TextButton.styleFrom(
            backgroundColor: count > 0 ? c.soft : c.tokens.surfaceSunken,
            minimumSize: const Size(44, 44),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 10),
            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            foregroundColor: count > 0 ? c.accent : c.tokens.label,
          ),
          onPressed: open,
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 4,
            children: [
              const ShIcon(ShIconName.slidersHorizontal, size: 15),
              Flexible(
                child: Text(
                  c.tr('common.filters'),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontSize: 13),
                ),
              ),
              if (count > 0)
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 5,
                    vertical: 1,
                  ),
                  decoration: BoxDecoration(
                    color: c.tokens.buttonFill,
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: Text(
                    '$count',
                    style: TextStyle(
                      color: c.tokens.onAccent,
                      fontFeatures: tabular,
                      fontSize: 11,
                    ),
                  ),
                ),
            ],
          ),
        );
}

abstract final class ShFilterSheet {
  static Future<bool> open(
    BuildContext context, {
    required StatefulWidgetBuilder builder,
    required VoidCallback reset,
  }) async {
    final s = context.session, epoch = s.schoolEpoch, auth = s.denialEpoch;
    final applied = await showScopedSheet<bool>(
      context,
      (c) => SafeArea(
        child: SingleChildScrollView(
          padding: EdgeInsets.fromLTRB(
            16,
            0,
            16,
            16 + MediaQuery.viewInsetsOf(c).bottom,
          ),
          child: StatefulBuilder(
            builder: (c, set) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const ShSheetHandle(),
                ShSectionHeader(c.tr('common.filters')),
                builder(c, set),
                const SizedBox(height: 12),
                Row(
                  spacing: 8,
                  children: [
                    Expanded(
                      child: TextButton(
                        onPressed: () => set(reset),
                        child: Text(c.tr('common.clearFilters')),
                      ),
                    ),
                    Expanded(
                      child: FilledButton(
                        onPressed: () => Navigator.pop(c, true),
                        child: Text(c.tr('common.applyFilters')),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
    return applied == true &&
        context.mounted &&
        epoch == s.schoolEpoch &&
        auth == s.denialEpoch;
  }
}
