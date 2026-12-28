import 'ui.dart';
import 'router.dart';

extension SurfaceContext on BuildContext {
  bool get dark => Theme.of(this).brightness == Brightness.dark;
  Color get accent => dark ? ShDarkTokens.accent : ShLightTokens.accent;
  Color get soft => dark ? ShDarkTokens.accentSoft : ShLightTokens.accentSoft;
  Color get secondary => dark ? ShDarkTokens.label2 : ShLightTokens.label2;
  Color get surface => dark ? ShDarkTokens.surface : ShLightTokens.surface;
  AppRouteMeta meta(String name) =>
      routes[name] ??
      extensions.map((e) => e.routes[name]).whereType<AppRouteMeta>().single;
  bool allowed(String name) => meta(name).allows(session);
  bool enabled(String name) => meta(name).enabled(session);
  String title(String name) => tr(meta(name).titleKey);
  List<NativeSlotEntry> entries(MobileSlot slot) {
    final result = [
      for (final ext in extensions)
        for (final item in ext.entries)
          if (item.slot == slot && allowed(item.route)) item,
    ];
    final ordered = result.indexed.toList()
      ..sort((a, b) {
        final priority = a.$2.order.compareTo(b.$2.order);
        return priority == 0 ? a.$1.compareTo(b.$1) : priority;
      });
    return [for (final (_, entry) in ordered) entry];
  }

  String slotTitle(NativeSlotEntry e) =>
      tr(e.labelKey ?? meta(e.route).titleKey);
  Widget slotRow(NativeSlotEntry e) => ShCompactRow(
    slotTitle(e),
    icon: e.icon.data,
    onTap: () => visit(e.route, e.params),
  );
  Widget routeRow(
    String name,
    IconData icon, {
    String? label,
    Map<String, String> params = const {},
  }) => ShCompactRow(
    label ?? title(name),
    icon: icon,
    onTap: () => visit(name, params),
  );
}

Widget box(Widget child) => SliverToBoxAdapter(child: child);
Widget slivers(List<Widget> children) => SliverMainAxisGroup(slivers: children);

// Keep the epoch of the mounted page, not of a later rebuild or button tap.
class NativeRouteBody extends StatefulWidget {
  const NativeRouteBody({
    super.key,
    required this.schoolScoped,
    required this.sensitive,
    required this.protectedContent,
    required this.sliver,
    required this.builder,
  });
  final bool schoolScoped, sensitive, protectedContent, sliver;
  final WidgetBuilder builder;

  static T run<T>(BuildContext context, T Function() action) {
    final page = context.findAncestorStateOfType<_NativeRouteBodyState>();
    if (page == null || !page.widget.schoolScoped) return action();
    return context.session.http.inSchool(page.version, action);
  }

  @override
  State<NativeRouteBody> createState() => _NativeRouteBodyState();
}

class _NativeRouteBodyState extends State<NativeRouteBody> {
  late final version = context.session.schoolEpoch;

  @override
  Widget build(BuildContext context) {
    if (!widget.schoolScoped) return widget.builder(context);
    final session = context.session;
    return ListenableBuilder(
      listenable: session.schoolChanges,
      builder: (c, _) {
        if (version != session.schoolEpoch) {
          const empty = SizedBox.shrink();
          return widget.sliver ? box(empty) : empty;
        }
        return session.http.inSchool(version, () => widget.builder(c));
      },
    );
  }
}

/// Marks successful content only. Sliver builders must return a sliver and
/// preserve its scroll geometry. Global overlays stay outside this subtree.
class ProtectedContentScope extends StatefulWidget {
  const ProtectedContentScope({super.key, required this.child})
    : sliver = false;
  const ProtectedContentScope.sliver({super.key, required this.child})
    : sliver = true;
  final Widget child;
  final bool sliver;

  @override
  State<ProtectedContentScope> createState() => _ProtectedContentState();
}

class _ProtectedContentState extends State<ProtectedContentScope> {
  late final session = context.session;
  late final account =
      context
          .findAncestorStateOfType<State<ScopedRouteContent<Object?>>>()
          ?.widget
          .schoolScoped ==
      false;
  int get currentGeneration =>
      account ? session.accountGeneration : session.sensitive.value;
  late final generation = currentGeneration;

