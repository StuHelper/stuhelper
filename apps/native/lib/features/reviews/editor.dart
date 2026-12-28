import 'dart:convert';

import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../catalog/recent_courses.dart';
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
      bool editable() =>
          review == null ||
          review.mine &&
              review.id == reviewId &&
              (review.state == ReviewState.withdrawn ||
                  review.state == ReviewState.published &&
                      review.editUntil?.isAfter(DateTime.now()) == true);
      if (!editable()) {
        throw const FormatException();
      }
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
      final payload = draft?.payload;
      var title = review?.title ?? payload?.title ?? '',
          body =
              review?.body ??
              payload?.body ??
              (draft == null
                  ? c.tr(
                      course
                          ? 'academic.editor.courseTemplate'
                          : 'academic.editor.mentorTemplate',
                    )
                  : '');
      var term =
              review?.termId ??
              payload?.termId ??
              (course && draft == null ? composer?.enrolledTermId : null),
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
      Grade? result() {
        if (!course || scale == 'none') return null;
        if (scale == 'percent' &&
            (!RegExp(r'^\d{1,3}$').hasMatch(score.trim()) ||
                int.parse(score) > 100)) {
          throw const FormatException();
        }
        if (scale.endsWith('_level') && score.isEmpty) {
          throw const FormatException();
        }
        return Grade.fromJson(<String, Object?>{
          'scale': scale,
          if (scale != 'withdrawn')
            'value': scale == 'percent' ? int.parse(score) : score,
        });
      }

      bool conflict = false;
      ReviewDraft? latest;
      var formVersion = 0;
      ({String id, int revision, String key, String payload})? publication;
      List<String> selectedTeachers() => teachers
          .where((id) => composer?.termTeacherIds[term]?.contains(id) ?? false)
          .toList();
      DraftPayload fields() {
        if (title.runes.length > 200 || body.runes.length > 20000) {
          throw const FormatException();
        }
        return DraftPayload(
          title: reply ? null : title,
          body: body,
          termId: course ? term : null,
          signed: signed,
          teacherIds: course ? selectedTeachers() : null,
          ratings: course ? DraftRatings.fromJson(ratings) : null,
          grade: result(),
          assessmentMethod: course && assessment != null
              ? DraftPayloadAssessmentMethod.fromJson(assessment)
              : null,
          enrollmentStatus: course
              ? DraftPayloadEnrollmentStatus.fromJson(enrollment)
              : null,
          disclosures: draft?.payload.disclosures,
        );
      }

      Object snapshot() => (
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
      var baseline = snapshot();

      Future<void> save({bool publish = false}) async {
        final submitted = snapshot();
        final values = fields();
        final saved = draft == null
            ? await api.createReviewDraft(
                idempotencyKey: nonce(),
                body: NewDraft(
                  kind: course ? NewDraftKind.course : NewDraftKind.mentor,
                  school: school,
                  targetId: id,
                  targetKind: NewDraftTargetKind.fromJson(kind),
                  payload: values,
                ),
              )
            : await api.updateReviewDraft(
                id: draft!.id,
                body: EditDraftInputBody(
                  expectedRevision: draft!.revision,
                  withdrawn: publish && draft!.withdrawn ? false : null,
                  payload: values,
                ),
              );
        // An update can lose its target between opening and publishing.
        unavailable =
            !matches(saved) || (draft != null && draft!.id != saved.id);
        if (!unavailable) {
          draft = saved;
          baseline = submitted;
          teachers
            ..clear()
            ..addAll(saved.payload.teacherIds ?? const <String>[]);
        }
      }

      void resolve({required bool keep}) {
        final fresh = latest!;
        final p = fresh.payload;
        final previous = draft!.payload.teacherIds ?? const <String>[];
        final sameTeachers =
            teachers.length == previous.length &&
            teachers.containsAll(previous);
        if (!keep || sameTeachers) {
          teachers
            ..clear()
            ..addAll(p.teacherIds ?? const <String>[]);
        }
        if (!keep) {
          title = p.title ?? '';
          body = p.body ?? '';
          term = p.termId;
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
          baseline = snapshot();
        }
        draft = fresh;
        conflict = false;
        latest = null;
        publication = null;
      }

      void onError(Object error) {
        if (statusOf(error) == 409 && draft != null && !unavailable) {
          conflict = true;
          publication = null;
          latest = null;
        } else {
          throw error;
        }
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
            if (draft != null && draft!.id == draftId)
              Run(c.tr('me.deleteDraft'), () async {
                if (!await confirm(c, 'me.deleteDraftConfirm') ||
                    !context.mounted) {
                  return;
                }
                await api.deleteReviewDraft(id: draft!.id);
                if (context.mounted) context.pop();
              }),
          ]);
        }
        final form = StackList([
          if (draft case final saved?) ...[
            Text(draftContext(c, saved)),
            if (saved.withdrawn) Text(draftExpiry(c, saved)),
          ],
          if (conflict) ...[
            Text(c.tr('academic.editor.conflict')),
            Run(c.tr('academic.editor.loadLatest'), () async {
              final fresh = await api.getReviewDraft(id: draft!.id);
              if (!context.mounted || !conflict) return;
              set(() {
                unavailable = !matches(fresh) || fresh.id != draft!.id;
                if (!unavailable) latest = fresh;
              });
            }),
            if (latest case final remote?) ...[
              ShCard(
                StackList([
                  Text(
                    remote.payload.title ?? c.tr('academic.editor.untitled'),
                  ),
                  Text(remote.payload.body ?? ''),
                ]),
              ),
              Wrap(
                children: [
                  TextButton(
                    onPressed: () => set(() => resolve(keep: false)),
                    child: Text(c.tr('academic.editor.useLatest')),
                  ),
                  TextButton(
                    onPressed: () => set(() => resolve(keep: true)),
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
            if (draft == null && composer.enrolledTermId != null)
              Text(c.tr('academic.enrollment.autoPrefilled')),
            Choice(
              c.tr('academic.editor.term'),
              term,
              {for (final t in composer.terms) t.id: t.name},
              (v) => set(() {
                if (v != term) teachers.clear();
                term = v;
              }),
            ),
            Text(
              c.tr(
                composer.terms.isEmpty
                    ? 'academic.editor.noTerms'
                    : term == null
                    ? 'academic.editor.teachersPending'
                    : composer.termTeacherIds[term]?.isNotEmpty == true
                    ? 'academic.editor.teacherHint'
                    : 'academic.editor.noTeachers',
              ),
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
              (v) => set(() => title = v),
              initial: title,
              key: ValueKey(('title', formVersion)),
            ),
          Input(
            c.tr('academic.editor.body'),
            (v) => set(() => body = v),
            initial: body,
            key: ValueKey(('body', formVersion)),
            multiline: true,
          ),
          if (review == null && !reply) ...[
            if (course) Text(c.tr('academic.editor.courseWritingTip')),
            if (draft == null) Text(c.tr('academic.editor.templateHint')),
          ],
          SwitchListTile(
            value: signed,
            subtitle: signed ? Text(c.tr('academic.editor.signedHint')) : null,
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
            Choice(c.tr('academic.assessment.title'), assessment ?? '', {
              '': c.tr('common.notSpecified'),
              for (final m in NewReviewAssessmentMethod.values)
                m.value: c.tr('academic.assessment.methods.${m.value}'),
            }, (v) => set(() => assessment = v.isEmpty ? null : v)),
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
                (v) => set(() => score = v),
                initial: score,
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
              }, (v) => set(() => score = v)),
          ],
          if (review == null)
            Run(
              c.tr('academic.editor.saveDraft'),
              sending || conflict
                  ? null
                  : () async {
                      if (sending || conflict) return;
                      set(() => sending = true);
                      try {
                        publication = null;
                        await save();
                        if (c.mounted && !unavailable) {
                          c.toast('academic.editor.draftSaved');
                        }
                      } catch (error) {
                        onError(error);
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
            sending || conflict || composer?.eligible == false
                ? null
                : () async {
                    if (sending || conflict) return;
                    if (!editable() ||
                        body.trim().isEmpty ||
                        (!reply &&
                            body.trim() ==
                                c.tr(
                                  course
                                      ? 'academic.editor.courseTemplate'
                                      : 'academic.editor.mentorTemplate',
                                )) ||
                        title.runes.length > 200 ||
                        body.runes.length > 20000 ||
                        (course &&
                            (term == null ||
                                (composer != null &&
                                    !composer.terms.any((t) => t.id == term)) ||
                                !dimensions.every(
                                  (k) => const {
                                    1,
                                    2,
                                    3,
                                    4,
                                    5,
                                  }.contains(ratings[k]),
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
                        final pending = publication;
                        if (pending == null ||
                            pending.id != draft!.id ||
                            pending.revision != draft!.revision ||
                            pending.payload != jsonEncode(fields().toJson())) {
                          await save(publish: true);
                          if (!context.mounted ||
                              unavailable ||
                              session.denialEpoch != epoch) {
                            return;
                          }
                          publication = (
                            id: draft!.id,
                            revision: draft!.revision,
                            key: nonce(),
                            payload: jsonEncode(fields().toJson()),
                          );
                        }
                        if (!context.mounted ||
                            unavailable ||
                            session.denialEpoch != epoch) {
                          return;
                        }
                        await api.publishReviewDraft(
                          id: publication!.id,
                          idempotencyKey: publication!.key,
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
                            teacherIds: course ? selectedTeachers() : null,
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
                    } catch (error) {
                      onError(error);
                    } finally {
                      if (context.mounted) set(() => sending = false);
                    }
                  },
            filled: true,
          ),
        ]);
        final dirty = snapshot() != baseline;
        return PopScope(
          canPop: !dirty && !sending,
          onPopInvokedWithResult: (popped, _) async {
            if (popped || sending || !dirty) return;
            if (await confirm(context, 'common.leaveUnsaved') &&
                context.mounted) {
              context.pop();
            }
          },
          child: form,
        );
      }

      return buildForm;
    },
    (builder, _) => StatefulBuilder(builder: builder),
  );
}
