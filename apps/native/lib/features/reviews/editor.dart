import '../../core/ui.dart';

Widget editor(BuildContext c) {
  final api = c.session.api,
      school = c.school,
      id = c.param('id'),
      kind = c.param('kind'),
      code = c.param('code'),
      draftId = c.param('draft');
  final course = kind == 'course';
  return Load(
    () async {
      final existing = code.isEmpty
          ? null
          : await api.getReview(shortCode: code);
      final draft = draftId.isEmpty
          ? null
          : await api.getReviewDraft(id: draftId);
      final composer = existing != null
          ? null
          : await api.getReviewComposer(
              school: school,
              targetKind: GetReviewComposerTargetKind.fromJson(kind),
              targetId: id,
            );
      return (review: existing, draft: draft, composer: composer);
    },
    (data, reload) {
      final review = data.review, payload = data.draft?.payload;
      var draft = data.draft;
      var title = review?.title ?? payload?.title ?? '',
          body = review?.body ?? payload?.body ?? '';
      var term =
              review?.termId ??
              payload?.termId ??
              (course ? data.composer?.enrolledTermId : null),
          signed = review?.signed ?? payload?.signed ?? false;
      var assessment = review?.assessmentMethod ?? payload?.assessmentMethod;
      var enrollment =
          payload?.enrollmentStatus?.value ??
          data.composer?.enrollmentStatus?.value ??
          'unknown';
      final enrollmentLocked =
          course &&
          ((data.composer?.enrollmentVerified ?? false) ||
              (data.composer?.enrollmentSyncActive ?? false));
      final canClaimEnrolled =
          course &&
          (data.composer?.enrollmentStatus ==
                  ComposerEnrollmentStatus.enrolled ||
              data.composer?.enrolledTermId != null);
      final teachers = {
        ...?payload?.teacherIds,
        if (payload == null && course) ...?data.composer?.enrolledTeacherIds,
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
      Grade? result() => scale == 'none'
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
          termId: term,
          signed: signed,
          teacherIds: teachers.toList(),
          ratings: DraftRatings.fromJson(ratings),
          grade: result(),
          assessmentMethod: assessment,
          enrollmentStatus: course
              ? DraftPayloadEnrollmentStatus.fromJson(enrollment)
              : null,
          disclosures: payload?.disclosures,
        );
        draft = draft == null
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
      }

      var sending = false;
      return StatefulBuilder(
        builder: (context, set) => StackList([
          if (data.composer case final composer?) ...[
            Choice(c.tr('academic.editor.term'), term, {
              for (final t in composer.terms) t.id: t.name,
            }, (v) => set(() => term = v)),
            if (course)
              for (final t in composer.teachers)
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
            if (course)
              if (enrollmentLocked)
                Text(
                  '${c.tr('academic.enrollment.status.$enrollment')} · ${c.tr('academic.enrollment.verifiedHint')}',
                )
              else
                Choice(
                  c.tr('academic.enrollment.label'),
                  enrollment,
                  {
                    for (final s in [
                      if (canClaimEnrolled) 'enrolled',
                      'not_enrolled',
                      'unknown',
                    ])
                      s: c.tr('academic.enrollment.status.$s'),
                  },
                  (v) => set(() => enrollment = v),
                ),
          ],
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
            onChanged: (v) => set(() => signed = v),
          ),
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
            for (final m in [
              'closed_book',
              'open_book',
              'presentation',
              'project_or_paper',
              'mixed',
            ])
              m: c.tr('academic.assessment.methods.$m'),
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
          if (review == null)
            Run(
              c.tr('academic.editor.saveDraft'),
              sending
                  ? null
                  : () async {
                      set(() => sending = true);
                      try {
                        await save();
                        if (c.mounted) c.toast('academic.editor.draftSaved');
                      } finally {
                        if (context.mounted) set(() => sending = false);
                      }
                    },
            ),
          Run(
            c.tr('academic.editor.publish'),
            sending
                ? null
                : () async {
                    if (term == null ||
                        body.trim().isEmpty ||
                        !dimensions.every((k) => ratings[k] != null)) {
                      throw const FormatException();
                    }
                    set(() => sending = true);
                    try {
                      final values = Ratings.fromJson(ratings);
                      if (review != null) {
                        await api.editReview(
                          shortCode: code,
                          body: PatchReviewInputBody(
                            expectedRevision: review.revision,
                            body: body,
                            title: title,
                            signed: signed,
                            ratings: values,
                            assessmentMethod: assessment,
                            grade: result(),
                          ),
                        );
                      } else if (draft != null) {
                        await save();
                        if (!context.mounted) return;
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
                            teacherIds: teachers.toList(),
                            termId: term!,
                            kind: course
                                ? NewReviewKind.course
                                : NewReviewKind.mentor,
                            targetId: id,
                            targetKind: NewReviewTargetKind.fromJson(kind),
                            assessmentMethod: assessment,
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
        ]),
      );
    },
  );
}