  @override
  Widget build(BuildContext context) {
    if (context.findAncestorWidgetOfExactType<ProtectedContentScope>() !=
        null) {
      return widget.child;
    }
    return ListenableBuilder(
      listenable: Listenable.merge([session.sensitive, session.foreground]),
      builder: (c, _) {
        if (!session.foreground.value ||
            !session.member ||
            currentGeneration != generation) {
          const empty = SizedBox.shrink();
          return widget.sliver ? box(empty) : empty;
        }
        final active = TickerMode.valuesOf(c).enabled;
        var content = widget.child;
        for (final ext in c.extensions) {
          final wrap = ext.protectedContentBuilder;
          if (wrap != null) {
            content = wrap(c, content, sliver: widget.sliver, active: active);
          }
        }
        return widget.sliver || identical(content, widget.child)
            ? content
            : ClipRect(child: content);
      },
    );
  }
}

/// Wrap the successful body of a page. The child can be a box or a sliver.
class ShPageTitle extends StatefulWidget {
  const ShPageTitle({super.key, required this.title, required this.child});
  final String title;
  final Widget child;

  @override
  State<ShPageTitle> createState() => _ShPageTitleState();
}

class _ShPageTitleState extends State<ShPageTitle> {
  late final page = context.findAncestorStateOfType<_ShPageState>();

  @override
  void initState() {
    super.initState();
    page?.bindTitle(this);
  }

  @override
  void didUpdateWidget(ShPageTitle oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.title != widget.title) page?.bindTitle(this);
  }

  @override
  void dispose() {
    if (page?.titleOwner == this) page?.bindTitle(null);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

class ShPageScaffold extends StatefulWidget {
  const ShPageScaffold({
    super.key,
    required this.title,
    required this.slivers,
    this.root,
    this.active = true,
    this.actions = const [],
    this.onRefresh,
  });
  final String title;
  final String? root;
  final bool active;
  final List<Widget> slivers, actions;
  final Future<void> Function()? onRefresh;
  @override
  State<ShPageScaffold> createState() => _ShPageState();
}

class _ShPageState extends State<ShPageScaffold> {
  final scroll = ScrollController();
  late final session = context.session;
  _ShPageTitleState? titleOwner;
  String? bodyTitle;

  void bindTitle(_ShPageTitleState? owner) {
    titleOwner = owner;
    // The body mounts after the app bar. Only the latest mounted body may
    // publish a title when this frame finishes.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || titleOwner != owner) return;
      final title = owner?.widget.title.trim();
      if (title != bodyTitle) setState(() => bodyTitle = title);
    });
  }

  void clearTitle() {
    titleOwner = null;
    if (bodyTitle != null) setState(() => bodyTitle = null);
  }

  @override
  void initState() {
    super.initState();
    if (widget.root == null) session.sensitive.addListener(clearTitle);
    if (widget.root != null) session.scrollTop.addListener(top);
  }

  void top() {
    if (widget.active &&
        widget.root == session.scrollTop.value &&
        scroll.hasClients) {
      scroll.animateTo(
        0,
        duration: const Duration(milliseconds: 250),
        curve: ShSharedTokens.easeOut,
      );
    }
  }

  @override
  void dispose() {
    if (widget.root == null) session.sensitive.removeListener(clearTitle);
    if (widget.root != null) session.scrollTop.removeListener(top);
    scroll.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext c) {
    final root = widget.root;
    final showTitle =
        bodyTitle?.isNotEmpty == true &&
        widget.active &&
        TickerMode.valuesOf(c).enabled &&
        ModalRoute.isCurrentOf(c) != false;
    final view = CustomScrollView(
      controller: scroll,
      physics: const AlwaysScrollableScrollPhysics(),
      slivers: [
        SliverAppBar(
          titleTextStyle: Theme.of(c).textTheme.titleMedium,
          pinned: true,
          automaticallyImplyLeading: root == null,
          titleSpacing: ShSharedTokens.spacePage,
          title: root == null || root == 'me'
              ? Text(
                  showTitle ? bodyTitle! : widget.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                )
              : _SchoolPill(root == 'campus' ? '' : widget.title),
          actions: [
            if (root == 'study' && c.enabled('schedule'))
              IconButton(
                tooltip: c.title('schedule'),
                icon: const Icon(Icons.calendar_month_outlined),
                onPressed: () => c.visit('schedule'),
              ),
            if ((root == 'campus' || root == 'square') && c.enabled('search'))
              IconButton(
                tooltip: c.tr('common.search'),
                icon: const Icon(Icons.search),
                onPressed: () => c.visit('search'),
              ),
            if (root != null && c.enabled('notifications'))
              IconButton(
                tooltip: c.title('notifications'),
                onPressed: () => c.visit('notifications'),
                icon: const ShBadge(
                  child: Icon(Icons.notifications_none_outlined),
                ),
              ),
            if (root == 'me')
              IconButton(
                tooltip: c.title('settings'),
                onPressed: () => c.visit('settings'),
                icon: const Icon(Icons.settings_outlined),
              ),
            ...widget.actions,
          ],
        ),
        SliverPadding(
          padding: const EdgeInsets.all(ShSharedTokens.spacePage),
          sliver: slivers(widget.slivers),
        ),
      ],
    );
    return Scaffold(
      body: SafeArea(
        top: false,
        bottom: root == null,
        child: widget.onRefresh == null
            ? view
            : RefreshIndicator(onRefresh: widget.onRefresh!, child: view),
      ),
    );
  }
}

