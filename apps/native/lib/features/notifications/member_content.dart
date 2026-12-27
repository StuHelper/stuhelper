import '../../core/ui.dart';

/// Owns the lifetime of a member's list, including loaded pages, pending
/// actions and drafts. A refusal requires an explicit retry in the new scope.
class MemberContent extends StatefulWidget {
  const MemberContent(this.route, this.child, {super.key});
  final String route;
  final Widget child;

  @override
  State<MemberContent> createState() => _MemberContentState();
}

class _MemberContentState extends State<MemberContent> {
  late final session = context.session;
  late final owner = session.sessionEpoch;
  late int denial = session.denialEpoch;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([
      session.mediaChanges,
      session.foreground,
      session.navigation,
    ]),
    builder: (c, _) {
      if (!session.foreground.value || !TickerMode.valuesOf(c).enabled) {
        return box(const SizedBox.shrink());
      }
      if (owner != session.sessionEpoch ||
          !session.member ||
          !c.allowed(widget.route)) {
        return box(ShEmptyState(c.tr('error.forbidden')));
      }
      if (denial != session.denialEpoch) {
        return box(
          TextButton(
            onPressed: () => setState(() => denial = session.denialEpoch),
            child: Text(c.tr('common.retry')),
          ),
        );
      }
      return KeyedSubtree(
        key: ValueKey((
          session.sensitive.value,
          session.http.locale,
          session.cacheEpoch,
          session.closing,
        )),
        child: widget.child,
      );
    },
  );
}
