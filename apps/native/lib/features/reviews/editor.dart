import 'dart:convert';

import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../catalog/recent_courses.dart';
import '../community/fields.dart' show CommunityWrite;
import 'reviews.dart';

Widget editorScreen(BuildContext c) {
  if (c.param('id').isNotEmpty ||
      c.param('draft').isNotEmpty ||
      c.param('reviewId').isNotEmpty) {
    return box(editor(c));
  }
  if (!c.allowed('courses')) {
    return box(ShEmptyState(c.tr('notFound.disabled')));
  }
  return const _ReviewLauncher();
}

class _ReviewLauncher extends StatefulWidget {
  const _ReviewLauncher();
  @override
  State<_ReviewLauncher> createState() => _ReviewLauncherState();
}

class _ReviewLauncherState extends State<_ReviewLauncher> {
  String tab = 'courses';
  @override
  Widget build(BuildContext c) => slivers([
    box(ShSectionHeader(c.tr('study.pickSubject'))),
    box(
      ShPillBar(
        {'courses': c.title('courses'), 'teachers': c.title('teachers')},
        tab,
        (v) => setState(() => tab = v),
      ),
    ),
    if (tab == 'courses' && c.allowed('recentCourses'))
      box(
        RecentCoursesSection(
          school: c.school,
          title: c.tr('academic.launcher.recent'),
          item: (item) => ShCompactRow(
            item.name,
            caption: item.courseCode,
            onTap: () => c.pushReplacement(
              c.route('editor', {
                'kind': 'course',
                'id': item.courseId,
                'school': item.school,
              }),
            ),
          ),
        ),
      ),
    Filtered(
      (q) =>
          directoryRows(c, teachers: tab == 'teachers', query: q, pick: true),
      key: ValueKey(tab),
    ),
  ]);
}

typedef _LoadedEditor = ({
  Review? review,
  ReviewDraft? draft,
  Composer? composer,
  String school,
  String id,
  String kind,
  bool reply,
  bool course,
  bool unavailable,
  String draftId,
  String defaultBody,
});

bool _matchesTarget(
  ReviewDraft d, {
  required String school,
  required String id,
  required String kind,
  required bool reply,
  required bool course,
  required ReviewDraft? original,
  required String draftId,
}) =>
    d.targetName.trim().isNotEmpty &&
    school.isNotEmpty &&
    id.isNotEmpty &&
    d.school == school &&
    d.targetId == id &&
    d.targetKind.value == kind &&
    d.id.isNotEmpty &&
    (original == null || d.id == draftId) &&
    (reply
        ? d.kind == ReviewDraftKind.reply &&
              d.rootId == original?.rootId &&
              d.parentId == original?.parentId
        : d.kind ==
              (course ? ReviewDraftKind.course : ReviewDraftKind.mentor));

Widget editor(BuildContext c) {
  final api = c.session.api,
      routeSchool = c.school,
      routeId = c.param('id'),
      routeKind = c.param('kind'),
      reviewId = c.param('reviewId'),
      draftId = c.param('draft');
  return Load<_LoadedEditor>(
    () async {
      if (reviewId.isNotEmpty && draftId.isNotEmpty) {
        throw const FormatException();
      }
      final review = reviewId.isEmpty
          ? null
          : await api.getMyReview(id: reviewId);
      if (review != null &&
          !(review.mine &&
              review.id == reviewId &&
              (review.state == ReviewState.withdrawn ||
                  review.state == ReviewState.published &&
                      review.editUntil?.isAfter(DateTime.now()) == true))) {
        throw const FormatException();
      }
      final original = draftId.isEmpty
          ? null
          : await api.getReviewDraft(id: draftId);
      final school = original?.school ?? review?.school ?? routeSchool,
          id = original?.targetId ?? review?.targetId ?? routeId,
          kind =
              original?.targetKind.value ??
              review?.targetKind.value ??
              routeKind;
      final reply =
          review?.kind == ReviewKind.reply ||
          original?.kind == ReviewDraftKind.reply;
      final course = !reply && kind == 'course';
      var unavailable =
          original != null &&
          !_matchesTarget(
            original,
            school: school,
            id: id,
            kind: kind,
            reply: reply,
            course: course,
            original: original,
            draftId: draftId,
          );
      if (original == null &&
          (school.isEmpty ||
              id.isEmpty ||
              (kind != 'course' && kind != 'teacher'))) {
        throw const FormatException();
      }
      Composer? composer;
      if (!unavailable && review == null && !reply) {
        try {
          composer = await api.getReviewComposer(
            school: school,
            targetKind: GetReviewComposerTargetKind.fromJson(kind),
            targetId: id,
          );
          if (composer.targetId != id) {
            if (original == null) throw const FormatException();
            unavailable = true;
          }
        } catch (error) {
          if (original == null || statusOf(error) != 404) rethrow;
          unavailable = true;
        }
      }
      if (!c.mounted) throw StateError('Editor closed');
      return (
        review: review,
        draft: original,
        composer: composer,
        school: school,
        id: id,
        kind: kind,
        reply: reply,
        course: course,
        unavailable: unavailable,
        draftId: draftId,
        defaultBody: c.tr(
          course
              ? 'academic.editor.courseTemplate'
              : 'academic.editor.mentorTemplate',
        ),
      );
    },
    (data, _) => _ReviewEditor(data),
  );
}