class _SchoolPill extends StatelessWidget {
  const _SchoolPill(this.prefix);
  final String prefix;
  @override
  Widget build(BuildContext c) {
    final school = c.session.currentSchool;
    final label = school == null
        ? c.tr('home.chooseSchool')
        : school.shortName.isEmpty
        ? school.name
        : school.shortName;
    return Row(
      children: [
        if (prefix.isNotEmpty)
          Flexible(
            child: Text(prefix, maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
        if (prefix.isNotEmpty) const SizedBox(width: 6),
        Flexible(
          flex: 2,
          child: TextButton(
            style: TextButton.styleFrom(
              backgroundColor: c.soft,
              padding: const EdgeInsetsDirectional.only(start: 10, end: 4),
            ),
            onPressed: () => ShSchoolPickerSheet.open(c),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Flexible(
                  child: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                const Icon(Icons.expand_more, size: 18),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

class ShCard extends StatelessWidget {
  const ShCard(
    this.child, {
    super.key,
    this.onTap,
    this.inset = ShSharedTokens.spaceCard,
    this.color,
  });
  final Widget child;
  final VoidCallback? onTap;
  final double inset;
  final Color? color;
  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.only(bottom: ShSharedTokens.spaceItem),
    child: Material(
      color: color ?? c.surface,
      clipBehavior: Clip.antiAlias,
      borderRadius: BorderRadius.circular(ShSharedTokens.radiusSm),
      child: InkWell(
        onTap: onTap,
        child: Padding(padding: EdgeInsets.all(inset), child: child),
      ),
    ),
  );
}

class ShSectionHeader extends StatelessWidget {
  const ShSectionHeader(this.text, {super.key, this.action});
  final String text;
  final Widget? action;
  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.fromLTRB(3, 6, 3, 6),
    child: Row(
      children: [
        Expanded(
          child: Text(
            text,
            style: const TextStyle(
              fontSize: ShSharedTokens.textTitle,
              fontWeight: FontWeight.w700,
            ),
          ),
        ),
        ?action,
      ],
    ),
  );
}

class ShCompactRow extends StatelessWidget {
  const ShCompactRow(
    this.text, {
    super.key,
    this.caption = '',
    this.icon,
    this.onTap,
    this.trailing,
  });
  final String text, caption;
  final IconData? icon;
  final VoidCallback? onTap;
  final Widget? trailing;
  @override
  Widget build(BuildContext c) => InkWell(
    onTap: onTap,
    child: ConstrainedBox(
      constraints: const BoxConstraints(minHeight: ShSharedTokens.controlMain),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 10),
        child: Row(
          children: [
            if (icon != null) ...[
              DecoratedBox(
                decoration: BoxDecoration(
                  color: c.soft,
                  borderRadius: BorderRadius.circular(ShSharedTokens.radiusXs),
                ),
                child: Padding(
                  padding: const EdgeInsets.all(6),
                  child: Icon(icon, size: 18, color: c.accent),
                ),
              ),
              const SizedBox(width: 10),
            ],
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    text,
                    style: const TextStyle(
                      fontSize: ShSharedTokens.textBody,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  if (caption.isNotEmpty)
                    Text(
                      caption,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: ShSharedTokens.textSm,
                        color: c.secondary,
                      ),
                    ),
                ],
              ),
            ),
            if (trailing != null)
              trailing!
            else if (onTap != null)
              Icon(Icons.chevron_right, size: 19, color: c.secondary),
          ],
        ),
      ),
    ),
  );
}

class ShPillBar extends StatelessWidget {
  const ShPillBar(this.items, this.value, this.select, {super.key});
  final Map<String, String> items;
  final String value;
  final ValueChanged<String> select;
  @override
  Widget build(BuildContext c) => SingleChildScrollView(
    scrollDirection: Axis.horizontal,
    child: Row(
      children: [
        for (final e in items.entries)
          Padding(
            padding: const EdgeInsetsDirectional.only(end: 4),
            child: Semantics(
              selected: e.key == value,
              child: TextButton(
                style: TextButton.styleFrom(
                  minimumSize: const Size(46, ShSharedTokens.controlCompact),
                  foregroundColor: e.key == value ? c.accent : c.secondary,
                  backgroundColor: e.key == value ? c.soft : null,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                ),
                onPressed: () => select(e.key),
                child: Text(
                  e.value,
                  style: TextStyle(
                    fontWeight: e.key == value
                        ? FontWeight.w700
                        : FontWeight.w500,
                  ),
                ),
              ),
            ),
          ),
      ],
    ),
  );
}

class ShBadge extends StatelessWidget {
  const ShBadge({super.key, required this.child});
  final Widget child;
  @override
  Widget build(BuildContext c) => ValueListenableBuilder(
    valueListenable: c.session.unreadCount,
    builder: (_, n, child) => Badge(
      isLabelVisible: n != null && n > 0,
      backgroundColor: c.dark
          ? ShDarkTokens.badgeFill
          : ShLightTokens.badgeFill,
      label: n == null ? null : Text(n > 99 ? '99+' : '$n'),
      child: child,
    ),
    child: child,
  );
}

class ShIconTile extends StatelessWidget {
  const ShIconTile(this.text, this.icon, this.action, {super.key});
  final String text;
  final IconData icon;
  final VoidCallback action;
  @override
  Widget build(BuildContext c) => InkWell(
    onTap: action,
    borderRadius: BorderRadius.circular(ShSharedTokens.radiusSm),
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 2),
      child: Column(
        children: [
          CircleAvatar(
            backgroundColor: c.soft,
            foregroundColor: c.accent,
            child: Icon(icon, size: 21),
          ),
          const SizedBox(height: 5),
          Text(
            text,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.center,
            style: const TextStyle(
              fontSize: ShSharedTokens.textSm,
              fontWeight: FontWeight.w600,
            ),
          ),
        ],
      ),
    ),
  );
}

