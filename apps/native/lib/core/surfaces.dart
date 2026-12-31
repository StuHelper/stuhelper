import 'package:flutter/foundation.dart' show mapEquals;
import 'package:flutter/services.dart' show SystemUiOverlayStyle;

import 'ui.dart';
import 'router.dart';

extension SurfaceContext on BuildContext {
  bool get dark => Theme.of(this).brightness == Brightness.dark;
  Color get accent => tokens.accent;
  Color get soft => tokens.accentSoft;
  Color get secondary => tokens.label2;
  Color get surface => tokens.surface;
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

  // Extensions have first priority, in stable order. The same list feeds
  // both the quick grid and the overflow directory.
  List<HomeService> get homeServices => [
    for (final item in entries(MobileSlot.homeServices))
      (
        title: slotTitle(item),
        icon: item.icon.glyph,
        open: () => visit(item.route, item.params),
        entry: item,
      ),
    for (final (route, icon, label) in const [
      ('compare', ShIconName.arrowLeftRight, 'mobile.compare'),
      ('wiki', ShIconName.bookOpen, 'search.kinds.wiki'),
      ('groups', ShIconName.usersRound, null),
      ('campusDirectory', ShIconName.mapPin, 'mobile.directory'),
      ('recentCourses', ShIconName.history, 'browse.recentlyViewed'),
    ])
      if (enabled(route) && (route != 'compare' || enabled('courses')))
        (
          title: label == null ? title(route) : tr(label),
          icon: icon,
          open: () => visit(route),
          entry: null,
        ),
  ];

  List<NativeSlotEntry> distinctEntries(List<MobileSlot> slots) {
    final result = <NativeSlotEntry>[];
    for (final slot in slots) {
      for (final item in entries(slot)) {
        if (!result.any(
          (e) => e.route == item.route && mapEquals(e.params, item.params),
        )) {
          result.add(item);
        }
      }
    }
    return result;
  }

  String slotTitle(NativeSlotEntry e) =>
      tr(e.labelKey ?? meta(e.route).titleKey);
  Widget slotRow(NativeSlotEntry e) => ShCompactRow(
    slotTitle(e),
    icon: e.icon.glyph,
    caption: e.subtitleKey == null ? '' : tr(e.subtitleKey!),
    trailing: e.badgeKey == null
        ? null
        : ConstrainedBox(
            constraints: BoxConstraints(
              maxWidth: MediaQuery.sizeOf(this).width * .3,
            ),
            child: slotBadge(e),
          ),
    onTap: () => visit(e.route, e.params),
  );
  Widget slotBadge(NativeSlotEntry e) => ShStatusPill(
    tr(e.badgeKey!),
    tone: switch (e.status) {
      NativeSlotStatus.verified => ShTone.success,
      NativeSlotStatus.pending => ShTone.info,
      NativeSlotStatus.warning => ShTone.warning,
      _ => ShTone.neutral,
    },
  );
  Widget routeRow(
    String name,
    Object icon, {
    String? label,
    String? value,
    Map<String, String> params = const {},
  }) => ShCompactRow(
    label ?? title(name),
    icon: icon,
    value: value,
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
  late int version = context.session.schoolEpoch;
  late bool initiallyEmpty = context.session.http.school.isEmpty;

  @override
  Widget build(BuildContext context) {
    if (!widget.schoolScoped) return widget.builder(context);
    final session = context.session;
    return ListenableBuilder(
      listenable: Listenable.merge([session.schoolChanges, session.navigation]),
      builder: (c, _) {
        if (initiallyEmpty && session.http.school.isNotEmpty) {
          version = session.schoolEpoch;
          initiallyEmpty = false;
        }
        if (version != session.schoolEpoch) {
          const empty = SizedBox.shrink();
          return widget.sliver ? box(empty) : empty;
        }
        return KeyedSubtree(
          key: ValueKey(version),
          child: session.http.inSchool(version, () => widget.builder(c)),
        );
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
        if (!session.member ||
            currentGeneration != generation ||
            (!session.foreground.value && !session.inSystemPicker)) {
          const empty = SizedBox.shrink();
          return widget.sliver ? box(empty) : empty;
        }
        final active =
            session.foreground.value && TickerMode.valuesOf(c).enabled;
        var content = widget.child;
        for (final ext in c.extensions) {
          final wrap = ext.protectedContentBuilder;
          if (wrap != null) {
            content = wrap(c, content, sliver: widget.sliver, active: active);
          }
        }
        final wrapped = widget.sliver || identical(content, widget.child)
            ? content
            : ClipRect(child: content);
        return widget.sliver
            ? SliverOffstage(
                offstage: !session.foreground.value,
                sliver: wrapped,
              )
            : Offstage(offstage: !session.foreground.value, child: wrapped);
      },
    );
  }
}

/// Wrap the successful body of a page. The child can be a box or a sliver.
class ShPageTitle extends StatefulWidget {
  const ShPageTitle({
    super.key,
    required this.title,
    required this.child,
    this.actions = const [],
  });
  final List<Widget> actions;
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
    if (oldWidget.title != widget.title || page?.titleOwner != this) {
      page?.bindTitle(this);
    }
  }

  @override
  void dispose() {
    if (page?.titleOwner == this) page?.bindTitle(null);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

/// Only show a saved state when the server has acknowledged a draft.
class ShDraftStatus extends StatelessWidget {
  const ShDraftStatus({
    super.key,
    required this.dirty,
    required this.busy,
    this.saved = false,
    this.error,
  });
  final bool dirty, busy, saved;
  final String? error;
  @override
  Widget build(BuildContext c) {
    final message = busy
        ? 'common.loading'
        : error ??
              (dirty
                  ? 'profile.unsaved'
                  : saved
                  ? 'academic.editor.draftSaved'
                  : null);
    if (message == null) return const SizedBox.shrink();
    return Semantics(
      liveRegion: true,
      child: Text(
        c.tr(message),
        style: Theme.of(c).textTheme.bodySmall?.copyWith(
          color: !busy && error != null ? c.tokens.danger : c.secondary,
        ),
      ),
    );
  }
}

class ShPageScaffold extends StatefulWidget {
  const ShPageScaffold({
    super.key,
    required this.title,
    required this.slivers,
    this.root,
    this.fullBleed = false,
    this.leading,
    this.active = true,
    this.actions = const [],
    this.bottomBar,
    this.onRefresh,
  });
  final String title;
  final String? root;
  final bool fullBleed;
  final Widget? leading, bottomBar;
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
  late int _accountEpoch = session.accountGeneration;

  void bindTitle(_ShPageTitleState? owner) {
    _accountEpoch = session.accountGeneration;
    titleOwner = owner;
    // The body mounts after the app bar. Only the latest mounted body may
    // publish a title when this frame finishes.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || titleOwner != owner) return;
      final title = owner?.widget.title.trim();
      if (title != bodyTitle || owner?.widget.actions.isNotEmpty == true) {
        setState(() => bodyTitle = title);
      }
    });
  }

