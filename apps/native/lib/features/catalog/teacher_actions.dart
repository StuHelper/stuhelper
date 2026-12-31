import '../../core/ui.dart';
import '../moderation/report.dart';
import '../resources/resources.dart';

Widget teacherNotes(BuildContext c, String school, String code) {
  final api = c.session.api;
  return Load(() => api.listCourseTeacherNotes(school: school, shortCode: code), (
    notes,
    reload,
  ) {
    final mine = notes.items
        .where((n) => n.teacherId == notes.editableTeacherId && n.mine)
        .firstOrNull;
    return StackList([
      Text(
        c.tr('academic.teacherNotes.title'),
        style: Theme.of(c).textTheme.titleMedium,
      ),
      if (notes.items.isEmpty) Text(c.tr('academic.teacherNotes.empty')),
      for (final note in notes.items)
        Tile(
          note.teacherName,
          caption: [
            if (note.assessment.isNotEmpty)
              '${c.tr('academic.teacherNotes.assessment')} · ${note.assessment}',
            if (note.referencesText.isNotEmpty)
              '${c.tr('academic.teacherNotes.references')} · ${note.referencesText}',
            if (note.officeHours.isNotEmpty)
              '${c.tr('academic.teacherNotes.officeHours')} · ${note.officeHours}',
          ].join('\n'),
        ),
      if (!c.session.closing &&
          notes.canEdit &&
          notes.editableTeacherId?.isNotEmpty == true) ...[
        Run(c.tr('academic.teacherNotes.edit'), () async {
          final s = c.session, generation = s.sensitive.value;
          bool active() =>
              c.mounted &&
              generation == s.sensitive.value &&
              s.foreground.value &&
              s.member &&
              !s.closing;
          var assessment = mine?.assessment ?? '',
              references = mine?.referencesText ?? '',
              hours = mine?.officeHours ?? '';
          await editPanel(
            c,
            c.tr('academic.teacherNotes.edit'),
            Builder(
              builder: (sheet) => StackList([
                Input(
                  c.tr('academic.teacherNotes.assessment'),
                  (v) => assessment = v,
                  initial: assessment,
                  multiline: true,
                ),
                Input(
                  c.tr('academic.teacherNotes.references'),
                  (v) => references = v,
                  initial: references,
                  multiline: true,
                ),
                Input(
                  c.tr('academic.teacherNotes.officeHours'),
                  (v) => hours = v,
                  initial: hours,
                  multiline: true,
                ),
                Run(c.tr('common.save'), () async {
                  if (!active()) return;
                  if ([
                    assessment,
                    references,
                    hours,
                  ].every((v) => v.trim().isEmpty)) {
                    throw const FormatException();
                  }
                  await api.upsertCourseTeacherNote(
                    school: school,
                    shortCode: code,
                    body: TeacherNoteBody(
                      assessment: assessment.trim(),
                      referencesText: references.trim(),
                      officeHours: hours.trim(),
                    ),
                  );
                  if (!active() || !sheet.mounted) return;
                  sheet.pop();
                  if (c.mounted) c.toast('academic.teacherNotes.saved');
                  reload();
                }, filled: true),
              ]),
            ),
          );
        }),
        if (mine != null)
          Run(c.tr('common.delete'), () async {
            if (!await confirm(c, 'academic.teacherNotes.confirmDelete') ||
                !c.mounted) {
              return;
            }
            await api.deleteCourseTeacherNote(school: school, shortCode: code);
            if (c.mounted) c.toast('academic.teacherNotes.deleted');
            reload();
          }),
      ],
    ]);
  });
}