class ShEmptyState extends StatelessWidget {
  const ShEmptyState(
    this.message, {
    super.key,
    this.action,
    this.icon = Icons.inbox_outlined,
  });
  final String message;
  final Widget? action;
  final IconData icon;
  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.all(ShSharedTokens.spaceSection),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, color: c.secondary),
        const SizedBox(height: 6),
        Text(
          message,
          textAlign: TextAlign.center,
          style: TextStyle(color: c.secondary),
        ),
        ?action,
      ],
    ),
  );
}

class ShErrorCard extends StatelessWidget {
  const ShErrorCard(this.error, this.retry, {super.key});
  final Object error;
  final VoidCallback retry;
  @override
  Widget build(BuildContext c) => ShCard(
    Column(
      children: [
        Text(c.tr(problemKey(error)), style: TextStyle(color: c.secondary)),
        ...extensionErrorActions(c, error, retry),
        TextButton.icon(
          onPressed: retry,
          icon: const Icon(Icons.refresh),
          label: Text(c.tr('common.retry')),
        ),
      ],
    ),
  );
}

Widget accessPrompt(BuildContext c, String target) {
  final s = c.session;
  if (!s.member) {
    return ShCard(
      ShEmptyState(
        c.tr('account.signInHint'),
        icon: Icons.person_outline,
        action: FilledButton(
          key: const ValueKey('sign-in'),
          onPressed: () => c.visit(target),
          child: Text(c.tr('auth.login')),
        ),
      ),
    );
  }
  if (s.loadingSchools) return const LinearProgressIndicator();
  if (s.schoolsError case final error?) {
    return ShEmptyState(
      c.tr(error),
      action: Run(c.tr('common.retry'), s.loadSchools),
    );
  }
  return ShEmptyState(
    c.tr(s.schools.isEmpty ? 'browse.noSchool' : 'home.chooseSchool'),
    icon: Icons.school_outlined,
    action: Run(c.tr('catalog.school'), () => ShSchoolPickerSheet.open(c)),
  );
}