class _ReviewEditor extends StatefulWidget {
  const _ReviewEditor(this.data);
  final _LoadedEditor data;
  @override
  State<_ReviewEditor> createState() => _ReviewEditorState();
}

class _ReviewEditorState extends State<_ReviewEditor> {
  static const _dimensions = [
    'quality',
    'difficulty',
    'grading',
    'workload',
    'recommendation',
  ];

  late final session = context.session;
  ApiClient get api => session.api;
  Review? get review => widget.data.review;
  Composer? get composer => widget.data.composer;
  String get school => widget.data.school;
  String get id => widget.data.id;
  String get kind => widget.data.kind;
  bool get reply => widget.data.reply;
  bool get course => widget.data.course;
  bool get withdrawn => review?.state == ReviewState.withdrawn;

  final write = CommunityWrite();
  late ReviewDraft? draft = widget.data.draft;
  late bool unavailable = widget.data.unavailable;
  late String title, body, enrollment, scale, score;
  String? term, assessment, validation;
  late bool signed;
  late Set<String> teachers;
  late Map<String, Object?> ratings;
  late Object baseline;

  bool conflict = false, sending = false, completed = false;
  ReviewDraft? latest;
  int formVersion = 0;
  ({String id, int revision, String payload})? publication;

  @override
  void initState() {
    super.initState();
    final payload = draft?.payload;
    title = review?.title ?? payload?.title ?? '';
    body =
        review?.body ??
        payload?.body ??
        (draft == null ? widget.data.defaultBody : '');
    term =
        review?.termId ??
        payload?.termId ??
        (course && draft == null ? composer?.enrolledTermId : null);
    signed = review?.signed ?? payload?.signed ?? false;
    assessment =
        review?.assessmentMethod?.value ?? payload?.assessmentMethod?.value;
    enrollment =
        payload?.enrollmentStatus?.value ??
        composer?.enrollmentStatus?.value ??
        'unknown';
    teachers = {
      ...?payload?.teacherIds,
      if (payload == null && course) ...?composer?.enrolledTeacherIds,
    };
    ratings = {
      ...?review?.ratings?.toJson(),
      ...?payload?.ratings?.toJson(),
    };
    final grade =
        (review?.grade ?? payload?.grade)?.toJson() as Map<String, Object?>?;
    scale = grade?['scale'] as String? ?? 'none';
    score = grade?['value']?.toString() ?? '';
    baseline = _snapshot();
  }

  bool _editable() =>
      review == null ||
      review!.mine &&
          (review!.state == ReviewState.withdrawn ||
              review!.state == ReviewState.published &&
                  review!.editUntil?.isAfter(DateTime.now()) == true);

  bool _matches(ReviewDraft d) => _matchesTarget(
    d,
    school: school,
    id: id,
    kind: kind,
    reply: reply,
    course: course,
    original: widget.data.draft,
    draftId: widget.data.draftId,
  );

  bool get _invalidGrade =>
      course &&
      (scale == 'percent' &&
              (!RegExp(r'^\d{1,3}$').hasMatch(score.trim()) ||
                  int.parse(score) > 100) ||
          scale.endsWith('_level') && score.isEmpty);