  void clearTitle() {
    final owner = titleOwner;
    if (owner != null &&
        owner.mounted &&
        session.foreground.value &&
        owner.context
                .findAncestorWidgetOfExactType<NativeRouteBody>()
                ?.schoolScoped ==
            false &&
        _accountEpoch == session.accountGeneration) {
      return;
    }
    _accountEpoch = session.accountGeneration;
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
    final pad = MediaQuery.sizeOf(c).width < 360
        ? ShSharedTokens.spacePageCompact
        : ShSharedTokens.spacePage;
    final showTitle =
        bodyTitle?.isNotEmpty == true &&
        widget.active &&
        TickerMode.valuesOf(c).enabled &&
        ModalRoute.isCurrentOf(c) != false;
    final view = CustomScrollView(
      controller: scroll,
      physics: const AlwaysScrollableScrollPhysics(),
      slivers: [
        if (root == null && widget.title.isNotEmpty)
          SliverAppBar(
            toolbarHeight:
                (widget.fullBleed ? 48 : 50) +
                (MediaQuery.textScalerOf(c).scale(18) - 18).clamp(0, 30),
            centerTitle: true,
            pinned: true,
            automaticallyImplyLeading: false,
            leading:
                widget.leading ??
                (c.canPop()
                    ? IconButton(
                        tooltip: MaterialLocalizations.of(c).backButtonTooltip,
                        icon: const ShIcon(ShIconName.chevronLeft, size: 21),
                        onPressed: () => Navigator.maybePop(c),
                      )
                    : null),
            titleSpacing: 4,
            backgroundColor: c.surface,
            title: Text(
              showTitle ? bodyTitle! : widget.title,
              style: Theme.of(c).textTheme.titleMedium
                  ?.copyWith(fontSize: 15.5, fontWeight: FontWeight.w500),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            actions: [
              if (showTitle && titleOwner != null)
                ...titleOwner!.widget.actions,
              ...widget.actions,
              const SizedBox(width: 8),
            ],
            shape: Border(
              bottom: BorderSide(color: c.tokens.separator, width: .5),
            ),
          ),
        SliverPadding(
          padding: root != null || widget.fullBleed
              ? const EdgeInsets.only(bottom: 16)
              : EdgeInsets.fromLTRB(pad, 10, pad, 16),
          sliver: slivers(widget.slivers),
        ),
      ],
    );
    final hero = root == 'me' || widget.title.isEmpty;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: hero || c.dark
          ? SystemUiOverlayStyle.light
          : SystemUiOverlayStyle.dark,
      child: Scaffold(
        backgroundColor: widget.title.isEmpty ? c.surface : c.tokens.bg,
        body: SafeArea(
          top: root != null && root != 'me',
          bottom: root == null,
          child: widget.onRefresh == null
              ? view
              : RefreshIndicator(onRefresh: widget.onRefresh!, child: view),
        ),
        bottomNavigationBar: widget.bottomBar == null
            ? null
            : SafeArea(top: false, child: widget.bottomBar!),
      ),
    );
  }
}

class ShBell extends StatelessWidget {
  const ShBell({super.key, this.glass = false});
  final bool glass;
  @override
  Widget build(BuildContext c) {
    final icon = ShBadge(
      child: ShIcon(
        ShIconName.bell,
        size: glass ? 17 : 19,
        color: glass ? Colors.white : null,
      ),
    );
    return glass
        ? ShGlassButton(
            icon,
            c.title('notifications'),
            () => c.visit('notifications'),
          )
        : ShNavButton(
            icon,
            c.title('notifications'),
            () => c.visit('notifications'),
          );
  }
}

class ShNavButton extends StatelessWidget {
  const ShNavButton(this.icon, this.label, this.tap, {super.key});
  final Widget icon;
  final String label;
  final VoidCallback tap;
  @override
  Widget build(BuildContext c) => IconButton(
    tooltip: label,
    onPressed: tap,
    icon: icon,
    style: IconButton.styleFrom(
      minimumSize: const Size.square(48),
      padding: EdgeInsets.zero,
      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    ),
  );
}

class ShGlassButton extends StatelessWidget {
  const ShGlassButton(
    this.child,
    this.label,
    this.tap, {
    super.key,
    this.pill = false,
  });
  final Widget child;
  final String label;
  final VoidCallback tap;
  final bool pill;
  @override
  Widget build(BuildContext c) => Tooltip(
    message: label,
    child: Material(
      color: const Color(0x29ffffff),
      shape: const StadiumBorder(
        side: BorderSide(width: .5, color: Color(0x40ffffff)),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: tap,
        child: Container(
          constraints: const BoxConstraints(minWidth: 44, minHeight: 44),
          padding: EdgeInsets.symmetric(horizontal: pill ? 10 : 0, vertical: 4),
          child: Center(
            widthFactor: 1,
            child: IconTheme(
              data: const IconThemeData(color: Colors.white),
              child: child,
            ),
          ),
        ),
      ),
    ),
  );
}

class ShNav extends StatelessWidget {
  const ShNav(
    this.title, {
    super.key,
    this.leading,
    this.actions = const [],
    this.hairline = true,
  });
  final bool hairline;
  final Widget title;
  final Widget? leading;
  final List<Widget> actions;
  @override
  Widget build(BuildContext c) {
    final header = title;
    final compact = header is ShTabBar && header._compact;
    final sideWidth = actions.length * 48.0;
    final leadingWidth = compact && MediaQuery.sizeOf(c).width >= 410
        ? 68.0
        : 48.0;
    return Material(
      color: c.surface,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 7),
            child: Row(
              children: [
                ConstrainedBox(
                  constraints: BoxConstraints(
                    minWidth: leading == null ? 0 : 44,
                    maxWidth: leadingWidth,
                  ),
                  child: Align(
                    widthFactor: 1,
                    alignment: AlignmentDirectional.centerStart,
                    child: leading,
                  ),
                ),
                if (compact && leading != null) const SizedBox(width: 4),
                Expanded(child: Center(child: header)),
                SizedBox(
                  width: compact ? null : sideWidth,
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    mainAxisAlignment: MainAxisAlignment.end,
                    children: actions,
                  ),
                ),
              ],
            ),
          ),
          if (hairline) const ShHairline(),
        ],
      ),
    );
  }
}

