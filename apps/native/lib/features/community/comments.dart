part of 'posts.dart';

class _Thread extends StatefulWidget {
  const _Thread(this.code, this.row, {this.moderated = false});
  final String code;
  final bool moderated;
  final Widget Function(CommunityComment, VoidCallback) row;
  @override
  State<_Thread> createState() => _ThreadState();
}

class _ThreadState extends State<_Thread> {
  final rows = <CommunityComment>[];
  late final session = context.session;
  String? cursor;
  int request = 0;
  bool busy = false, expired = false;
  Object? error;

  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
    load();
  }

  void clear() {
    request++;
    setState(() {
      rows.clear();
      cursor = null;
      error = null;
      busy = false;
      expired = true;
    });
  }

  @override
  void dispose() {
    request++;
    session.sensitive.removeListener(clear);
    rows.clear();
    super.dispose();
  }

  Future<void> load({bool reset = false}) async {
    if ((busy && !reset) || !session.member || !session.foreground.value) {
      return;
    }
    final serial = ++request;
    setState(() {
      if (reset) {
        rows.clear();
        cursor = null;
      }
      busy = true;
      error = null;
      expired = false;
    });
    try {
      final page = await NativeRouteBody.run(
        context,
        () => widget.moderated
            ? session.api.myModeratedComments(
                shortCode: widget.code,
                cursor: cursor,
                limit: 20,
              )
            : session.api.listCommunityComments(
                shortCode: widget.code,
                cursor: cursor,
                limit: 20,
              ),
      );
      if (!mounted || request != serial) return;
      rows.addAll(
        page.items.where(
          (r) => widget.moderated
              ? r.mine &&
                    (r.state == CommunityCommentState.hidden ||
                        r.state == CommunityCommentState.removed)
              : r.state == CommunityCommentState.published,
        ),
      );
      cursor = page.nextCursor;
    } catch (e) {
      if (mounted && request == serial) error = e;
    } finally {
      if (mounted && request == serial) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    final children = {
      for (final item in rows)
        if (item.parentId == null) item.id: <CommunityComment>[],
    };
    final roots = <CommunityComment>[];
    for (final row in rows) {
      final group = children[row.parentId];
      if (group == null) {
        roots.add(row);
      } else {
        group.add(row);
      }
    }
    final list = [
      for (final root in roots) ...[root, ...?children[root.id]],
    ];
    final widgets = SliverList.builder(
      itemCount: list.length + 1,
      itemBuilder: (context, i) {
        if (i < list.length) {
          final item = list[i];
          return Padding(
            key: ValueKey(item.id),
            padding: EdgeInsetsDirectional.only(
              start: item.parentId == null ? 0 : ShSharedTokens.spaceCard,
            ),
            child: widget.row(item, () => load(reset: true)),
          );
        }
        if (busy) return const LinearProgressIndicator();
        if (error != null) return ShErrorCard(error!, load);
        if (expired || cursor?.isNotEmpty == true) {
          return TextButton(
            onPressed: load,
            child: Text(c.tr(expired ? 'common.retry' : 'common.loadMore')),
          );
        }
        if (list.isEmpty && !widget.moderated) {
          return ShEmptyState(c.tr('common.empty'));
        }
        return const SizedBox.shrink();
      },
    );
    if (widget.moderated && list.isNotEmpty) {
      return ProtectedContentScope.sliver(child: widgets);
    }
    return widgets;
  }
}

class _CommentHeading extends StatefulWidget {
  const _CommentHeading(this.count, {required this.focus});
  final int count;
  final bool focus;
  @override
  State<_CommentHeading> createState() => _CommentHeadingState();
}

class _CommentHeadingState extends State<_CommentHeading> {
  @override
  void initState() {
    super.initState();
    if (widget.focus) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && ModalRoute.isCurrentOf(context) != false) {
          Scrollable.ensureVisible(context);
        }
      });
    }
  }

  @override
  Widget build(BuildContext c) => Text(
    "${c.tr('community.comments')} · ${widget.count}",
    style: Theme.of(c).textTheme.titleMedium,
  );
}
