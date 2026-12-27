import '../../api/binary.gen.dart';
import '../../core/router.dart' show AppRouteMeta;
import '../../platform/file_bridge.dart';
import '../../core/ui.dart';
import '../resources/resources.dart';

Widget feedbackTickets(BuildContext c) {
  final api = c.session.api;
  var generation = 0;
  return StatefulBuilder(
    builder: (context, set) => slivers([
      box(
        StackList([
          Text(c.tr('feedback.description')),
          if (!c.session.closing)
            Run(c.tr('feedback.newTicket'), () async {
              final ticket = await _message(c);
              if (ticket == null || !context.mounted) return;
              await c.push<void>(c.route('feedbackDetail', {'id': ticket}));
              if (context.mounted) set(() => generation++);
            }, filled: true),
        ]),
      ),
      Pages<MemberFeedbackTicket>(
        (cursor) async {
          final page = await api.listMyFeedbackTickets(cursor: cursor);
          return (items: page.items, next: page.nextCursor);
        },
        (t, reload) => Tile(
          t.subject,
          caption: [
            t.ticketNo,
            c.tr('feedback.categories.${t.category.value}'),
            c.tr('feedback.states.${t.state.value}'),
            c.date(t.updatedAt),
          ].join(' · '),
          onTap: () async {
            await c.push<void>(c.route('feedbackDetail', {'id': t.id}));
            reload();
          },
        ),
        key: ValueKey(generation),
      ),
    ]),
  );
}

bool canReplyToTicket(MemberFeedbackDetailState state) =>
    state != MemberFeedbackDetailState.spam &&
    state != MemberFeedbackDetailState.resolved;

Widget feedbackDetail(BuildContext c) {
  final api = c.session.api, id = c.param('id');
  return Load(
    () => api.getMyFeedbackTicket(id: id),
    (t, reload) => StackList([
      Tile(
        t.subject,
        caption: '${t.ticketNo} · ${c.tr('feedback.states.${t.state.value}')}',
        actions: [
          TextButton(onPressed: reload, child: Text(c.tr('common.refresh'))),
        ],
      ),
      for (final m in t.messages)
        Tile(
          c.tr(
            m.direction == FeedbackMessageDirection.outbound
                ? 'feedback.staffReply'
                : 'feedback.yourMessage',
          ),
          caption: '${c.date(m.createdAt)}\n${m.body}',
          actions: [
            for (final file in m.attachments) _attachment(c, t.id, file),
          ],
        ),
      if (!c.session.closing && canReplyToTicket(t.state))
        Run(c.tr('feedback.sendReply'), () async {
          if (await _message(c, id: id) != null) reload();
        }, filled: true),
    ]),
  );
}

Future<String?> _message(BuildContext c, {String? id}) async {
  var subject = '', body = '';
  var category = CreateFeedbackTicketRequestCategory.general;
  final files = <String, String>{};
  final api = c.session.api;
  String? submitted;
  await panel(
    c,
    c.tr(id == null ? 'feedback.newTicket' : 'feedback.sendReply'),
    StatefulBuilder(
      builder: (sheet, set) => StackList([
        if (id == null) ...[
          Choice(sheet.tr('feedback.category'), category, {
            for (final k in CreateFeedbackTicketRequestCategory.values)
              k: sheet.tr('feedback.categories.${k.value}'),
          }, (v) => set(() => category = v)),
          Input(sheet.tr('feedback.subject'), (v) => subject = v),
        ],
        Input(
          sheet.tr(id == null ? 'feedback.body' : 'feedback.replyPlaceholder'),
          (v) => body = v,
          multiline: true,
        ),
        assetPicker(
          sheet,
          files,
          purpose: CreateUploadBodyPurpose.feedbackAttachment,
          maxFiles: 5,
          label: 'feedback.addAttachment',
        ),
        Run(sheet.tr('common.submit'), () async {
          if (body.trim().isEmpty || id == null && subject.trim().isEmpty) {
            throw const FormatException();
          }
          final attachments = files.keys.toList();
          if (id == null) {
            final ticket = await api.createFeedbackTicket(
              idempotencyKey: nonce(),
              body: CreateFeedbackTicketRequest(
                category: category,
                subject: subject.trim(),
                body: body.trim(),
                mediaAssetIds: attachments,
              ),
            );
            submitted = ticket.id;
          } else {
            await api.appendMyFeedbackMessage(
              id: id,
              idempotencyKey: nonce(),
              body: AppendMyFeedbackMessageRequest(
                body: body.trim(),
                mediaAssetIds: attachments,
              ),
            );
            submitted = id;
          }
          if (sheet.mounted) sheet.pop();
        }, filled: true),
      ]),
    ),
  );
  return submitted;
}

// The contract only exposes the globally authorized attachment reader.
// Owning a ticket grants access to its thread, not to that reader.
bool canDownloadAttachment(Principal? user, FeedbackAttachment file) =>
    file.status == FeedbackAttachmentStatus.stored &&
    TemporaryFiles.formats.containsKey(file.mimeType) &&
    AppRouteMeta.permits(user, 'feedback.read', globalScope: true);

Widget _attachment(BuildContext c, String ticketId, FeedbackAttachment file) {
  final allowed = canDownloadAttachment(c.session.user, file);
  return ListTile(
    leading: const Icon(Icons.attach_file),
    title: Text(file.filename),
    subtitle: Text(
      [
        file.mimeType,
        '${file.sizeBytes} B',
        if (file.status == FeedbackAttachmentStatus.rejected)
          c.tr('feedback.attachmentRejected')
        else if (!allowed)
          c.tr('feedback.attachmentUnavailable'),
      ].join(' · '),
    ),
    trailing: !allowed
        ? null
        : Run.export(c.tr('resources.download'), (intent) async {
            final session = c.session;
            if (!canDownloadAttachment(session.user, file)) return;
            final path = BinaryEndpoint.downloadAdminFeedbackAttachment.template
                .replaceFirst('{id}', Uri.encodeComponent(ticketId))
                .replaceFirst('{att_id}', Uri.encodeComponent(file.id));
            await session.http.download(
              path,
              file.mimeType,
              session.files,
              userAction: intent,
            );
          }),
  );
}