class ShSchoolPill extends StatelessWidget {
  const ShSchoolPill({super.key, this.glass = false});
  final bool glass;
  @override
  Widget build(BuildContext c) {
    final school = c.session.currentSchool;
    final name = school == null
        ? c.tr('home.chooseSchool')
        : school.shortName.isEmpty
        ? school.name
        : school.shortName;
    return TextButton(
      onPressed: () => ShSchoolPickerSheet.open(c),
      style: TextButton.styleFrom(
        minimumSize: const Size(44, 48),
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 3),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        backgroundColor: glass ? const Color(0x26ffffff) : c.surface,
        foregroundColor: glass ? Colors.white : c.tokens.label,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 4,
        children: [
          const ShIcon(ShIconName.graduationCap, size: 13),
          Flexible(
            child: Text(
              name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 11.5,
                fontWeight: FontWeight.w500,
              ),
            ),
          ),
          const ShIcon(ShIconName.chevronDown, size: 13),
        ],
      ),
    );
  }
}

class ShIconTile extends StatelessWidget {
  const ShIconTile(
    this.icon, {
    super.key,
    this.tone,
    this.size = 28,
    this.circle = false,
    this.filled = false,
  });
  final Object icon;
  final ShTile? tone;
  final double size;
  final bool circle, filled;
  static ShTile colorFor(Object icon) => switch (icon) {
    ShIconName.languages ||
    ShIconName.mapPin ||
    ShIconName.refreshCw => ShTile.cyan,
    ShIconName.cloudUpload ||
    ShIconName.shieldCheck ||
    ShIconName.badgeCheck ||
    ShIconName.userRound => ShTile.green,
    ShIconName.fileText ||
    ShIconName.penLine ||
    ShIconName.folderOpen ||
    ShIconName.bell ||
    ShIconName.star => ShTile.orange,
    ShIconName.graduationCap ||
    ShIconName.circleQuestionMark ||
    ShIconName.moon => ShTile.purple,
    ShIconName.codeXml ||
    ShIconName.keyRound ||
    ShIconName.link2 => ShTile.indigo,
    ShIconName.messagesSquare ||
    ShIconName.bookmark ||
    ShIconName.heart => ShTile.pink,
    ShIconName.userX => ShTile.red,
    _ => ShTile.blue,
  };
  @override
  Widget build(BuildContext c) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(
      gradient: ShGradients.tiles[tone ?? colorFor(icon)],
      borderRadius: BorderRadius.circular(
        circle
            ? size / 2
            : size >= 36
            ? 10
            : 8,
      ),
    ),
    child: shGlyph(
      icon,
      size: size >= 40
          ? 21
          : size >= 32
          ? 18
          : 15,
      color: Colors.white,
      filled: filled,
    ),
  );
}

class ShFileThumb extends StatelessWidget {
  const ShFileThumb(this.files, {super.key});
  final List<ResourceFile> files;
  static String extension(ResourceFile file) {
    final ext = RegExp(r'\.([a-z0-9]{1,5})$')
        .firstMatch(file.displayName.trim().toLowerCase())
        ?.group(1);
    return ext ??
        switch (file.mimeType.split(';').first.trim().toLowerCase()) {
          'application/pdf' => 'pdf',
          'application/zip' || 'application/x-zip-compressed' => 'zip',
          'application/x-rar-compressed' || 'application/vnd.rar' => 'rar',
          'application/x-7z-compressed' => '7z',
          'application/gzip' => 'gz',
          'application/x-tar' => 'tar',
          'application/vnd.ms-powerpoint' => 'ppt',
          'application/vnd.openxmlformats-officedocument.presentationml.presentation' =>
            'pptx',
          'application/msword' => 'doc',
          'application/vnd.openxmlformats-officedocument.wordprocessingml.document' =>
            'docx',
          'application/vnd.ms-excel' => 'xls',
          'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' =>
            'xlsx',
          'text/plain' => 'txt',
          'text/markdown' => 'md',
          'text/csv' => 'csv',
          _ => '',
        };
  }

  @override
  Widget build(BuildContext c) {
    final types = files.map(extension).toSet();
    final ext = types.length == 1 ? types.single : '';
    return Container(
      width: 34,
      height: 34,
      alignment: Alignment.center,
      padding: const EdgeInsets.all(2),
      decoration: BoxDecoration(
        gradient: ShGradients.file(ext),
        borderRadius: BorderRadius.circular(8),
      ),
      child: ext.isEmpty
          ? const ShIcon(ShIconName.fileText, color: Colors.white, size: 17)
          : FittedBox(
              fit: BoxFit.scaleDown,
              child: Text(
                ext.toUpperCase(),
                textDirection: TextDirection.ltr,
                style: const TextStyle(
                  fontSize: 9.5,
                  fontWeight: FontWeight.w600,
                  color: Colors.white,
                ),
              ),
            ),
    );
  }
}

class ShCard extends StatelessWidget {
  const ShCard(
    this.child, {
    super.key,
    this.onTap,
    this.inset = ShSharedTokens.spaceCard,
    this.gap = ShSharedTokens.spaceItem,
    this.radius = ShSharedTokens.radiusLg,
    this.color,
    this.borderColor,
    this.tinted = false,
  });
  final bool tinted;
  final Widget child;
  final VoidCallback? onTap;
  final double inset, gap, radius;
  final Color? color, borderColor;
  @override
  Widget build(BuildContext c) {
    final t = c.tokens;
    final radius = BorderRadius.circular(this.radius);
    return Padding(
      padding: EdgeInsets.only(bottom: gap),
      child: DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: radius,
          boxShadow: t.shadowCard,
        ),
        child: Material(
          color: color ?? (tinted ? t.surfaceTint : t.surface),
          clipBehavior: Clip.antiAlias,
          shape: RoundedRectangleBorder(
            borderRadius: radius,
            side: borderColor == null
                ? BorderSide.none
                : BorderSide(color: borderColor!, width: .5),
          ),
          child: InkWell(
            onTap: onTap,
            child: Padding(padding: EdgeInsets.all(inset), child: child),
          ),
        ),
      ),
    );
  }
}