class ShSchoolPickerSheet extends StatefulWidget {
  const ShSchoolPickerSheet({super.key});
  static Future<void> open(BuildContext c) async {
    final s = c.session;
    if (s.schools.isEmpty && !s.loadingSchools) await s.loadSchools();
    if (!c.mounted) return;
    final choice = await showModalBottomSheet<({String slug, bool save})>(
      context: c,
      isScrollControlled: true,
      useRootNavigator: true,
      useSafeArea: true,
      builder: (_) => const ShSchoolPickerSheet(),
    );
    if (choice == null) {
      s.cancelIntent();
      return;
    }
    try {
      await s.chooseSchool(choice.slug, makeDefault: choice.save);
    } catch (e) {
      if (c.mounted) c.toast(problemKey(e));
    }
  }

  @override
  State<ShSchoolPickerSheet> createState() => _PickerState();
}

class _PickerState extends State<ShSchoolPickerSheet> {
  String query = '';
  bool save = false;
  @override
  Widget build(BuildContext c) {
    final s = c.session;
    final items = s.schools
        .where(
          (item) => [
            item.name,
            item.code,
            item.slug,
            item.englishName,
            item.shortName,
          ].any((v) => v.toLowerCase().contains(query)),
        )
        .toList();
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.fromLTRB(
          12,
          4,
          12,
          MediaQuery.viewInsetsOf(c).bottom,
        ),
        child: FractionallySizedBox(
          heightFactor: .8,
          child: Column(
            children: [
              ShSectionHeader(c.tr('home.chooseSchool')),
              if (s.schoolsError case final error?)
                Text(
                  c.tr(error),
                  style: TextStyle(color: Theme.of(c).colorScheme.error),
                ),
              TextField(
                decoration: InputDecoration(
                  prefixIcon: const Icon(Icons.search),
                  hintText: c.tr('common.search'),
                ),
                onChanged: (v) =>
                    setState(() => query = v.trim().toLowerCase()),
              ),
              if (s.member)
                CheckboxListTile(
                  value: save,
                  onChanged: (v) => setState(() => save = v!),
                  title: Text(c.tr('home.makeDefault')),
                ),
              Expanded(
                child: items.isEmpty
                    ? ShEmptyState(c.tr('common.empty'))
                    : ListView.builder(
                        itemCount: items.length,
                        itemBuilder: (_, i) {
                          final school = items[i];
                          return ShCompactRow(
                            school.name,
                            caption: school.code,
                            icon: school.slug == s.http.school
                                ? Icons.check_circle
                                : Icons.school_outlined,
                            onTap: () => Navigator.pop(c, (
                              slug: school.slug,
                              save: save,
                            )),
                          );
                        },
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