Widget homepageActions(
  BuildContext c,
  String school,
  String code,
  TeacherHomepagePublicResponse hp,
  VoidCallback reload,
) {
  final api = c.session.api;
  return StackList([
    if (!c.session.closing &&
        hp.profile != null &&
        hp.pageVisibility ==
            TeacherHomepagePublicResponsePageVisibility.visible)
      report(c, (category, reason) async {
        final receipt = await api.submitTeacherHomepageComplaint(
          school: school,
          shortCode: code,
          idempotencyKey: nonce(),
          body: SubmitTeacherHomepageComplaintRequest(
            category: category,
            reason: reason,
          ),
        );
        if (c.mounted) await showTaskReceipt(c, receipt.taskId);
      }, label: 'teacherHomepage.complaint'),
    if (hp.canManage) ...[
      if (!c.session.closing)
        Run(c.tr('teacherHomepage.manageSelf'), () async {
          final s = c.session;
          if (!s.member || s.closing) return;
          final owner = (
            s.sessionEpoch,
            s.http.principal,
            s.schoolEpoch,
            s.denialEpoch,
          );
          final page = ModalRoute.of(c);
          final navigator = Navigator.of(c);
          bool ownsForm() =>
              page?.isActive != false &&
              s.member &&
              !s.closing &&
              owner ==
                  (
                    s.sessionEpoch,
                    s.http.principal,
                    s.schoolEpoch,
                    s.denialEpoch,
                  );
          var kind = SubmitTeacherHomepageRequestRequestKind.correction;
          var reason = '', note = '', text = '', label = '';
          var field = HomepageFieldSelectorField.position;
          var hidden = false;
          final rules = <HomepageFieldSelector, HomepageFieldRule>{};
          final photos = <String, String>{};
          var uploading = false;
          var ruleVersion = 0;
          TeacherHomepageSubmissionReceipt? submitted;
          final form = StatefulBuilder(
            builder: (sheet, set) {
              final hidePage =
                  kind == SubmitTeacherHomepageRequestRequestKind.hide2;
              final dynamicField =
                  field == HomepageFieldSelectorField.fields ||
                  field == HomepageFieldSelectorField.sections;
              return StackList([
                Text(sheet.tr('teacherHomepage.manageIntro')),
                AbsorbPointer(
                  absorbing: uploading,
                  child: Choice(sheet.tr('teacherHomepage.requestKind'), kind, {
                    for (final k
                        in SubmitTeacherHomepageRequestRequestKind.values)
                      k: sheet.tr('teacherHomepage.kinds.${k.value}'),
                  }, (v) => set(() => kind = v)),
                ),
                if (!hidePage) ...[
                  for (final rule in rules.values)
                    ListTile(
                      title: Text(
                        sheet.tr(
                          'teacherHomepage.fields.${rule.field.field.value}',
                        ),
                      ),
                      subtitle: Text(
                        [
                          if (rule.field.label != null) rule.field.label!,
                          rule.hidden
                              ? sheet.tr('teacherHomepage.fieldHide')
                              : rule.override!.text!,
                        ].join(' · '),
                      ),
                      trailing: IconButton(
                        icon: const ShIcon(ShIconName.x),
                        tooltip: sheet.tr('teacherHomepage.removeRule'),
                        onPressed: () => set(() => rules.remove(rule.field)),
                      ),
                    ),
                  Choice(
                    sheet.tr('teacherHomepage.fieldTarget'),
                    field,
                    {
                      for (final f in HomepageFieldSelectorField.values)
                        if (f != HomepageFieldSelectorField.supervisors &&
                            f != HomepageFieldSelectorField.photo)
                          f: sheet.tr('teacherHomepage.fields.${f.value}'),
                    },
                    (v) => set(() {
                      field = v;
                      text = '';
                      label = '';
                    }),
                  ),
                  if (dynamicField)
                    Input(
                      sheet.tr('teacherHomepage.fieldTarget'),
                      (v) => label = v,
                      key: ValueKey(('label', field, ruleVersion)),
                    ),
                  SwitchListTile(
                    title: Text(sheet.tr('teacherHomepage.fieldHide')),
                    value: hidden,
                    onChanged: (v) => set(() => hidden = v),
                  ),
                  if (!hidden)
                    Input(
                      sheet.tr('teacherHomepage.fieldOverride'),
                      (v) => text = v,
                      multiline: true,
                      initial: text,
                      key: ValueKey((field, ruleVersion)),
                    ),
                  Run(sheet.tr('teacherHomepage.addRule'), () async {
                    if ((!hidden && text.trim().isEmpty) ||
                        dynamicField && label.trim().isEmpty) {
                      throw const FormatException();
                    }
                    final selector = HomepageFieldSelector(
                      field: field,
                      label: dynamicField ? label.trim() : null,
                    );
                    set(() {
                      rules.removeWhere(
                        (k, _) => k.field == field && k.label == selector.label,
                      );
                      ruleVersion++;
                      rules[selector] = HomepageFieldRule(
                        field: selector,
                        hidden: hidden,
                        override: hidden
                            ? null
                            : HomepageFieldOverride(text: text.trim()),
                      );
                      text = '';
                      label = '';
                      hidden = false;
                    });
                  }),
                  AssetPicker(
                    photos,
                    school: school,
                    image: true,
                    maxFiles: 1,
                    purpose: CreateUploadBodyPurpose.teacherHomepageImage,
                    label: 'teacherHomepage.uploadPhoto',
                    onBusyChanged: (busy) {
                      if (sheet.mounted) set(() => uploading = busy);
                    },
                  ),
                ],
                Input(
                  sheet.tr('teacherHomepage.reason'),
                  (v) => reason = v,
                  initial: reason,
                  multiline: true,
                  key: const ValueKey('reason'),
                ),
                Input(
                  sheet.tr('teacherHomepage.note'),
                  (v) => note = v,
                  initial: note,
                  multiline: true,
                  key: const ValueKey('note'),
                ),
                Run(
                  sheet.tr('teacherHomepage.submitRequest'),
                  uploading
                      ? null
                      : () async {
                          if (!ownsForm() || !s.foreground.value) return;
                          final denial = s.denialEpoch;
                          if (reason.trim().isEmpty ||
                              !hidePage && rules.isEmpty && photos.isEmpty) {
                            throw const FormatException();
                          }
                          final receipt = await api
                              .submitTeacherHomepageRequest(
                                school: school,
                                shortCode: code,
                                idempotencyKey: nonce(),
                                body: SubmitTeacherHomepageRequestRequest(
                                  kind: kind,
                                  reason: reason.trim(),
                                  note: note.trim(),
                                  rules: hidePage
                                      ? null
                                      : rules.values.toList(),
                                  photoAssetId: hidePage
                                      ? null
                                      : photos.keys.firstOrNull,
                                ),
                              );
                          if (!sheet.mounted ||
                              !ownsForm() ||
                              !s.foreground.value ||
                              denial != s.denialEpoch ||
                              ModalRoute.isCurrentOf(sheet) != true) {
                            return;
                          }
                          submitted = receipt;
                          navigator.pop();
                        },
                  filled: true,
                ),
              ]);
            },
          );
          await panel(
            c,
            c.tr('teacherHomepage.manageTitle'),
            ListenableBuilder(
              listenable: Listenable.merge([
                s.sensitive,
                s.navigation,
                s.foreground,
              ]),
              child: form,
              builder: (sheet, child) => ownsForm()
                  ? IgnorePointer(ignoring: !s.foreground.value, child: child)
                  : ShEmptyState(sheet.tr('error.forbidden')),
            ),
          );
          if (!ownsForm() || !s.foreground.value || !navigator.mounted) return;
          if (submitted case final receipt?) {
            await showTaskReceipt(navigator.context, receipt.taskId);
          }
          if ((submitted != null || !c.mounted) &&
              ownsForm() &&
              s.foreground.value) {
            reload();
          }
        }),
      ExpansionTile(
        title: Text(c.tr('teacherHomepage.myRequests')),
        children: [
          Load(
            () => api.listMyTeacherHomepageRequests(
              school: school,
              shortCode: code,
            ),
            (requests, _) => StackList([
              if (requests == null || requests.isEmpty)
                Text(c.tr('teacherHomepage.noRequests')),
              for (final r
                  in requests ?? const <MyTeacherHomepageRequestItem>[])
                Tile(
                  r.ticketNo,
                  caption: [
                    c.tr('teacherHomepage.kinds.${r.payload.kind.value}'),
                    c.tr('teacherHomepage.requestStates.${r.state.value}'),
                    c.date(r.createdAt),
                    r.reason,
                    ?r.decisionReason,
                  ].join('\n'),
                ),
            ]),
          ),
        ],
      ),
    ],
  ]);
}