class ShSectionBand extends StatelessWidget {
  const ShSectionBand({super.key});
  @override
  Widget build(BuildContext c) => ColoredBox(
    color: c.tokens.surfaceBand,
    child: const SizedBox(
      width: double.infinity,
      height: ShSharedTokens.bandHeight,
    ),
  );
}

class ShHairline extends StatelessWidget {
  const ShHairline({super.key, this.indent = 0});
  final double indent;
  @override
  Widget build(BuildContext c) => Padding(
    padding: EdgeInsetsDirectional.only(start: indent),
    child: ColoredBox(
      color: c.tokens.separator,
      child: const SizedBox(width: double.infinity, height: .5),
    ),
  );
}

class ShSectionGroup extends StatelessWidget {
  const ShSectionGroup(
    this.rows, {
    super.key,
    this.header,
    this.indent,
    this.band = true,
  });
  final List<Widget> rows;
  final String? header;
  final double? indent;
  final bool band;
  @override
  Widget build(BuildContext c) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      if (header != null)
        Padding(
          padding: const EdgeInsets.fromLTRB(4, 1, 4, 5),
          child: Text(header!, style: Theme.of(c).textTheme.bodySmall),
        ),
      ShCard(
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final (i, row) in rows.indexed) ...[
              if (i > 0)
                ShHairline(
                  indent:
                      indent ??
                      (row is ShCompactRow && row.icon != null
                          ? ShCompactRow.titleInset
                          : 12),
                ),
              row,
            ],
          ],
        ),
        inset: 0,
        gap: band ? 10 : 0,
      ),
    ],
  );
}

class ShMatteCard extends StatelessWidget {
  const ShMatteCard(
    this.child, {
    super.key,
    this.onTap,
    this.compact = false,
    this.outline = false,
    this.color,
  });
  final Widget child;
  final VoidCallback? onTap;
  final bool compact, outline;
  final Color? color;
  @override
  Widget build(BuildContext c) => Material(
    color: color ?? c.surface,
    shape: RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(compact ? 10 : 12),
      side: outline
          ? BorderSide(color: c.tokens.separator, width: .5)
          : BorderSide.none,
    ),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 10),
        child: child,
      ),
    ),
  );
}

class ShFeedRow extends StatelessWidget {
  const ShFeedRow(
    this.child, {
    super.key,
    this.onTap,
    this.band = false,
    this.indent = 16,
    this.padding = const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
  });
  final Widget child;
  final VoidCallback? onTap;
  final bool band;
  final double indent;
  final EdgeInsetsGeometry padding;
  @override
  Widget build(BuildContext c) => Material(
    color: c.surface,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        InkWell(
          onTap: onTap,
          child: Padding(padding: padding, child: child),
        ),
        if (band) const ShSectionBand() else ShHairline(indent: indent),
      ],
    ),
  );
}

Widget shGlyph(
  Object icon, {
  double size = 18,
  Color? color,
  bool filled = false,
}) => icon is ShIconName
    ? ShIcon(icon, size: size, color: color, filled: filled)
    : Icon(icon as IconData, size: size, color: color);

