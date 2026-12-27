import '../../core/ui.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

Widget reviewTile(
  BuildContext c,
  Review r,
  VoidCallback reload, {
  bool detail = false,
  bool ownerView = false,
  bool showTarget = true,
  bool protectBody = false,
}) {
  final api = c.session.api;
  final code = r.shortCode;
  final body = [
    r.body,
    for (final append in r.appends) '+ ${append.body}',
  ].join('\n');
  Future<void> vote(int n) async {
    await api.voteReview(
      shortCode: code,
      body: VoteInputBody(
        vote: VoteInputBodyVote.fromJson(r.myVote == n ? 0 : n),
      ),
    );
    reload();
  }

  final content = [
    if (r.folded) c.tr('academic.review.lowScoreWarning') else body,
    if (detail && r.ratings != null)
      for (final score in r.ratings!.toJson().entries)
        '${c.tr('academic.ratings.${score.key}.label')}  ${score.value}/5',
  ].join('\n');
  return Tile(
    r.title.isEmpty ? r.targetName : r.title,
    caption: [
      if (showTarget &&
          r.title.isNotEmpty &&
          r.targetName.isNotEmpty &&
          r.targetName != r.title)
        r.targetName,
      [
        if (!r.signed)
          c.tr('academic.author.anonymous')
        else if (r.author?.displayName.isNotEmpty == true)
          r.author!.displayName
        else if (r.teacherName?.isNotEmpty != true)
          c.tr('academic.author.unavailable'),
        if (r.teacherName?.isNotEmpty == true &&
            r.teacherName != r.author?.displayName)
          r.teacherName!,
        if (r.teacherDepartment?.isNotEmpty == true) r.teacherDepartment!,
        if (r.teacherGender?.isNotEmpty == true) r.teacherGender!,
        if (r.showTeacherBadge)
          c.tr(
            r.teacherReply
                ? 'academic.review.officialTeacherReply'
                : 'academic.review.verifiedTeacher',
          ),
        if (r.mine) c.tr('academic.state.${r.state.value}'),
        if (r.kind == ReviewKind.mentor) c.tr('academic.kind.mentor'),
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
      if (r.assessmentMethod case final assessment?)
        c.tr('academic.assessment.methods.${assessment.value}'),
      if (!protectBody) content,
    ].join('\n'),
    onTap: detail
        ? null
        : () async {
            await c.push<void>(
              ownerView
                  ? c.route('myReview', {'school': r.school, 'id': r.id})
                  : c.route('review', {'school': r.school, 'code': code}),
            );
            reload();
          },
    menu: moderationMenu(c, r, reload),
    actions: [
      if (protectBody)
        SizedBox(
          width: double.infinity,
          child: ProtectedContentScope(child: Text(content)),
        ),
      if (r.folded) _FoldedBody(body, protectBody, key: ValueKey(r.id)),
      if (!c.session.closing &&
          r.state == ReviewState.published &&
          r.kind != ReviewKind.reply) ...[
        Run(
          c.tr('academic.review.upvote', {'count': r.upvotes}),
          () => vote(1),
        ),
        Run(
          c.tr('academic.review.downvote', {'count': r.downvotes}),
          () => vote(-1),
        ),
        if (c.allowed('favorites')) favorite(c, 'review', r.id),
      ],
      if (!c.session.closing && r.state == ReviewState.published)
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
                  title: Text(
                    c.tr(
                      r.canTeacherReply
                          ? 'academic.editor.officialTeacherReply'
                          : 'academic.editor.signed',
                    ),
                  ),
                  value: r.canTeacherReply || signed,
                  onChanged: r.canTeacherReply
                      ? null
                      : (v) => set(() => signed = v),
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
      if (r.mine)
        ..._ownerActions(c, r, reload)
      else if (r.state == ReviewState.published)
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

class _FoldedBody extends StatefulWidget {
  const _FoldedBody(this.body, this.protectBody, {super.key});
  final String body;
  final bool protectBody;

  @override
  State<_FoldedBody> createState() => _FoldedBodyState();
}

class _FoldedBodyState extends State<_FoldedBody> {
  bool expanded = false;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      if (expanded)
        widget.protectBody
            ? ProtectedContentScope(child: Text(widget.body))
            : Text(widget.body),
      TextButton(
        onPressed: () => setState(() => expanded = !expanded),
        child: Text(
          context.tr(
            expanded ? 'academic.review.collapse' : 'academic.review.expand',
          ),
        ),
      ),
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
}, (r, reload) => reviewTile(c, r, reload, showTarget: id == null));

Widget review(BuildContext c) {
  final code = c.param('code'), api = c.session.api;
  return Load.sliver(
    protectedContent: false,
    () => api.getReview(shortCode: code),
    (data, reload) {
      final json = data.toJson()
        ..remove('replies')
        ..remove('replies_next_cursor');
      return slivers([
        box(
          reviewTile(
            c,
            Review.fromJson(json),
            reload,
            detail: true,
            protectBody: true,
          ),
        ),
        Pages<Review>(
          (cursor) async {
            final p = await api.listReviewReplies(
              shortCode: code,
              cursor: cursor,
            );
            return (items: p.items, next: p.nextCursor);
          },
          (r, refresh) => reviewTile(
            c,
            r,
            refresh,
            detail: true,
            protectBody: true,
            showTarget: false,
          ),
        ),
      ]);
    },
  );
}

String draftContext(
  BuildContext c,
  ReviewDraft draft, {
  bool unavailable = false,
}) {
  final school = c.session.schools
      .where((item) => item.slug == draft.school)
      .firstOrNull;
  return c.tr('academic.draft.context', {
    'school': school?.name ?? draft.school,
    'target': unavailable || draft.targetName.trim().isEmpty
        ? c.tr('academic.draft.targetUnavailable')
        : draft.targetName,
  });
}

Widget drafts(BuildContext c, {String? section}) {
  final tab = section ?? c.param('tab');
  final api = c.session.api;
  return slivers([
    if (tab != 'published') ...[
      box(ShSectionHeader(c.tr('me.reviewTabs.drafts'))),
      Pages<ReviewDraft>(
        (cursor) async {
          final page = await api.listReviewDrafts(cursor: cursor);
          return (items: page.items, next: page.nextCursor);
        },
        (d, refresh) => Tile(
          d.payload.title ?? c.tr('academic.editor.untitled'),
          caption: [draftContext(c, d), ?d.payload.body].join('\n'),
          actions: [
            if (!c.session.closing && d.targetName.trim().isNotEmpty)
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
    ],
    if (tab != 'drafts') ...[
      box(ShSectionHeader(c.tr('me.reviewTabs.entries'))),
      Pages<Review>((cursor) async {
        final p = await api.listMyReviews(cursor: cursor);
        return (items: p.items, next: p.nextCursor);
      }, (r, reload) => reviewTile(c, r, reload, ownerView: true)),
    ],
  ]);
}

List<Widget> _ownerActions(BuildContext c, Review r, VoidCallback reload) {
  final api = c.session.api;
  final published = r.state == ReviewState.published;
  final withdrawn = r.state == ReviewState.withdrawn;
  final editing = published && (r.editUntil?.isAfter(DateTime.now()) ?? false);
  final requestOnly = published && !editing;
  Widget action(
    ReviewActionAction type,
    String label, {
    String? confirmation,
    bool reason = false,
    bool body = false,
  }) => Run(c.tr(label), () async {
    if (confirmation != null &&
        (!await confirm(c, confirmation) || !c.mounted)) {
      return;
    }
    String? content, why;
    if (body) {
      final edit = type == ReviewActionAction.requestEdit;
      content = await prompt(
        c,
        c.tr(edit ? 'academic.review.proposedBody' : 'academic.followUp'),
        initial: edit ? r.body : '',
      );
      if (content == null || content.isEmpty || !c.mounted) return;
    }
    if (reason) {
      why = await prompt(c, c.tr('academic.review.reason'));
      if (why == null || why.isEmpty || !c.mounted) return;
    }
    final receipt = await api.actOnReview(
      shortCode: r.shortCode,
      idempotencyKey: nonce(),
      body: ReviewAction(
        action: type,
        expectedRevision: r.revision,
        body: content,
        reason: why,
      ),
    );
    if (c.mounted && receipt.taskId != null) {
      await showTaskReceipt(c, receipt.taskId);
    }
    reload();
  });
  return [
    if (!c.session.closing && (editing || withdrawn))
      Run(c.tr('academic.review.edit'), () async {
        await c.push<void>(
          c.route('editor', {
            'reviewId': r.id,
            'school': r.school,
            'kind': r.targetKind.value,
            'id': r.targetId,
          }),
        );
        reload();
      }),
    if (!c.session.closing && requestOnly) ...[
      action(
        ReviewActionAction.requestEdit,
        'academic.review.requestEdit',
        body: true,
        reason: true,
      ),
      if (r.kind != ReviewKind.reply)
        action(ReviewActionAction.append, 'academic.followUp', body: true),
    ],
    if (!c.session.closing && withdrawn)
      action(
        ReviewActionAction.republish,
        'academic.review.republish',
        confirmation: 'academic.review.republishConfirm',
      ),
    if (published ||
        r.state == ReviewState.pending ||
        r.state == ReviewState.flagged)
      action(
        ReviewActionAction.withdraw,
        requestOnly
            ? 'academic.review.requestWithdrawal'
            : 'academic.review.withdraw',
        confirmation: requestOnly
            ? 'academic.review.requestWithdrawalConfirm'
            : 'academic.review.withdrawConfirm',
        reason: requestOnly,
      ),
    if (requestOnly || r.state == ReviewState.hidden)
      action(
        ReviewActionAction.requestDelete,
        'academic.review.requestDelete',
        reason: true,
      )
    else if (withdrawn ||
        editing ||
        r.state == ReviewState.pending ||
        r.state == ReviewState.flagged)
      action(
        ReviewActionAction.delete,
        'common.delete',
        confirmation: 'academic.review.deleteConfirm',
      ),
    if (const {
      ReviewState.flagged,
      ReviewState.hidden,
      ReviewState.removed,
    }.contains(r.state))
      action(ReviewActionAction.appeal, 'me.appeal', reason: true),
  ];
}

Widget myReview(BuildContext c) => Load(
  () => c.session.api.getMyReview(id: c.param('id')),
  (r, reload) => StackList([
    reviewTile(c, r, reload, detail: true, ownerView: true),
    if (r.state == ReviewState.published)
      TextButton(
        onPressed: () => c.visit('review', {
          'school': r.school,
          'code': r.rootShortCode ?? r.shortCode,
        }),
        child: Text(c.tr('me.viewThread')),
      ),
  ]),
);

Widget reviewVotes(BuildContext c) => Pages<MyReviewVote>(
  (cursor) async {
    final p = await c.session.api.listMyReviewVotes(cursor: cursor);
    return (items: p.items, next: p.nextCursor);
  },
  (vote, refresh) => Tile(
    vote.shortCode,
    caption: c.tr(vote.vote > 0 ? 'me.voteUp' : 'me.voteDown'),
    onTap: () async {
      await c.push<void>(c.route('review', {'code': vote.shortCode}));
      refresh();
    },
    actions: [
      Run(c.tr('common.undo'), () async {
        await c.session.api.voteReview(
          shortCode: vote.shortCode,
          body: VoteInputBody(vote: VoteInputBodyVote.fromJson(0)),
        );
        refresh();
      }),
    ],
  ),
);