  Grade? _grade() {
    if (!course || scale == 'none') return null;
    if (_invalidGrade) throw const FormatException();
    return Grade.fromJson(<String, Object?>{
      'scale': scale,
      if (scale != 'withdrawn')
        'value': scale == 'percent' ? int.parse(score) : score,
    });
  }

  List<String> _selectedTeachers() => teachers
      .where((t) => composer?.termTeacherIds[term]?.contains(t) ?? false)
      .toList();

  DraftPayload _fields() {
    if (title.runes.length > 200 || body.runes.length > 20000) {
      throw const FormatException();
    }
    return DraftPayload(
      title: reply ? null : title,
      body: body,
      termId: course ? term : null,
      signed: signed,
      teacherIds: course ? _selectedTeachers() : null,
      ratings: course ? DraftRatings.fromJson(ratings) : null,
      grade: _grade(),
      assessmentMethod: course && assessment != null
          ? DraftPayloadAssessmentMethod.fromJson(assessment)
          : null,
      enrollmentStatus: course
          ? DraftPayloadEnrollmentStatus.fromJson(enrollment)
          : null,
      disclosures: draft?.payload.disclosures,
    );
  }

  Object _snapshot() => (
    title,
    body,
    term,
    signed,
    assessment,
    enrollment,
    jsonEncode(teachers.toList()..sort()),
    jsonEncode(ratings),
    scale,
    score,
  );

  Future<void> _save({bool publish = false}) async {
    final values = _fields();
    late final ReviewDraft saved;
    if (draft == null) {
      final request = NewDraft(
        kind: course ? NewDraftKind.course : NewDraftKind.mentor,
        school: school,
        targetId: id,
        targetKind: NewDraftTargetKind.fromJson(kind),
        payload: values,
      );
      await write.run(['createDraft', request.toJson()], (key) async {
        saved = await api.createReviewDraft(
          idempotencyKey: key,
          body: request,
        );
      });
    } else {
      saved = await api.updateReviewDraft(
        id: draft!.id,
        body: EditDraftInputBody(
          expectedRevision: draft!.revision,
          withdrawn: publish && draft!.withdrawn ? false : null,
          payload: values,
        ),
      );
    }
    unavailable = !_matches(saved) || (draft != null && draft!.id != saved.id);
    if (!unavailable) {
      draft = saved;
      baseline = _snapshot();
      teachers
        ..clear()
        ..addAll(saved.payload.teacherIds ?? const <String>[]);
    }
  }

  void _resolve({required bool keep}) {
    final fresh = latest!;
    final p = fresh.payload;
    final previous = draft!.payload.teacherIds ?? const <String>[];
    final sameTeachers =
        teachers.length == previous.length && teachers.containsAll(previous);
    if (!keep || sameTeachers && term == draft!.payload.termId) {
      term = p.termId;
      teachers
        ..clear()
        ..addAll(p.teacherIds ?? const <String>[]);
    }
    if (!keep) {
      title = p.title ?? '';
      body = p.body ?? '';
      assessment = p.assessmentMethod?.value;
      enrollment =
          p.enrollmentStatus?.value ??
          composer?.enrollmentStatus?.value ??
          'unknown';
      signed = p.signed ?? false;
      ratings
        ..clear()
        ..addAll(p.ratings?.toJson() ?? const <String, Object?>{});
      final scoreData = p.grade?.toJson() as Map<String, Object?>?;
      scale = scoreData?['scale'] as String? ?? 'none';
      score = scoreData?['value']?.toString() ?? '';
      formVersion++;
      baseline = _snapshot();
    }
    draft = fresh;
    conflict = false;
    latest = null;
    publication = null;
  }

  void _onError(Object error) {
    if (statusOf(error) == 409 && draft != null && !unavailable) {
      setState(() {
        conflict = true;
        publication = null;
        latest = null;
      });
    } else {
      throw error;
    }
  }