class ShAvatar extends StatelessWidget {
  const ShAvatar(
    this.seed, {
    super.key,
    this.size = 36,
    this.gradient,
    this.photo,
  });
  final double size;
  final String seed;
  final Widget? photo;
  final Gradient? gradient;
  @override
  Widget build(BuildContext c) {
    final pair = c.tokens.avatarFor(seed);
    return ClipOval(
      child: DecoratedBox(
        decoration: BoxDecoration(color: pair.bg, gradient: gradient),
        child: SizedBox.square(
          dimension: size,
          child:
              photo ??
              Center(
                child: Text(
                  seed.trim().characters.firstOrNull ?? '',
                  maxLines: 1,
                  style: Theme.of(c).textTheme.titleMedium?.copyWith(
                    fontSize: size * .4,
                    color: gradient == null ? pair.fg : Colors.white,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ),
        ),
      ),
    );
  }
}

class ShEmblem extends StatelessWidget {
  const ShEmblem({super.key, this.size = 48});
  final double size;
  @override
  Widget build(BuildContext c) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(
      color: c.tokens.buttonFill,
      borderRadius: BorderRadius.circular(size * .275),
    ),
    child: Stack(
      alignment: Alignment.center,
      children: [
        ShIcon(
          ShIconName.bookOpen,
          size: size * .52,
          filled: true,
          color: c.tokens.onAccent,
        ),
        Positioned(
          top: size * .31,
          right: size * .28,
          child: Container(
            width: size * .105,
            height: size * .105,
            decoration: BoxDecoration(
              color: c.tokens.ratingGold,
              shape: BoxShape.circle,
            ),
          ),
        ),
      ],
    ),
  );
}

class ShSectionHeader extends StatelessWidget {
  const ShSectionHeader(this.text, {super.key, this.action});
  final String text;
  final Widget? action;
  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 10, 16, 4),
    child: Row(
      children: [
        Expanded(
          child: Text(
            text,
            style: const TextStyle(
              fontSize: ShSharedTokens.textTitle,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
        ?action,
      ],
    ),
  );
}

class ShCompactRow extends StatelessWidget {
  static const double titleInset = 48;
  const ShCompactRow(
    this.text, {
    super.key,
    this.caption = '',
    this.icon,
    this.onTap,
    this.trailing,
    this.value,
    this.inline = false,
    this.mini = false,
    this.tileTone,
  });
  final String text, caption;
  final String? value;
  final Object? icon;
  final VoidCallback? onTap;
  final Widget? trailing;
  final bool inline, mini;
  final ShTile? tileTone;
  @override
  Widget build(BuildContext c) => mini
      ? InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1.5),
            child: Text(
              text,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: c.accent,
                fontSize: 10,
                fontWeight: FontWeight.w500,
              ),
            ),
          ),
        )
      : InkWell(
          onTap: onTap,
          child: ConstrainedBox(
            constraints: BoxConstraints(minHeight: inline ? 34 : 46),
            child: Padding(
              padding: EdgeInsets.symmetric(
                vertical: inline
                    ? 5
                    : caption.isEmpty
                    ? 9
                    : 7,
                horizontal: inline ? 10 : 12,
              ),
              child: Row(
                children: [
                  if (icon != null) ...[
                    if (inline)
                      shGlyph(icon!, size: 14, color: c.accent)
                    else
                      ShIconTile(icon!, tone: tileTone),
                    SizedBox(width: inline ? 6 : 8),
                  ],
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          text,
                          style: Theme.of(c).textTheme.bodyMedium?.copyWith(
                            fontSize: inline ? 13 : 13.5,
                            height: 1.25,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                        if (caption.isNotEmpty && !inline)
                          Text(
                            caption,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: Theme.of(c).textTheme.bodySmall?.copyWith(
                              fontSize: 11.5,
                              height: 1.3,
                              color: c.tokens.label2,
                            ),
                          ),
                      ],
                    ),
                  ),
                  if (value != null || inline && caption.isNotEmpty)
                    Expanded(
                      child: Text(
                        value ?? caption,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        textAlign: TextAlign.end,
                        style: Theme.of(c).textTheme.bodySmall?.copyWith(
                          fontSize: inline ? 12 : 12.5,
                          color: c.tokens.label2,
                        ),
                      ),
                    ),
                  ?trailing,
                  if (onTap != null && trailing == null) ...[
                    const SizedBox(width: 5),
                    ShIcon(
                      ShIconName.chevronRight,
                      size: 15,
                      color: c.tokens.label2,
                    ),
                  ],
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
  Widget build(BuildContext c) => ShFilterChipBar(items, value, select);
}

class ShBadge extends StatelessWidget {
  const ShBadge({super.key, required this.child});
  final Widget child;
  @override
  Widget build(BuildContext c) => ValueListenableBuilder(
    valueListenable: c.session.unreadCount,
    builder: (_, n, child) => Badge(
      isLabelVisible: n != null && n > 0,
      alignment: AlignmentDirectional.topEnd,
      offset: Offset(Directionality.of(c) == TextDirection.rtl ? -4 : 4, -6),
      largeSize: 16,
      backgroundColor: c.tokens.badgeFill,
      textColor: c.tokens.onBadge,
      textStyle: TextStyle(
        fontSize: 10.5,
        fontFamily: ShSharedTokens.font.first,
        fontFamilyFallback: ShSharedTokens.font,
        height: 1.2,
        fontWeight: FontWeight.w600,
        fontFeatures: [FontFeature.tabularFigures()],
      ),
      label: n == null ? null : Text(n > 99 ? '99+' : '$n'),
      child: child,
    ),
    child: child,
  );
}

class ShQuickRail extends StatelessWidget {
  const ShQuickRail(this.items, {super.key, required this.onAll});
  final List<HomeService> items;
  final VoidCallback onAll;
  @override
  Widget build(BuildContext c) {
    final tools = <HomeService>[
      ...items.take(4),
      (
        title: c.tr('mobile.allTools'),
        icon: ShIconName.layoutGrid,
        open: onAll,
        entry: null,
      ),
    ];
    return ShCard(
      gap: 0,
      inset: 8,
      Row(
        children: [
          for (final (i, item) in tools.indexed)
            Expanded(
              child: InkWell(
                onTap: item.open,
                child: Column(
                  spacing: 5,
                  children: [
                    ShIconTile(item.icon, size: 36, tone: ShTile.values[i]),
                    Text(
                      item.entry?.shortLabelKey == null
                          ? item.title
                          : c.tr(item.entry!.shortLabelKey!),
                      textAlign: TextAlign.center,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(c).textTheme.bodySmall?.copyWith(
                        fontSize: 11,
                        height: 1.2,
                        color: c.tokens.inkBody,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class ShEligibilityBanner extends StatelessWidget {
  const ShEligibilityBanner({
    super.key,
    required this.onVerify,
    this.retry,
    this.title,
    this.subtitle,
  });
  final VoidCallback onVerify;
  final VoidCallback? retry;
  final String? title, subtitle;
  @override
  Widget build(BuildContext c) => Container(
    constraints: const BoxConstraints(minHeight: 66),
    decoration: BoxDecoration(
      color: c.tokens.surfaceTint,
      border: Border.all(color: c.tokens.borderTint, width: .5),
      borderRadius: BorderRadius.circular(12),
    ),
    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
    child: Row(
      spacing: 10,
      children: [
        const ShIconTile(ShIconName.shieldCheck, tone: ShTile.blue, size: 36),
        Expanded(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 3,
            children: [
              Text(
                title ?? c.tr('mobile.verifyTitle'),
                style: Theme.of(c).textTheme.titleMedium
                    ?.copyWith(fontSize: 13.5),
              ),
              Text(
                subtitle ?? c.tr('mobile.verifyHint'),
                style: Theme.of(c).textTheme.bodySmall
                    ?.copyWith(fontSize: 11.5),
              ),
            ],
          ),
        ),
        ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: MediaQuery.sizeOf(c).width * .26,
          ),
          child: FilledButton(
            style: FilledButton.styleFrom(
              minimumSize: const Size(44, 48),
              padding: const EdgeInsets.symmetric(horizontal: 12),
              shape: const StadiumBorder(),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
            ),
            onPressed: onVerify,
            child: Text(
              c.tr('mobile.verify'),
              textAlign: TextAlign.center,
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.w500,
              ),
            ),
          ),
        ),
        if (retry != null)
          IconButton(
            tooltip: c.tr('common.retry'),
            onPressed: retry,
            icon: const ShIcon(ShIconName.refreshCw, size: 15),
          ),
      ],
    ),
  );
}

class ShEmptyState extends StatelessWidget {
  const ShEmptyState(
    this.message, {
    super.key,
    this.action,
    this.icon = ShIconName.inbox,
  });
  final String message;
  final Widget? action;
  final Object icon;
  @override
  Widget build(BuildContext c) => Padding(
    padding: const EdgeInsets.all(ShSharedTokens.spaceSection),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        shGlyph(icon, size: 28, color: c.tokens.label2),
        const SizedBox(height: 6),
        Text(
          message,
          textAlign: TextAlign.center,
          style: TextStyle(color: c.secondary),
        ),
        if (action != null) const SizedBox(height: 12),
        ?action,
      ],
    ),
  );
}

bool _needsStatusInset(BuildContext c) {
  final scaffold = c.findAncestorWidgetOfExactType<ShPageScaffold>();
  return scaffold != null && (scaffold.root != null || scaffold.fullBleed);
}

Widget scopedDenial(BuildContext c, Widget child) =>
    _needsStatusInset(c) ? _StatusInset(ShCard(child), inset: true) : child;

// Prompt callers construct the slivers before the page scaffold is mounted.
class _StatusInset extends StatelessWidget {
  const _StatusInset(this.child, {this.inset});
  final Widget child;
  final bool? inset;
  @override
  Widget build(BuildContext c) {
    final rootInset = inset ?? _needsStatusInset(c);
    return Padding(
      padding: rootInset
          ? const EdgeInsets.fromLTRB(12, 14, 12, 6)
          : EdgeInsets.zero,
      child: child,
    );
  }
}

class ShErrorCard extends StatelessWidget {
  const ShErrorCard(this.error, this.retry, {super.key, this.inset});
  final Object error;
  final VoidCallback retry;
  final bool? inset;
  @override
  Widget build(BuildContext c) {
    final key = problemKey(error);
    final isGate =
        statusOf(error) == 403 &&
        (key == 'error.eligibility_required' ||
            problemMeta(error)?.eligibilityMissing.isNotEmpty == true ||
            key == 'error.entitlement_required' ||
            key == 'error.reading_restricted');
    return _StatusInset(
      ShCard(
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 10,
          children: [
            Center(
              child: ShIconTile(
                isGate ? ShIconName.shieldCheck : ShIconName.circleAlert,
                size: 42,
                tone: isGate ? ShTile.blue : ShTile.orange,
              ),
            ),
            Text(
              c.tr(key),
              textAlign: TextAlign.center,
              style: Theme.of(c).textTheme.titleMedium
                  ?.copyWith(fontSize: 15.5, fontWeight: FontWeight.w500),
            ),
            ...extensionErrorActions(c, error, retry),
            Center(
              child: TextButton.icon(
                onPressed: retry,
                style: TextButton.styleFrom(
                  foregroundColor: c.secondary,
                  minimumSize: const Size(44, 44),
                ),
                icon: const ShIcon(ShIconName.refreshCw, size: 15),
                label: Text(c.tr('common.retry')),
              ),
            ),
          ],
        ),
        inset: 20,
      ),
      inset: inset,
    );
  }
}

Widget accessPrompt(BuildContext c, String target) {
  final s = c.session;
  final ShEmptyState state;
  if (!s.member) {
    state = ShEmptyState(
      c.tr('account.signInHint'),
      icon: ShIconName.userRound,
      action: FilledButton(
        key: const ValueKey('sign-in'),
        onPressed: () => c.visit(target),
        child: Text(c.tr('auth.login')),
      ),
    );
  } else if (s.loadingSchools) {
    return const ShCardSkeleton();
  } else if (s.schoolsError case final error?) {
    state = ShEmptyState(
      c.tr(error),
      action: Run(c.tr('common.retry'), s.loadSchools),
    );
  } else {
    state = ShEmptyState(
      c.tr(s.schools.isEmpty ? 'browse.noSchool' : 'home.chooseSchool'),
      icon: ShIconName.graduationCap,
      action: Run(c.tr('catalog.school'), () => ShSchoolPickerSheet.open(c)),
    );
  }
  return _StatusInset(ShCard(state));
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
  final search = TextEditingController();

  @override
  void dispose() {
    search.dispose();
    super.dispose();
  }

  void clearSearch() {
    search.clear();
    setState(() => query = '');
  }

  @override
  Widget build(BuildContext c) => ListenableBuilder(
    listenable: c.session.navigation,
    builder: (context, _) => content(context),
  );
  Widget content(BuildContext c) {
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
          heightFactor: MediaQuery.viewInsetsOf(c).bottom > 0 ? 1 : .8,
          child: CustomScrollView(
            slivers: [
              box(ShSectionHeader(c.tr('home.chooseSchool'))),
              box(
                TextField(
                  controller: search,
                  decoration: InputDecoration(
                    prefixIconConstraints: const BoxConstraints.tightFor(
                      width: 40,
                    ),
                    prefixIcon: const Center(
                      heightFactor: 1,
                      child: ShIcon(ShIconName.search, size: 18),
                    ),
                    hintText: c.tr('common.search'),
                    suffixIcon: query.isEmpty
                        ? null
                        : IconButton(
                            tooltip: c.tr('common.clearSearch'),
                            onPressed: clearSearch,
                            icon: const ShIcon(ShIconName.x),
                          ),
                  ),
                  onChanged: (v) =>
                      setState(() => query = v.trim().toLowerCase()),
                ),
              ),
              if (s.loadingSchools)
                box(const LinearProgressIndicator())
              else if (s.schoolsError case final error?)
                box(
                  StackList([
                    Text(c.tr(error)),
                    Run(c.tr('common.retry'), s.loadSchools),
                  ]),
                )
              else if (items.isEmpty)
                box(
                  ShEmptyState(
                    c.tr(
                      query.isEmpty
                          ? 'browse.noSchool'
                          : 'common.noOptionMatch',
                    ),
                    icon: ShIconName.graduationCap,
                    action: query.isEmpty
                        ? Run(c.tr('common.retry'), s.loadSchools)
                        : TextButton(
                            onPressed: clearSearch,
                            child: Text(c.tr('common.clearSearch')),
                          ),
                  ),
                )
              else
                SliverList.builder(
                  itemCount: items.length,
                  itemBuilder: (_, i) {
                    final school = items[i];
                    return ShCompactRow(
                      school.name,
                      caption: school.code,
                      icon: school.slug == s.http.school
                          ? ShIconName.check
                          : ShIconName.graduationCap,
                      trailing: !s.member || s.closing
                          ? null
                          : IconButton(
                              tooltip:
                                  "${c.tr('home.makeDefault')} · ${school.name}",
                              icon: const ShIcon(ShIconName.star),
                              onPressed: () => Navigator.pop(c, (
                                slug: school.slug,
                                save: true,
                              )),
                            ),
                      onTap: () =>
                          Navigator.pop(c, (slug: school.slug, save: false)),
                    );
                  },
                ),
            ],
          ),
        ),
      ),
    );
  }
}

const tabular = [FontFeature.tabularFigures()];

class ShIconBox extends StatelessWidget {
  const ShIconBox(
    this.icon, {
    super.key,
    this.slot = 0,
    this.size = 36,
    this.radius = 10,
  });
  final Object icon;
  final int slot;
  final double size, radius;
  @override
  Widget build(BuildContext c) {
    final pair = c.tokens.coursePalette[slot % 8];
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: pair.soft,
        borderRadius: BorderRadius.circular(radius),
      ),
      child: shGlyph(icon, color: pair.fg, size: size * .52),
    );
  }
}

enum ShTone { neutral, accent, gold, success, warning, danger, info }

class ShStatusPill extends ShMicroTag {
  const ShStatusPill(super.text, {super.key, super.tone, super.icon});
}

class ShMicroTag extends StatelessWidget {
  final bool dot;
  const ShMicroTag(
    this.text, {
    super.key,
    this.tone = ShTone.neutral,
    this.dot = false,
    this.icon,
  });
  final String text;
  final ShTone tone;
  final Object? icon;
  @override
  Widget build(BuildContext c) {
    final t = c.tokens;
    final (bg, fg) = switch (tone) {
      ShTone.neutral => (t.surfaceSunken, t.label2),
      ShTone.accent => (t.accentSoft, t.accent),
      ShTone.gold => (t.ratingSoft, t.ratingText),
      ShTone.success => (t.successSoft, t.success),
      ShTone.warning => (t.warningSoft, t.warning),
      ShTone.danger => (t.dangerSoft, t.danger),
      ShTone.info => (t.infoSoft, t.info),
    };
    return Container(
      constraints: const BoxConstraints(minHeight: 19),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(ShSharedTokens.radiusXs),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 4,
        children: [
          if (dot)
            Container(
              width: 5,
              height: 5,
              decoration: BoxDecoration(shape: BoxShape.circle, color: fg),
            ),
          if (icon != null) shGlyph(icon!, size: 13, color: fg),
          Flexible(
            child: Text(
              text,
              style: Theme.of(c).textTheme.labelSmall?.copyWith(
                color: fg,
                fontWeight: FontWeight.w500,
                fontFeatures: tabular,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class ShSkeleton extends StatelessWidget {
  const ShSkeleton({super.key, this.height = 14, this.width, this.radius = 6});
  final double height, radius;
  final double? width;
  @override
  Widget build(BuildContext c) => Container(
    height: height,
    width: width,
    decoration: BoxDecoration(
      color: c.tokens.surfaceSunken,
      borderRadius: BorderRadius.circular(radius),
    ),
  );
}

class ShCardSkeleton extends StatelessWidget {
  const ShCardSkeleton({super.key, this.compact = false});
  final bool compact;
  @override
  Widget build(BuildContext c) => Semantics(
    label: c.tr('common.loading'),
    child: TweenAnimationBuilder<double>(
      tween: Tween(begin: .55, end: 1),
      duration: const Duration(milliseconds: 450),
      builder: (_, value, child) => Opacity(opacity: value, child: child),
      child: compact
          ? const ShSkeleton(height: 44)
          : const Padding(
              padding: EdgeInsets.symmetric(horizontal: 16, vertical: 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 10,
                children: [
                  ShSkeleton(width: 120),
                  ShSkeleton(),
                  ShSkeleton(width: 180),
                ],
              ),
            ),
    ),
  );
}

class _TabMark extends StatelessWidget {
  const _TabMark(this.width, {this.height = 2.5});
  final double width, height;

  @override
  Widget build(BuildContext c) => IgnorePointer(
    child: Container(
      width: width,
      height: height,
      decoration: BoxDecoration(
        color: c.accent,
        borderRadius: BorderRadius.circular(2),
      ),
    ),
  );
}

class ShTabBar extends StatefulWidget {
  const ShTabBar(
    this.items,
    this.value,
    this.select, {
    super.key,
    this.large = false,
    this.padding = EdgeInsets.zero,
  });
  final Map<String, String> items;
  final String value;
  final ValueChanged<String> select;
  final bool large;
  final EdgeInsetsGeometry padding;
  bool get _compact => items.length >= 4;
  @override
  State<ShTabBar> createState() => _TabBarState();
}

class _TabBarState extends State<ShTabBar> {
  final selected = GlobalKey();

  void reveal() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final c = selected.currentContext;
      if (!mounted || c == null || !TickerMode.valuesOf(c).enabled) return;
      final row = Scrollable.of(c, axis: Axis.horizontal);
      row.position.ensureVisible(c.findRenderObject()!, alignment: .5);
    });
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    reveal();
  }

  @override
  void didUpdateWidget(ShTabBar oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.value != widget.value ||
        !mapEquals(oldWidget.items, widget.items)) {
      reveal();
    }
  }

  @override
  Widget build(BuildContext c) {
    final ShTabBar(:padding, :items, :value, :large, :select) = widget;
    final compact = widget._compact;
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      padding: padding,
      child: Row(
        spacing: compact
            ? 4
            : large
            ? 16
            : 18,
        children: [
          for (final e in items.entries)
            Semantics(
              key: e.key == value ? selected : null,
              selected: e.key == value,
              child: Stack(
                alignment: Alignment.bottomCenter,
                children: [
                  TextButton(
                    style: TextButton.styleFrom(
                      minimumSize: const Size.square(44),
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      padding: EdgeInsets.zero,
                      foregroundColor: e.key == value
                          ? c.tokens.label
                          : large
                          ? c.tokens.label2
                          : c.secondary,
                    ),
                    onPressed: () => select(e.key),
                    child: Text(
                      e.value,
                      style: TextStyle(
                        fontSize: large ? 15 : 14,
                        fontWeight: e.key == value
                            ? FontWeight.w500
                            : FontWeight.w400,
                      ),
                    ),
                  ),
                  if (e.key == value) _TabMark(large ? 22 : 20),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class ShSquareHeader extends StatelessWidget {
  const ShSquareHeader(
    this.tabs, {
    super.key,
    this.channels,
    this.filter,
    this.count = 0,
  });
  final Widget tabs;
  final Widget? channels;
  final VoidCallback? filter;
  final int count;
  @override
  Widget build(BuildContext c) => Material(
    color: c.surface,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        ShNav(
          tabs,
          hairline: false,
          leading: const ShMenuButton(),
          actions: [
            if (MediaQuery.sizeOf(c).width >= 600 && c.allowed('notifications'))
              const ShBell(),
            if (c.enabled('search'))
              ShNavButton(
                const ShIcon(ShIconName.search, size: 18),
                c.tr('common.search'),
                () => c.visit('search'),
              ),
            if (filter != null)
              ShNavButton(
                Badge(
                  isLabelVisible: count > 0,
                  label: Text('$count'),
                  child: const ShIcon(ShIconName.slidersHorizontal, size: 18),
                ),
                c.tr('common.filters'),
                filter!,
              ),
          ],
        ),
        ?channels,
        const ShHairline(),
      ],
    ),
  );
}

class ShFilterChipBar extends StatelessWidget {
  const ShFilterChipBar(
    this.items,
    this.value,
    this.select, {
    super.key,
    this.flat = false,
    this.sort = false,
    this.wrap = false,
  });
  final bool flat, sort, wrap;
  final Map<String, String> items;
  final String value;
  final ValueChanged<String> select;
  @override
  Widget build(BuildContext c) {
    final buttons = [
      for (final e in items.entries)
        Semantics(
          selected: e.key == value,
          child: Stack(
            alignment: Alignment.bottomCenter,
            children: [
              TextButton(
                style: TextButton.styleFrom(
                  minimumSize: wrap
                      ? const Size(38, 44)
                      : const Size.square(44),
                  padding: EdgeInsets.symmetric(
                    horizontal: flat
                        ? 0
                        : wrap
                        ? 6
                        : 9,
                  ),
                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  backgroundColor: flat
                      ? null
                      : sort
                      ? (e.key == value ? c.tokens.fill : null)
                      : e.key == value
                      ? c.tokens.chipOn
                      : c.tokens.surfaceSunken,
                  foregroundColor: e.key == value
                      ? (flat || sort ? c.tokens.label : c.tokens.onChip)
                      : c.tokens.label2,
                ),
                onPressed: () => select(e.key),
                child: Text(
                  e.value,
                  style: TextStyle(
                    fontSize: flat ? 13.5 : 12,
                    fontWeight: e.key == value
                        ? FontWeight.w500
                        : FontWeight.w400,
                  ),
                ),
              ),
              if (flat && e.key == value) const _TabMark(16, height: 2),
            ],
          ),
        ),
    ];
    const inset = EdgeInsets.symmetric(vertical: 8);
    if (wrap) {
      return Padding(
        padding: inset,
        child: Wrap(spacing: 4, runSpacing: 4, children: buttons),
      );
    }
    final scroll = SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      padding: flat
          ? null
          : sort
          ? const EdgeInsetsDirectional.fromSTEB(0, 3, 10, 3)
          : inset,
      child: Row(spacing: flat ? 16 : 5, children: buttons),
    );
    return flat
        ? Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: scroll,
          )
        : scroll;
  }
}

class ShSheetHandle extends StatelessWidget {
  const ShSheetHandle({super.key});
  @override
  Widget build(BuildContext c) => Center(
    child: Container(
      margin: const EdgeInsets.only(top: 10, bottom: 12),
      width: 36,
      height: 4,
      decoration: BoxDecoration(
        color: c.tokens.fillStrong,
        borderRadius: BorderRadius.circular(2),
      ),
    ),
  );
}

class ShPairs extends StatelessWidget {
  const ShPairs(this.children, {super.key});
  final List<Widget> children;
  @override
  Widget build(BuildContext c) => LayoutBuilder(
    builder: (c, box) {
      final two =
          box.maxWidth >= 286 && MediaQuery.textScalerOf(c).scale(10) < 13.5;
      return Column(
        spacing: 8,
        children: [
          for (int i = 0; i < children.length; i += two ? 2 : 1)
            if (!two)
              children[i]
            else
              IntrinsicHeight(
                child: Row(
                  spacing: 8,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(child: children[i]),
                    Expanded(
                      child: i + 1 < children.length
                          ? children[i + 1]
                          : const SizedBox.shrink(),
                    ),
                  ],
                ),
              ),
        ],
      );
    },
  );
}

/// Rounded ends for a lazily built group.
class ShGroupItem extends StatelessWidget {
  const ShGroupItem({
    super.key,
    required this.first,
    required this.last,
    required this.child,
    this.indent = 12,
  });
  final bool first, last;
  final double indent;
  final Widget child;
  @override
  Widget build(BuildContext c) {
    const curve = Radius.circular(ShSharedTokens.radiusLg);
    final radius = BorderRadius.vertical(
      top: first ? curve : Radius.zero,
      bottom: last ? curve : Radius.zero,
    );
    return Padding(
      padding: EdgeInsets.fromLTRB(10, first ? 7 : 0, 10, last ? 7 : 0),
      child: DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: radius,
          boxShadow: c.tokens.shadowCard,
        ),
        child: Material(
          color: c.surface,
          borderRadius: radius,
          clipBehavior: Clip.antiAlias,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              child,
              if (!last) ShHairline(indent: indent),
            ],
          ),
        ),
      ),
    );
  }
}

class ShMasonryGrid extends StatelessWidget {
  const ShMasonryGrid(this.items, {super.key, this.mini = false});
  final List<({double height, Widget child})> items;
  final bool mini;
  @override
  Widget build(BuildContext c) {
    final columns = [<Widget>[], <Widget>[]];
    final heights = [0.0, 0.0];
    for (final item in items) {
      final i = heights[0] <= heights[1] ? 0 : 1;
      columns[i].add(item.child);
      heights[i] += item.height + 5;
    }
    return Padding(
      padding: mini ? EdgeInsets.zero : const EdgeInsets.fromLTRB(4, 5, 4, 0),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 5,
        children: [
          for (final col in columns)
            Expanded(child: Column(spacing: 5, children: col)),
        ],
      ),
    );
  }
}

class ShLegalLinks extends StatelessWidget {
  const ShLegalLinks({super.key});
  @override
  Widget build(BuildContext c) => Wrap(
    alignment: WrapAlignment.center,
    children: [
      for (final slug in ['terms', 'privacy'])
        TextButton(
          onPressed: () =>
              c.visit('legalReading', {'slug': slug, 'tab': 'status'}),
          child: Text(
            c.tr('consent.documents.$slug'),
            style: const TextStyle(fontSize: 11.5),
          ),
        ),
    ],
  );
}
