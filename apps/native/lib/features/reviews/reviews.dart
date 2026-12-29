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

  final grade = r.grade?.toJson() as Map<String, Object?>?;
  final scale = grade?['scale'];
  final gradeLabels = <String>[
    if (!r.folded && grade != null)
      if (scale == 'withdrawn')
        c.tr('academic.grade.withdrawnDisplay')
      else
        c.tr('academic.grade.display', {
          'value': scale == 'percent'
              ? grade['value']
              : c.tr(
                  "academic.grade.${scale == 'two_level' ? 'two' : 'five'}.${grade['value']}",
                ),
        }),
  ];
  final meta = [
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
    if (r.featured) c.tr('academic.review.featured'),
    if (r.publishedAt case final at?) c.date(at),
    if (r.mine) c.tr('academic.state.${r.state.value}'),
    if (r.kind == ReviewKind.mentor) c.tr('academic.kind.mentor'),
    if (r.termName.isNotEmpty) r.termName,
    ...r.teacherNames,
  ].join(' · ');
  final scores = r.folded ? null : r.ratings;
  final content = Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    spacing: 8,
    children: [
      if (scores != null)
        ShMicroTag(
          c.tr('academic.ratings.recommendation.level${scores.recommendation}'),
          icon: ShIconName.star,
          tone: switch (scores.recommendation) {
            5 => ShTone.gold,
            4 => ShTone.success,
            1 || 2 => ShTone.danger,
            _ => ShTone.neutral,
          },
        ),
      ShContentText(
        r.folded ? c.tr('academic.review.lowScoreWarning') : body,
        maxLines: detail ? null : 3,
        style: Theme.of(c).textTheme.bodyMedium
            ?.copyWith(color: c.tokens.inkBody),
      ),
      Wrap(
        spacing: 6,
        runSpacing: 5,
        children: [
          if (r.kind == ReviewKind.course && r.enrollmentStatus != null)
            ShMicroTag(
              c.tr(
                r.enrollmentStatus == ReviewEnrollmentStatus.enrolled
                    ? (r.enrollmentVerified
                          ? 'academic.enrollment.badge.verified'
                          : 'academic.enrollment.badge.selfReported')
                    : (r.enrollmentStatus == ReviewEnrollmentStatus.notEnrolled
                          ? 'academic.enrollment.badge.notEnrolled'
                          : 'academic.enrollment.badge.unknown'),
              ),
              tone: r.enrollmentVerified ? ShTone.success : ShTone.neutral,
            ),
          if (r.assessmentMethod case final assessment?)
            ShMicroTag(c.tr('academic.assessment.methods.${assessment.value}')),
          for (final grade in gradeLabels) ShMicroTag(grade),
          if (scores != null)
            for (final score in scores.toJson().entries)
              if (score.value != null)
                ShMicroTag(
                  "${c.tr('academic.ratings.${score.key}.label')} · ${c.tr('academic.ratings.${score.key}.level${score.value}')}${detail ? ' ${score.value}/5' : ''}",
                  tone: switch (score.value) {
                    5 => ShTone.success,
                    4 => ShTone.info,
                    3 => ShTone.accent,
                    2 => ShTone.warning,
                    1 => ShTone.danger,
                    _ => ShTone.neutral,
                  },
                ),
        ],
      ),
    ],
  );
  final title = r.title.isEmpty ? r.targetName : r.title;
  return Padding(
    padding: EdgeInsets.fromLTRB(10, detail ? 0 : 7, 10, 0),
    child: ShCard(
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 7,
        children: [
          Row(
            children: [
              ShAvatar(
                meta.split(' · ').first,
                size: 24,
                gradient: ShGradients.avatar(meta.split(' · ').first),
              ),
              const SizedBox(width: 7),
              Expanded(
                child: Text(
                  meta,
                  style: Theme.of(c).textTheme.bodySmall
                      ?.copyWith(color: c.tokens.label3),
                ),
              ),
              ?moderationMenu(c, r, reload),
            ],
          ),
          if (showTarget && r.targetName.isNotEmpty && r.targetName != title)
            Text(r.targetName, style: Theme.of(c).textTheme.bodySmall),
          if (title.isNotEmpty)
            Text(
              title,
              style: Theme.of(c).textTheme.titleMedium
                  ?.copyWith(fontSize: 15.5),
            ),
          if (protectBody) ProtectedContentScope(child: content) else content,
          if (r.folded) _FoldedBody(body, protectBody, key: ValueKey(r.id)),
          Wrap(
            spacing: 4,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (detail &&
                  r.kind != ReviewKind.reply &&
                  r.targetShortCode.isNotEmpty &&
                  c.allowed('subject'))
                TextButton(
                  onPressed: () => c.visit('subject', {
                    'school': r.school,
                    'kind': r.targetKind.value,
                    'code': r.targetShortCode,
                  }),
                  child: Text(
                    c.tr(
                      r.targetKind.value == 'teacher'
                          ? 'academic.subject.teacherTitle'
                          : 'academic.subject.courseTitle',
                    ),
                  ),
                ),
              if (!c.session.closing && r.state == ReviewState.published) ...[
                Run(
                  c.tr('academic.review.upvote', {'count': r.upvotes}),
                  () => vote(1),
                  icon: ShIconName.thumbsUp,
                  solid: r.myVote == 1,
                  count: r.upvotes,
                  color: r.myVote == 1 ? c.tokens.label : null,
                ),
                Run(
                  c.tr('academic.review.downvote', {'count': r.downvotes}),
                  () => vote(-1),
                  icon: ShIconName.thumbsDown,
                  count: r.downvotes,
                  color: r.myVote == -1 ? c.accent : null,
                ),
                if (r.kind != ReviewKind.reply && c.allowed('favorites'))
                  favorite(c, 'review', r.id, compact: true),
              ],
              if (!detail && r.ratings != null && !r.folded)
                Run(c.tr('academic.editor.sections.ratings'), () async {
                  await panel(
                    c,
                    c.tr('academic.editor.sections.ratings'),
                    StackList([
                      for (final score in r.ratings!.toJson().entries)
                        ShCompactRow(
                          c.tr('academic.ratings.${score.key}.label'),
                          caption: c.tr(
                            'academic.ratings.${score.key}.level${score.value}',
                          ),
                        ),
                    ]),
                  );
                }, icon: ShIconName.star),
              if (!c.session.closing && r.state == ReviewState.published)
                Run(
                  c.tr('academic.review.reply'),
                  () async {
                    final s = c.session, generation = s.sensitive.value;
                    bool active() =>
                        c.mounted &&
                        generation == s.sensitive.value &&
                        s.foreground.value &&
                        s.member &&
                        !s.closing;
                    var signed = false, body = '', sending = false;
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
                          if (!r.canTeacherReply)
                            Run(
                              c.tr('academic.editor.saveDraft'),
                              sending
                                  ? null
                                  : () async {
                                      if (sending || !active()) return;
                                      if (body.trim().isEmpty) {
                                        throw const FormatException();
                                      }
                                      final root = r.rootId ?? r.id;
                                      set(() => sending = true);
                                      try {
                                        await api.createReviewDraft(
                                          idempotencyKey: nonce(),
                                          body: NewDraft(
                                            kind: NewDraftKind.reply,
                                            school: r.school,
                                            targetKind:
                                                NewDraftTargetKind.fromJson(
                                                  r.targetKind.value,
                                                ),
                                            targetId: r.targetId,
                                            rootId: root,
                                            parentId: r.id,
                                            payload: DraftPayload(
                                              body: body.trim(),
                                              signed: signed,
                                            ),
                                          ),
                                        );
                                        if (!active() || !context.mounted) {
                                          return;
                                        }
                                        context.pop();
                                        if (c.mounted) {
                                          c.toast('academic.editor.draftSaved');
                                        }
                                      } finally {
                                        if (context.mounted) {
                                          set(() => sending = false);
                                        }
                                      }
                                    },
                            ),
                          Run(
                            c.tr('common.submit'),
                            sending
                                ? null
                                : () async {
                                    if (sending || !active()) return;
                                    if (body.trim().isEmpty) {
                                      throw const FormatException();
                                    }
                                    set(() => sending = true);
                                    try {
                                      await api.replyToReview(
                                        shortCode: r.rootShortCode ?? code,
                                        idempotencyKey: nonce(),
                                        body: ReviewReply(
                                          body: body,
                                          signed: r.canTeacherReply || signed,
                                          teacherReply: r.canTeacherReply,
                                          parentId: r.kind == ReviewKind.reply
                                              ? r.id
                                              : null,
                                        ),
                                      );
                                      if (!active() || !context.mounted) return;
                                      context.pop();
                                      reload();
                                    } finally {
                                      if (context.mounted) {
                                        set(() => sending = false);
                                      }
                                    }
                                  },
                            filled: true,
                          ),
                        ]),
                      ),
                    );
                  },
                  icon: ShIconName.messageCircle,
                  count: r.replyCount,
                ),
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
          ),
        ],
      ),
      gap: 0,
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
    ),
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