  Future<void> _saveDraft() async {
    if (sending || conflict) return;
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      sending = true;
      validation = null;
    });
    try {
      publication = null;
      await _save();
      if (mounted && !unavailable && !conflict) {
        context.toast('academic.editor.draftSaved');
      }
    } catch (error) {
      _onError(error);
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  Future<void> _submit() async {
    if (sending || conflict) return;
    final c = context;
    final missing = [
      if (body.trim().isEmpty ||
          body.runes.length > 20000 ||
          !reply && body.trim() == widget.data.defaultBody)
        c.tr('academic.editor.body'),
      if (title.runes.length > 200) c.tr('academic.editor.title'),
      if (course &&
          (term == null ||
              (composer != null && !composer!.terms.any((t) => t.id == term))))
        c.tr('academic.editor.term'),
      if (course)
        for (final k in _dimensions)
          if (!const {1, 2, 3, 4, 5}.contains(ratings[k]))
            c.tr('academic.ratings.$k.label'),
    ];
    if (missing.isNotEmpty) {
      setState(
        () => validation = c.tr('academic.editor.missing', {
          'items': missing.join(' · '),
        }),
      );
      return;
    }
    if (!_editable()) throw const FormatException();
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      sending = true;
      validation = null;
    });
    try {
      final values = course ? Ratings.fromJson(ratings) : null;
      if (review != null && withdrawn) {
        await api.actOnReview(
          shortCode: review!.shortCode,
          idempotencyKey: nonce(),
          body: ReviewAction(
            action: ReviewActionAction.saveWithdrawn,
            expectedRevision: review!.revision,
            input: EditReview(
              body: body,
              title: reply ? null : title,
              signed: signed,
              ratings: values,
              grade: _grade(),
              clearGrade: course && scale == 'none' ? true : null,
              clearAssessment: course && assessment == null ? true : null,
              assessmentMethod: course && assessment != null
                  ? EditReviewAssessmentMethod.fromJson(assessment)
                  : null,
            ),
          ),
        );
      } else if (review != null) {
        await api.editReview(
          shortCode: review!.shortCode,
          body: PatchReviewInputBody(
            expectedRevision: review!.revision,
            body: body,
            title: reply ? null : title,
            signed: review!.teacherReply || signed,
            ratings: values,
            assessmentMethod: course && assessment != null
                ? PatchReviewInputBodyAssessmentMethod.fromJson(assessment)
                : null,
            grade: _grade(),
            clearGrade: course && scale == 'none' ? true : null,
            clearAssessment: course && assessment == null ? true : null,
          ),
        );
      } else if (draft != null) {
        final epoch = session.denialEpoch;
        final pending = publication;
        final encoded = jsonEncode(_fields().toJson());
        if (pending == null ||
            pending.id != draft!.id ||
            pending.revision != draft!.revision ||
            pending.payload != encoded) {
          await _save(publish: true);
          if (!mounted ||
              unavailable ||
              conflict ||
              session.denialEpoch != epoch) {
            return;
          }
          publication = (
            id: draft!.id,
            revision: draft!.revision,
            payload: encoded,
          );
        }
        if (!mounted || unavailable || session.denialEpoch != epoch) return;
        final saved = publication!;
        final body = ExpectedRevision(expectedRevision: saved.revision);
        await write.run(['publishDraft', saved.id, body.toJson()], (key) async {
          await api.publishReviewDraft(
            id: saved.id,
            idempotencyKey: key,
            body: body,
          );
        });
      } else {
        final request = NewReview(
          title: title,
          body: body,
          signed: signed,
          ratings: values,
          teacherIds: course ? _selectedTeachers() : null,
          termId: course ? term : null,
          kind: course ? NewReviewKind.course : NewReviewKind.mentor,
          targetId: id,
          targetKind: NewReviewTargetKind.fromJson(kind),
          assessmentMethod: course && assessment != null
              ? NewReviewAssessmentMethod.fromJson(assessment)
              : null,
          enrollmentStatus: course
              ? NewReviewEnrollmentStatus.fromJson(enrollment)
              : null,
          grade: _grade(),
        );
        await write.run(['createReview', school, request.toJson()], (
          key,
        ) async {
          await api.createReview(
            school: school,
            idempotencyKey: key,
            body: request,
          );
        });
      }
      if (mounted) {
        completed = true;
        context.finishPage(context.route('drafts'));
      }
    } catch (error) {
      _onError(error);
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    if (unavailable) {
      return StackList([
        Text(
          draft == null
              ? c.tr('academic.draft.targetUnavailable')
              : draftContext(c, draft!, unavailable: true),
        ),
        if (title.isNotEmpty) SelectableText(title),
        if (body.isNotEmpty) SelectableText(body),
        if (draft != null && draft!.id == widget.data.draftId)
          Run(c.tr('me.deleteDraft'), () async {
            if (!await confirm(c, 'me.deleteDraftConfirm') || !mounted) return;
            await api.deleteReviewDraft(id: draft!.id);
            if (mounted) context.finishPage(context.route('drafts'));
          }),
      ]);
    }
    final enrollmentLocked =
        course && (composer?.enrollmentVerified ?? false);
    final canClaimEnrolled =
        course &&
        (composer?.enrollmentStatus == ComposerEnrollmentStatus.enrolled ||
            composer?.enrolledTermId != null);
    final dirty = _snapshot() != baseline;
    final teacher = review?.teacherReply == true;
    final disclosures = review?.disclosures ?? draft?.payload.disclosures;
    final signedHint = disclosures != null && disclosures.isNotEmpty
        ? c.tr('academic.editor.signedTeacherHint', {
            'fields': disclosures
                .map((f) => c.tr('academic.editor.disclosureFields.$f'))
                .join(' · '),
          })
        : c.tr('academic.editor.signedHint');
    final form = StackList([
      if (draft case final saved?) ...[
        Text(draftContext(c, saved)),
        if (saved.withdrawn) Text(draftExpiry(c, saved)),
      ],
      if (conflict) ...[
        Text(c.tr('academic.editor.conflict')),
        Run(c.tr('academic.editor.loadLatest'), () async {
          final fresh = await api.getReviewDraft(id: draft!.id);
          if (!mounted || !conflict) return;
          setState(() {
            unavailable = !_matches(fresh) || fresh.id != draft!.id;
            if (!unavailable) latest = fresh;
          });
        }),
        if (latest case final remote?) ...[
          ShCard(
            StackList([
              Text(remote.payload.title ?? c.tr('academic.editor.untitled')),
              Text(remote.payload.body ?? ''),
            ]),
          ),
          Wrap(
            children: [
              TextButton(
                onPressed: () => setState(() => _resolve(keep: false)),
                child: Text(c.tr('academic.editor.useLatest')),
              ),
              TextButton(
                onPressed: () => setState(() => _resolve(keep: true)),
                child: Text(c.tr('academic.editor.keepMine')),
              ),
            ],
          ),
        ],
      ],
      Text(
        c.tr(
          reply
              ? 'academic.editor.heading.reply'
              : course
              ? 'academic.editor.heading.course'
              : 'academic.editor.heading.mentor',
        ),
      ),
      if (course && composer != null) ...[
        if (draft == null && composer!.enrolledTermId != null)
          Text(c.tr('academic.enrollment.autoPrefilled')),
        Choice(
          c.tr('academic.editor.term'),
          term,
          {for (final t in composer!.terms) t.id: t.name},
          (v) => setState(() {
            if (v != term) teachers.clear();
            term = v;
          }),
        ),
        Text(
          c.tr(
            composer!.terms.isEmpty
                ? 'academic.editor.noTerms'
                : term == null
                ? 'academic.editor.teachersPending'
                : composer!.termTeacherIds[term]?.isNotEmpty == true
                ? 'academic.editor.teacherHint'
                : 'academic.editor.noTeachers',
          ),
        ),
        for (final t in composer!.teachers)
          if (composer!.termTeacherIds[term]?.contains(t.id) ?? false)
            CheckboxListTile(
              value: teachers.contains(t.id),
              onChanged: (v) => setState(() {
                if (v!) {
                  teachers.add(t.id);
                } else {
                  teachers.remove(t.id);
                }
              }),
              title: Text(t.name),
              subtitle:
                  composer!.enrolledTermId == term &&
                      composer!.enrolledTeacherIds.contains(t.id)
                  ? Text(c.tr('academic.enrollment.badge.verified'))
                  : null,
            ),
        if (enrollmentLocked)
          Text(
            '${c.tr('academic.enrollment.status.$enrollment')} · ${c.tr('academic.enrollment.verifiedHint')}',
          )
        else
          Choice(c.tr('academic.enrollment.label'), enrollment, {
            for (final s in [
              if (canClaimEnrolled) 'enrolled',
              'not_enrolled',
              'unknown',
            ])
              s: c.tr('academic.enrollment.status.$s'),
          }, (v) => setState(() => enrollment = v)),
      ],
      if (!reply)
        Input(
          c.tr('academic.editor.title'),
          (v) => setState(() => title = v),
          initial: title,
          readOnly: sending,
          key: ValueKey(('title', formVersion)),
        ),
      Input(
        c.tr('academic.editor.body'),
        (v) => setState(() => body = v),
        initial: body,
        readOnly: sending,
        key: ValueKey(('body', formVersion)),
        multiline: true,
      ),
      if (review == null && !reply) ...[
        if (course) Text(c.tr('academic.editor.courseWritingTip')),
        if (draft == null) Text(c.tr('academic.editor.templateHint')),
      ],
      SwitchListTile(
        value: teacher || signed,
        subtitle: !teacher && signed ? Text(signedHint) : null,
        title: Text(
          c.tr(
            teacher
                ? 'academic.editor.officialTeacherReply'
                : 'academic.editor.signed',
          ),
        ),
        onChanged: teacher ? null : (v) => setState(() => signed = v),
      ),
      if (course) ...[
        for (final name in _dimensions)
          Choice<int>(
            c.tr('academic.ratings.$name.label'),
            ratings[name] as int?,
            {
              for (var i = 1; i <= 5; i++)
                i: '$i · ${c.tr('academic.ratings.$name.level$i')}',
            },
            (v) => setState(() => ratings[name] = v),
          ),
        Choice(c.tr('academic.assessment.title'), assessment ?? '', {
          '': c.tr('common.notSpecified'),
          for (final m in NewReviewAssessmentMethod.values)
            m.value: c.tr('academic.assessment.methods.${m.value}'),
        }, (v) => setState(() => assessment = v.isEmpty ? null : v)),
        Choice(
          c.tr('academic.grade.label'),
          scale,
          {
            for (final v in [
              'none',
              'percent',
              'two_level',
              'five_level',
              'withdrawn',
            ])
              v: c.tr('academic.grade.scales.$v'),
          },
          (v) => setState(() {
            scale = v;
            score = '';
          }),
        ),
        if (scale != 'none') Text(c.tr('academic.grade.hint')),
        if (scale == 'percent')
          Input(
            c.tr('academic.grade.percentLabel'),
            (v) => setState(() => score = v),
            initial: score,
            readOnly: sending,
            key: ValueKey(('score', formVersion)),
          )
        else if (scale.endsWith('_level'))
          Choice(c.tr('academic.grade.levelLabel'), score, {
            for (final v in [
              if (scale == 'five_level') ...['excellent', 'good', 'medium'],
              'pass',
              'fail',
            ])
              v: c.tr('academic.grade.${scale.split('_').first}.$v'),
          }, (v) => setState(() => score = v)),
      ],
      if (_invalidGrade)
        Text(
          c.tr(
            scale == 'percent'
                ? 'academic.grade.percentInvalid'
                : 'academic.grade.levelLabel',
          ),
          style: TextStyle(color: c.tokens.danger),
        ),
      if (validation != null)
        Text(validation!, style: TextStyle(color: c.tokens.danger)),
      Wrap(
        alignment: WrapAlignment.end,
        spacing: 8,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          if (review == null)
            Run(
              c.tr('academic.editor.saveDraft'),
              sending || conflict || _invalidGrade ? null : _saveDraft,
            ),
          Run(
            c.tr(
              withdrawn
                  ? 'academic.review.saveWithdrawn'
                  : review != null
                  ? 'common.save'
                  : 'academic.editor.publish',
            ),
            completed ||
                    sending ||
                    conflict ||
                    _invalidGrade ||
                    composer?.eligible == false
                ? null
                : _submit,
            filled: true,
          ),
        ],
      ),
    ]);
    return PopScope(
      canPop: !dirty && !sending,
      onPopInvokedWithResult: (popped, _) async {
        if (popped || sending || !dirty) return;
        if (await confirm(c, 'common.leaveUnsaved') && mounted) {
          context.finishPage();
        }
      },
      child: AbsorbPointer(absorbing: sending || completed, child: form),
    );
  }
}
