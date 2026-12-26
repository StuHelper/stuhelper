import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

Widget reviewTile(
  BuildContext c,
  Review r,
  VoidCallback reload, {
  bool detail = false,
}) {
  final api = c.session.api;
  final code = r.shortCode;
  Future<void> vote(int n) async {
    await api.voteReview(
      shortCode: code,
      body: VoteInputBody(
        vote: VoteInputBodyVote.fromJson(r.myVote == n ? 0 : n),
      ),
    );
    reload();
  }

  return Tile(
    r.title.isEmpty ? r.targetName : r.title,
    caption: [
      [
        r.author?.displayName ?? c.tr('academic.author.anonymous'),
        if (r.teacherReply && r.showTeacherBadge)
          c.tr('academic.review.officialTeacherReply'),
        if (r.termName.isNotEmpty) r.termName,
        ...r.teacherNames,
        if (r.kind == ReviewKind.course && r.enrollmentStatus != null)
          c.tr(
            r.enrollmentStatus == ReviewEnrollmentStatus.enrolled
                ? (r.enrollmentVerified
                      ? 'academic.enrollment.badge.verified'
                      : 'academic.enrollment.badge.selfReported')
                : (r.enrollmentStatus == ReviewEnrollmentStatus.notEnrolled
                      ? 'academic.enrollment.badge.notEnrolled'
                      : 'academic.enrollment.badge.unknown'),
          ),
      ].join(' · '),
      r.body,
      for (final append in r.appends) '+ ${append.body}',
      if (detail && r.ratings != null)
        for (final score in r.ratings!.toJson().entries)
          '${c.tr('academic.ratings.${score.key}.label')}  ${score.value}/5',
    ].join('\n'),
    onTap: detail
        ? null
        : () => c.visit('review', {'school': r.school, 'code': code}),
    menu: moderationMenu(c, r, reload),
    actions: [
      if (r.kind != ReviewKind.reply) ...[
        Run(
          c.tr('academic.review.upvote', {'count': r.upvotes}),
          () => vote(1),
        ),
        Run(
          c.tr('academic.review.downvote', {'count': r.downvotes}),
          () => vote(-1),
        ),
        favorite(c, 'review', r.id),
      ],
      Run(c.tr('academic.review.reply'), () async {
        var signed = false, body = '';
        await panel(
          c,
          c.tr('academic.review.reply'),
          StatefulBuilder(
            builder: (context, set) => StackList([
              Input(
                c.tr('academic.editor.body'),
                (v) => body = v,
                multiline: true,
              ),
              SwitchListTile(
                title: Text(c.tr(r.canTeacherReply
                    ? 'academic.editor.officialTeacherReply'
                    : 'academic.editor.signed')),
                value: r.canTeacherReply || signed,
                onChanged: r.canTeacherReply ? null : (v) => set(() => signed = v),
              ),
              Run(c.tr('common.submit'), () async {
                await api.replyToReview(
                  shortCode: r.rootShortCode ?? code,
                  idempotencyKey: nonce(),
                  body: ReviewReply(
                    body: body,
                    signed: r.canTeacherReply || signed,
                    teacherReply: r.canTeacherReply,
                    parentId: r.kind == ReviewKind.reply ? r.id : null,
                  ),
                );
                if (context.mounted) context.pop();
                reload();
              }, filled: true),
            ]),
          ),
        );
      }),
      if (r.mine) ...[
        if (r.kind != ReviewKind.reply)
          TextButton(
            onPressed: () => c.visit('editor', {
              'code': code,
              'school': r.school,
              'kind': r.targetKind.value,
              'id': r.targetId,
            }),
            child: Text(c.tr('academic.review.edit')),
          ),
        Run(c.tr('academic.review.withdraw'), () async {
          if (!await confirm(c, 'academic.review.withdrawConfirm') ||
              !c.mounted) {
            return;
          }
          await api.actOnReview(
            shortCode: code,
            idempotencyKey: nonce(),
            body: ReviewAction(
              action: ReviewActionAction.withdraw,
              expectedRevision: r.revision,
            ),
          );
          reload();
        }),
      ] else
        report(c, (category, reason) async {
          await api.actOnReview(
            shortCode: code,
            idempotencyKey: nonce(),
            body: ReviewAction(
              action: ReviewActionAction.report,
              category: category,
              reason: reason,
            ),
          );
        }),
    ],
  );
}

Widget reviewList(
  BuildContext c, {
  required String school,
  String? kind,
  String? id,
}) => Pages<Review>((cursor) async {
  final page = await c.session.api.listReviews(
    school: school,
    cursor: cursor,
    targetId: id,
    targetKind: kind == null ? null : ListReviewsTargetKind.fromJson(kind),
  );
  return (items: page.items, next: page.nextCursor);
}, (r, reload) => reviewTile(c, r, reload));

Widget review(BuildContext c) {
  final code = c.param('code'), api = c.session.api;
  return Load(() => api.getReview(shortCode: code), (data, reload) {
    final json = data.toJson()
      ..remove('replies')
      ..remove('replies_next_cursor');
    return StackList([
      reviewTile(c, Review.fromJson(json), reload, detail: true),
      Pages<Review>((cursor) async {
        final p = await api.listReviewReplies(shortCode: code, cursor: cursor);
        return (items: p.items, next: p.nextCursor);
      }, (r, refresh) => reviewTile(c, r, refresh, detail: true)),
    ]);
  });
}

Widget drafts(BuildContext c) {
  final api = c.session.api;
  return StackList([
    Text(c.tr('me.reviewTabs.drafts')),
    Pages<ReviewDraft>(
      (cursor) async {
        final page = await api.listReviewDrafts(cursor: cursor);
        return (items: page.items, next: page.nextCursor);
      },
      (d, refresh) => Tile(
        d.payload.title ?? c.tr('academic.editor.untitled'),
        caption: d.payload.body ?? '',
        actions: [
          Run(c.tr('me.continueEditing'), () async {
            await c.push<void>(
              c.route('editor', {
                'draft': d.id,
                'school': d.school,
                'id': d.targetId,
                'kind': d.targetKind.value,
              }),
            );
            refresh();
          }),
          Run(c.tr('me.deleteDraft'), () async {
            if (!await confirm(c, 'me.deleteDraftConfirm') || !c.mounted) {
              return;
            }
            await api.deleteReviewDraft(id: d.id);
            refresh();
          }),
        ],
      ),
    ),
    Text(c.tr('me.reviewTabs.entries')),
    Pages<Review>((cursor) async {
      final p = await api.listMyReviews(cursor: cursor);
      return (items: p.items, next: p.nextCursor);
    }, (r, reload) => reviewTile(c, r, reload)),
  ]);
}