Map<String, String> reviewSorts(BuildContext c) => {
  'votes': c.tr('academic.feed.upvotes'),
  'recent': c.tr('academic.feed.newest'),
  'rating': c.tr('browse.mostRecommended'),
  'replies': c.tr('academic.replies.title'),
};

Widget reviewList(
  BuildContext c, {
  required String school,
  String? kind,
  String? id,
  bool teaching = false,
  bool showFilters = true,
  String? initialSort,
  ListReviewsKind? filterKind,
  List<Course> courses = const [],
}) => _ReviewFeed(
  school,
  kind,
  id,
  teaching,
  showFilters,
  initialSort,
  filterKind,
  courses,
  key: ValueKey((school, kind, id, teaching)),
);

class _ReviewFeed extends StatefulWidget {
  const _ReviewFeed(
    this.school,
    this.kind,
    this.id,
    this.teaching,
    this.showFilters,
    this.initialSort,
    this.filterKind,
    this.courses, {
    super.key,
  });
  final String school;
  final String? kind, id, initialSort;
  final ListReviewsKind? filterKind;
  final bool teaching, showFilters;
  final List<Course> courses;
  @override
  State<_ReviewFeed> createState() => _ReviewFeedState();
}

class _ReviewFeedState extends State<_ReviewFeed> {
  String term = '', course = '', teacher = '';
  late String sort =
      widget.initialSort ?? (widget.kind == null ? 'recent' : 'votes');
  @override
  Widget build(BuildContext c) {
    final api = c.session.api,
        school = widget.school,
        kind = widget.kind,
        id = widget.id;
    final teaching = widget.teaching, mentor = kind == 'teacher' && !teaching;
    if (!c.allowed('reviews')) {
      return box(ShEmptyState(c.tr('notFound.disabled')));
    }
    return slivers([
      if (widget.showFilters)
        box(ShPillBar(reviewSorts(c), sort, (v) => setState(() => sort = v))),
      if (widget.showFilters && kind != null && id != null && !mentor)
        box(
          Load(
            () async {
              // Mentor composers have no course terms. The teacher summary covers
              // the terms in which a course review was attributed to this teacher.
              if (teaching) {
                final summary = await api.getReviewSummary(
                  school: school,
                  targetKind: GetReviewSummaryTargetKind.teacher,
                  targetId: id,
                );
                return (
                  targetId: summary.targetId,
                  terms: {
                    for (final row in summary.terms) row.termId: row.termName,
                  },
                  teachers: const <ReviewTeacher>[],
                );
              }
              final options = await api.getReviewComposer(
                school: school,
                targetKind: GetReviewComposerTargetKind.course,
                targetId: id,
              );
              return (
                targetId: options.targetId,
                terms: {for (final row in options.terms) row.id: row.name},
                teachers: options.teachers,
              );
            },
            (options, _) {
              if (options.targetId != id) return const SizedBox.shrink();
              return StackList([
                if (options.terms.isNotEmpty)
                  Choice(c.tr('academic.feed.term'), term, {
                    '': c.tr('common.all'),
                    ...options.terms,
                  }, (v) => setState(() => term = v)),
                if (teaching && widget.courses.isNotEmpty)
                  Choice(c.tr('academic.course'), course, {
                    '': c.tr('common.all'),
                    for (final row in widget.courses) row.id: row.name,
                  }, (v) => setState(() => course = v)),
                if (!teaching && options.teachers.isNotEmpty)
                  Choice(c.tr('academic.feed.teacher'), teacher, {
                    '': c.tr('common.all'),
                    for (final row in options.teachers) row.id: row.name,
                  }, (v) => setState(() => teacher = v)),
              ]);
            },
            protectedContent: false,
          ),
        ),
      Pages<Review>(
        (cursor) async {
          final page = await api.listReviews(
            school: school,
            cursor: cursor,
            targetId: teaching ? (course.isEmpty ? null : course) : id,
            targetKind: kind == null
                ? null
                : mentor
                ? ListReviewsTargetKind.teacher
                : ListReviewsTargetKind.course,
            kind: kind == null
                ? widget.filterKind
                : mentor
                ? ListReviewsKind.mentor
                : ListReviewsKind.course,
            teacherId: teaching ? id : (teacher.isEmpty ? null : teacher),
            termId: term.isEmpty ? null : term,
            sort: ListReviewsSort.fromJson(sort),
          );
          return (items: page.items, next: page.nextCursor);
        },
        (r, reload) =>
            reviewTile(c, r, reload, showTarget: id == null || teaching),
        key: ValueKey((sort, term, course, teacher)),
        emptyKey: mentor
            ? 'academic.feed.emptyMentor'
            : kind == null
            ? 'common.empty'
            : 'academic.feed.empty',
      ),
    ]);
  }
}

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

String draftExpiry(BuildContext c, ReviewDraft draft) {
  final seconds = draft.expiresAt.difference(DateTime.now()).inSeconds;
  final minutes = seconds <= 0 ? 0 : (seconds + 59) ~/ 60;
  return c.tr('academic.editor.remaining', {
    'hours': minutes ~/ 60,
    'minutes': minutes % 60,
  });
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
          caption: [
            draftContext(c, d),
            c.date(d.updatedAt),
            if (d.withdrawn) draftExpiry(c, d),
            ?d.payload.body,
          ].join('\n'),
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
    caption: [
      c.tr('search.votes.review'),
      c.tr(vote.vote > 0 ? 'search.votes.up' : 'search.votes.down'),
    ].join(' · '),
    onTap: () async {
      await c.push<void>(c.route('review', {'code': vote.shortCode}));
      refresh();
    },
    actions: [
      Run(c.tr('search.votes.cancel'), () async {
        await c.session.api.voteReview(
          shortCode: vote.shortCode,
          body: VoteInputBody(vote: VoteInputBodyVote.fromJson(0)),
        );
        refresh();
      }),
    ],
  ),
  emptyKey: 'search.votes.empty',
);
