import '../../core/ui.dart';
import '../catalog/catalog.dart';
import 'reviews.dart';

Widget editorScreen(BuildContext c) {
  if (c.param('id').isNotEmpty ||
      c.param('draft').isNotEmpty ||
      c.param('reviewId').isNotEmpty) {
    return box(editor(c));
  }
  var tab = 'courses';
  return StatefulBuilder(
    builder: (_, set) => slivers([
      box(ShSectionHeader(c.tr('study.pickSubject'))),
      box(
        ShPillBar(
          {'courses': c.title('courses'), 'teachers': c.title('teachers')},
          tab,
          (v) => set(() => tab = v),
        ),
      ),
      Filtered(
        (q) =>
            directoryRows(c, teachers: tab == 'teachers', query: q, pick: true),
        key: ValueKey(tab),
      ),
    ]),
  );
}

Widget editor(BuildContext c) {
  final api = c.session.api,
      routeSchool = c.school,
      routeId = c.param('id'),
      routeKind = c.param('kind'),
      reviewId = c.param('reviewId'),
      draftId = c.param('draft');
  return Load<StatefulWidgetBuilder>(
    // Keep the fields in the loaded result so a session recheck or a visit
    // to the reading page can rebuild the parent without losing the draft.
    () async {
      if (reviewId.isNotEmpty && draftId.isNotEmpty) {
        throw const FormatException();
      }
      final review = reviewId.isEmpty
          ? null
          : await api.getMyReview(id: reviewId);
      final original = draftId.isEmpty
          ? null
          : await api.getReviewDraft(id: draftId);
      // The route locates a saved object. Only its authorized response can
      // select the school, composer and target of subsequent operations.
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
      final withdrawn = review?.state == ReviewState.withdrawn;
      var draft = original;
      bool matches(ReviewDraft d) =>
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
      var unavailable = original != null && !matches(original);
      if (original == null &&
          (school.isEmpty ||
              id.isEmpty ||
              (kind != 'course' && kind != 'teacher'))) {
        throw const FormatException();
      }
      Composer? composer;
      if (!unavailable && review == null && course) {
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
      final payload = draft?.payload;
      var title = review?.title ?? payload?.title ?? '',
          body = review?.body ?? payload?.body ?? '';
      var term =
              review?.termId ??
              payload?.termId ??
              (course ? composer?.enrolledTermId : null),
          signed = review?.signed ?? payload?.signed ?? false;
      String? assessment =
          review?.assessmentMethod?.value ?? payload?.assessmentMethod?.value;
      var enrollment =
          payload?.enrollmentStatus?.value ??
          composer?.enrollmentStatus?.value ??
          'unknown';
      final enrollmentLocked =
          course && (composer?.enrollmentVerified ?? false);
      final canClaimEnrolled =
          course &&
          (composer?.enrollmentStatus == ComposerEnrollmentStatus.enrolled ||
              composer?.enrolledTermId != null);
      final teachers = {
        ...?payload?.teacherIds,
        if (payload == null && course) ...?composer?.enrolledTeacherIds,
      };
      final ratings = {
        ...?review?.ratings?.toJson(),
        ...?payload?.ratings?.toJson(),
      };
      const dimensions = [
        'quality',
        'difficulty',
        'grading',
        'workload',
        'recommendation',
      ];
      final grade =
          (review?.grade ?? payload?.grade)?.toJson() as Map<String, Object?>?;
      var scale = grade?['scale'] as String? ?? 'none',
          score = grade?['value']?.toString() ?? '';
      Grade? result() => !course || scale == 'none'
          ? null
          : Grade.fromJson(<String, Object?>{
              'scale': scale,
              if (scale != 'withdrawn')
                'value': scale == 'percent' ? int.parse(score) : score,
            });
      Future<void> save() async {
        final fields = DraftPayload(
          title: title,
          body: body,
          termId: course ? term : null,
          signed: signed,
          teacherIds: course ? teachers.toList() : null,
          ratings: course ? DraftRatings.fromJson(ratings) : null,
          grade: result(),
          assessmentMethod: course && assessment != null
              ? DraftPayloadAssessmentMethod.fromJson(assessment)
              : null,
          enrollmentStatus: course
              ? DraftPayloadEnrollmentStatus.fromJson(enrollment)
              : null,
          disclosures: payload?.disclosures,
        );
        final saved = draft == null
            ? await api.createReviewDraft(
                idempotencyKey: nonce(),
                body: NewDraft(
                  kind: course ? NewDraftKind.course : NewDraftKind.mentor,
                  school: school,
                  targetId: id,
                  targetKind: NewDraftTargetKind.fromJson(kind),
                  payload: fields,
                ),
              )
            : await api.updateReviewDraft(
                id: draft!.id,
                body: EditDraftInputBody(
                  expectedRevision: draft!.revision,
                  payload: fields,
                ),
              );
        // An update can lose its target between opening and publishing.
        unavailable =
            !matches(saved) || (draft != null && draft!.id != saved.id);
        if (!unavailable) draft = saved;
      }

      var sending = false;
      Widget buildForm(BuildContext context, StateSetter set) {
        if (unavailable) {
          return StackList([
            Text(
              draft == null
                  ? c.tr('academic.draft.targetUnavailable')
                  : draftContext(c, draft!, unavailable: true),
            ),
            if (title.isNotEmpty) SelectableText(title),
            if (body.isNotEmpty) SelectableText(body),
          ]);
        }
        return StackList([
          if (draft case final saved?) Text(draftContext(c, saved)),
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
            Choice(
              c.tr('academic.editor.term'),
              term,
              {for (final t in composer.terms) t.id: t.name},
              (v) => set(() {
                if (v != term) teachers.clear();
                term = v;
              }),
            ),
            for (final t in composer.teachers)
              if (composer.termTeacherIds[term]?.contains(t.id) ?? false)
                CheckboxListTile(
                  value: teachers.contains(t.id),
                  onChanged: (v) => set(() {
                    if (v!) {
                      teachers.add(t.id);
                    } else {
                      teachers.remove(t.id);
                    }
                  }),
                  title: Text(t.name),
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
              }, (v) => set(() => enrollment = v)),
          ],
          if (!reply)
            Input(
              c.tr('academic.editor.title'),
              (v) => title = v,
              initial: title,
            ),
          Input(
            c.tr('academic.editor.body'),
            (v) => body = v,
            initial: body,
            multiline: true,
          ),
          SwitchListTile(
            value: signed,
            title: Text(c.tr('academic.editor.signed')),
            onChanged: review?.teacherReply == true
                ? null
                : (v) => set(() => signed = v),
          ),
          if (course) ...[
            for (final name in dimensions)
              Choice<int>(
                c.tr('academic.ratings.$name.label'),
                ratings[name] as int?,
                {
                  for (var i = 1; i <= 5; i++)
                    i: '$i · ${c.tr('academic.ratings.$name.level$i')}',
                },
                (v) => set(() => ratings[name] = v),
              ),
            Choice(c.tr('academic.assessment.title'), assessment, {
              for (final m in NewReviewAssessmentMethod.values)
                m.value: c.tr('academic.assessment.methods.${m.value}'),
            }, (v) => set(() => assessment = v)),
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
              (v) => set(() {
                scale = v;
                score = '';
              }),
            ),
            if (scale != 'none') Text(c.tr('academic.grade.hint')),
            if (scale == 'percent')
              Input(
                c.tr('academic.grade.percentLabel'),
                (v) => score = v,
                initial: score,
              )
            else if (scale.endsWith('_level'))
              Choice(c.tr('academic.grade.levelLabel'), score, {
                for (final v in [
                  if (scale == 'five_level') ...['excellent', 'good', 'medium'],
                  'pass',
                  'fail',
                ])
                  v: c.tr('academic.grade.${scale.split('_').first}.$v'),
              }, (v) => set(() => score = v)),
          ],
          if (review == null)
            Run(
              c.tr('academic.editor.saveDraft'),
              sending
                  ? null
                  : () async {
                      set(() => sending = true);
                      try {
                        await save();
                        if (c.mounted && !unavailable) {
                          c.toast('academic.editor.draftSaved');
                        }
                      } finally {
                        if (context.mounted) set(() => sending = false);
                      }
                    },
            ),
          Run(
            c.tr(
              withdrawn
                  ? 'academic.review.saveWithdrawn'
                  : review != null
                  ? 'common.save'
                  : 'academic.editor.publish',
            ),
            sending
                ? null
                : () async {
                    if (body.trim().isEmpty ||
                        (course &&
                            (term == null ||
                                (composer != null &&
                                    !composer.terms.any((t) => t.id == term)) ||
                                !dimensions.every(
                                  (k) => ratings[k] != null,
                                )))) {
                      throw const FormatException();
                    }
                    set(() => sending = true);
                    try {
                      final values = course ? Ratings.fromJson(ratings) : null;
                      if (review != null && withdrawn) {
                        await api.actOnReview(
                          shortCode: review.shortCode,
                          idempotencyKey: nonce(),
                          body: ReviewAction(
                            action: ReviewActionAction.saveWithdrawn,
                            expectedRevision: review.revision,
                            input: EditReview(
                              body: body,
                              title: reply ? null : title,
                              signed: signed,
                              ratings: values,
                              grade: result(),
                              assessmentMethod: course && assessment != null
                                  ? EditReviewAssessmentMethod.fromJson(
                                      assessment,
                                    )
                                  : null,
                            ),
                          ),
                        );
                      } else if (review != null) {
                        await api.editReview(
                          shortCode: review.shortCode,
                          body: PatchReviewInputBody(
                            expectedRevision: review.revision,
                            body: body,
                            title: reply ? null : title,
                            signed: signed,
                            ratings: values,
                            assessmentMethod: course && assessment != null
                                ? PatchReviewInputBodyAssessmentMethod.fromJson(
                                    assessment,
                                  )
                                : null,
                            grade: result(),
                          ),
                        );
                      } else if (draft != null) {
                        final session = c.session;
                        final epoch = session.denialEpoch;
                        await save();
                        if (!context.mounted ||
                            unavailable ||
                            session.denialEpoch != epoch) {
                          return;
                        }
                        await api.publishReviewDraft(
                          id: draft!.id,
                          idempotencyKey: nonce(),
                          body: ExpectedRevision(
                            expectedRevision: draft!.revision,
                          ),
                        );
                      } else {
                        await api.createReview(
                          school: school,
                          idempotencyKey: nonce(),
                          body: NewReview(
                            title: title,
                            body: body,
                            signed: signed,
                            ratings: values,
                            teacherIds: course ? teachers.toList() : null,
                            termId: course ? term : null,
                            kind: course
                                ? NewReviewKind.course
                                : NewReviewKind.mentor,
                            targetId: id,
                            targetKind: NewReviewTargetKind.fromJson(kind),
                            assessmentMethod: course && assessment != null
                                ? NewReviewAssessmentMethod.fromJson(assessment)
                                : null,
                            enrollmentStatus: course
                                ? NewReviewEnrollmentStatus.fromJson(enrollment)
                                : null,
                            grade: result(),
                          ),
                        );
                      }
                      if (context.mounted) context.pop();
                    } finally {
                      if (context.mounted) set(() => sending = false);
                    }
                  },
            filled: true,
          ),
        ]);
      }

      return buildForm;
    },
    (builder, _) => StatefulBuilder(builder: builder),
  );
}
