import 'dart:async';

import '../../api/binary.gen.dart';
import '../../core/router.dart' show AppRouteMeta;
import '../../platform/file_bridge.dart';
import '../../core/ui.dart';

Widget feedbackTickets(BuildContext c) => const _Tickets();

class _Tickets extends StatefulWidget {
  const _Tickets();
  @override
  State<_Tickets> createState() => _TicketsState();
}

class _TicketsState extends State<_Tickets> {
  late final s = context.session;
  int generation = 0;
  bool started = false, composing = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (started) return;
    started = true;
    final school = context.param('wikiSchool'),
        code = context.param('wikiCode'),
        version = context.param('wikiVersion');
    if (context.param('category') != 'suggestion' ||
        !schoolSlugPattern.hasMatch(school) ||
        !shortCodePattern.hasMatch(code) ||
        !RegExp(r'^[1-9]\d{0,9}$').hasMatch(version)) {
      return;
    }
    final epoch = s.accountGeneration;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted &&
          s.accountGeneration == epoch &&
          ModalRoute.isCurrentOf(context) == true) {
        unawaited(
          compose({'school': school, 'code': code, 'version': version}),
        );
      }
    });
  }

  Future<void> compose([Map<String, String>? correction]) async {
    if (composing ||
        !s.member ||
        s.closing ||
        !s.foreground.value ||
        !context.allowed('feedback')) {
      return;
    }
    composing = true;
    final owner = (s.sessionEpoch, s.http.principal, s.accountGeneration);
    bool sameOwner() =>
        s.member &&
        !s.closing &&
        owner == (s.sessionEpoch, s.http.principal, s.accountGeneration);
    try {
      final ticket = await _message(context, correction: correction);
      if (!mounted ||
          ticket == null ||
          !sameOwner() ||
          !s.foreground.value ||
          !context.allowed('feedbackDetail')) {
        return;
      }
      await context.push<void>(context.route('feedbackDetail', {'id': ticket}));
      if (mounted && sameOwner()) {
        setState(() => generation++);
      }
    } finally {
      composing = false;
    }
  }

  @override
  Widget build(BuildContext c) => ScopedRouteContent<void>(
    'feedback',
    slivers([
      box(
        StackList([
          Text(c.tr('feedback.description')),
          if (!s.closing)
            Run(c.tr('feedback.newTicket'), compose, filled: true),
        ]),
      ),
      Pages<MemberFeedbackTicket>(
        (cursor) async {
          final page = await s.api.listMyFeedbackTickets(
            cursor: cursor,
            limit: 20,
          );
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
            final epoch = s.accountGeneration;
            await c.push<void>(c.route('feedbackDetail', {'id': t.id}));
            if (mounted && epoch == s.accountGeneration) reload();
          },
        ),
        emptyKey: 'feedback.empty',
        key: ValueKey(generation),
      ),
    ]),
  );
}

bool canReplyToTicket(MemberFeedbackDetailState state) =>
    state == MemberFeedbackDetailState.new2 ||
    state == MemberFeedbackDetailState.processing;

Widget feedbackDetail(BuildContext c) {
  final s = c.session, id = c.param('id');
  if (id.isEmpty) return box(Text(c.tr('error.invalid')));
  return ScopedRouteContent<void>(
    'feedbackDetail',
    Load.sliver(
      () => s.api.getMyFeedbackTicket(id: id),
      (t, reload) => slivers([
        box(
          Tile(
            t.subject,
            caption: [
              t.ticketNo,
              c.tr('feedback.categories.${t.category.value}'),
              c.tr('feedback.states.${t.state.value}'),
              c.date(t.updatedAt),
            ].join(' · '),
            actions: [
              TextButton(
                onPressed: reload,
                child: Text(c.tr('common.refresh')),
              ),
            ],
          ),
        ),
        SliverList.builder(
          itemCount: t.messages.length,
          itemBuilder: (context, index) {
            final m = t.messages[index];
            return Tile(
              c.tr(
                m.direction == FeedbackMessageDirection.outbound
                    ? 'feedback.staffReply'
                    : 'feedback.yourMessage',
              ),
              caption: '${c.date(m.createdAt)}\n${m.body}',
              actions: [
                for (final file in m.attachments) _attachment(c, t.id, file),
              ],
            );
          },
        ),
        if (!s.closing && canReplyToTicket(t.state))
          box(
            Run(c.tr('feedback.sendReply'), () async {
              final generation = s.accountGeneration;
              if (await _message(c, id: id) != null &&
                  generation == s.accountGeneration) {
                reload();
              }
            }, filled: true),
          ),
      ]),
    ),
  );
}

Future<String?> _message(
  BuildContext c, {
  String? id,
  Map<String, String>? correction,
}) => showModalBottomSheet<String>(
  context: c,
  useSafeArea: true,
  isScrollControlled: true,
  enableDrag: false,
  builder: (_) => _Message(ticket: id, correction: correction),
);

class _Message extends StatefulWidget {
  const _Message({this.ticket, this.correction});
  final String? ticket;
  final Map<String, String>? correction;
  @override
  State<_Message> createState() => _MessageState();
}

class _MessageState extends State<_Message> {
  late final session = context.session;
  late final generation = session.accountGeneration;
  final files = <String, String>{};
  (String, String, CreateFeedbackTicketRequestCategory, String)? attempt;
  String? idempotencyKey;
  final subject = TextEditingController(), body = TextEditingController();
  var category = CreateFeedbackTicketRequestCategory.general;
  PreviewCancellation? upload;
  double? progress;
  bool sending = false, initialized = false, closed = false, confirming = false;
  bool get dirty =>
      subject.text.isNotEmpty ||
      body.text.isNotEmpty ||
      files.isNotEmpty ||
      category != CreateFeedbackTicketRequestCategory.general ||
      upload != null;
  Future<void> leave() async {
    if (sending || confirming) return;
    confirming = true;
    try {
      if (dirty && !await confirm(context, 'common.leaveUnsaved')) return;
      if (mounted && ModalRoute.isCurrentOf(context) == true) {
        Navigator.pop(context);
      }
    } finally {
      confirming = false;
    }
  }

  bool get active =>
      mounted &&
      session.foreground.value &&
      session.member &&
      session.accountGeneration == generation &&
      !session.closing &&
      session.capabilities.contains('feedback');
  bool get valid =>
      active &&
      !closed &&
      upload == null &&
      !sending &&
      body.text.trim().isNotEmpty &&
      body.text.trim().runes.length <= 20000 &&
      (widget.ticket != null ||
          (subject.text.trim().isNotEmpty &&
              subject.text.trim().runes.length <= 200));
  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(expire);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (initialized) return;
    initialized = true;
    final source = widget.correction;
    if (source != null) {
      category = CreateFeedbackTicketRequestCategory.suggestion;
      subject.text = context.tr('wiki.feedbackSubject', source);
      body.text = context.tr('wiki.feedbackBody', source);
    }
  }

  void expire() {
    if (generation == session.accountGeneration) return;
    upload?.cancel();
    subject.clear();
    body.clear();
    files.clear();
    attempt = null;
    idempotencyKey = null;
    if (mounted) setState(() {});
  }

  @override
  void dispose() {
    session.sensitive.removeListener(expire);
    upload?.cancel();
    files.clear();
    attempt = null;
    idempotencyKey = null;
    subject.dispose();
    body.dispose();
    super.dispose();
  }

  Future<void> attach({bool image = false}) async {
    if (!active || files.length >= 5 || upload != null || sending) return;
    final op = PreviewCancellation();
    setState(() => upload = op);
    try {
      final file = await session.runSystemPicker(
        () => session.picker.pick(image: image),
        cancel: op.cancelToken,
      );
      if (!active || !op.active || file == null) return;
      if (file.size < 1 || file.name.isEmpty) throw const FormatException();
      final asset = await session.http.upload(
        file,
        CreateUploadBodyPurpose.feedbackAttachment,
        cancellation: op,
        progress: (n) {
          if (active && op.active) setState(() => progress = n / file.size);
        },
      );
      if (active && op.active && asset.isNotEmpty) files[asset] = file.name;
    } catch (_) {
      if (active && op.active) rethrow;
    } finally {
      if (mounted) {
        setState(() {
          upload = null;
          progress = null;
        });
      }
    }
  }

  Future<void> send() async {
    if (!valid) return;
    setState(() => sending = true);
    final id = widget.ticket, attachments = files.keys.toList();
    final input = (
      subject.text.trim(),
      body.text.trim(),
      category,
      attachments.join(','),
    );
    if (attempt != input) {
      attempt = input;
      idempotencyKey = nonce();
    }
    try {
      String submitted;
      if (id == null) {
        final result = await session.api.createFeedbackTicket(
          idempotencyKey: idempotencyKey!,
          body: CreateFeedbackTicketRequest(
            category: category,
            subject: subject.text.trim(),
            body: body.text.trim(),
            mediaAssetIds: attachments,
          ),
        );
        submitted = result.id;
      } else {
        await session.api.appendMyFeedbackMessage(
          id: id,
          idempotencyKey: idempotencyKey!,
          body: AppendMyFeedbackMessageRequest(
            body: body.text.trim(),
            mediaAssetIds: attachments,
          ),
        );
        submitted = id;
      }
      if (!mounted || !active || ModalRoute.isCurrentOf(context) != true) {
        return;
      }
      context.toast(id == null ? 'feedback.submitted' : 'feedback.replied');
      Navigator.of(context).pop(submitted);
    } catch (error) {
      if (!mounted || !active) return;
      if (id == null || statusOf(error) != 409) rethrow;
      setState(() => closed = true);
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  @override
  Widget build(BuildContext c) {
    if (!active) {
      return TextButton(
        onPressed: () => Navigator.of(c).pop(),
        child: Text(c.tr('common.close')),
      );
    }
    final create = widget.ticket == null;
    return PopScope(
      canPop: !sending && !dirty,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) unawaited(leave());
      },
      child: SingleChildScrollView(
        padding: EdgeInsetsDirectional.fromSTEB(
          16,
          16,
          16,
          16 + MediaQuery.viewInsetsOf(c).bottom,
        ),
        child: StackList([
          ListTile(
            title: Text(
              c.tr(create ? 'feedback.newTicket' : 'feedback.sendReply'),
            ),
            trailing: IconButton(
              icon: const ShIcon(ShIconName.x),
              tooltip: c.tr('common.cancel'),
              onPressed: sending ? null : leave,
            ),
          ),
          if (closed) Text(c.tr('error.conflict')),
          if (create) ...[
            Choice(
              c.tr('feedback.category'),
              category,
              {
                for (final k in CreateFeedbackTicketRequestCategory.values)
                  k: c.tr('feedback.categories.${k.value}'),
              },
              (v) {
                if (!sending) setState(() => category = v);
              },
            ),
            TextFormField(
              controller: subject,
              maxLength: 200,
              enabled: !sending,
              onChanged: (_) => setState(() {}),
              decoration: InputDecoration(
                floatingLabelBehavior: FloatingLabelBehavior.auto,
                labelText: c.tr('feedback.subject'),
              ),
            ),
          ],
          TextFormField(
            controller: body,
            readOnly: closed,
            minLines: 4,
            maxLines: 10,
            maxLength: 20000,
            enabled: !sending,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(
              floatingLabelBehavior: FloatingLabelBehavior.auto,
              labelText: c.tr(
                create ? 'feedback.body' : 'feedback.replyPlaceholder',
              ),
            ),
          ),
          for (final entry in files.entries)
            ListTile(
              title: Text(entry.value),
              trailing: IconButton(
                tooltip: c.tr('common.remove'),
                icon: const ShIcon(ShIconName.x),
                onPressed: sending
                    ? null
                    : () => setState(() => files.remove(entry.key)),
              ),
            ),
          if (upload != null) ...[
            LinearProgressIndicator(value: progress),
            TextButton(
              onPressed: upload!.cancel,
              child: Text(c.tr('common.cancel')),
            ),
          ] else if (!closed)
            Wrap(
              children: [
                Run(
                  "${c.tr('feedback.addAttachment')} (${files.length}/5)",
                  sending || files.length >= 5 ? null : attach,
                ),
                Run(
                  c.tr('community.image'),
                  sending || files.length >= 5
                      ? null
                      : () => attach(image: true),
                ),
              ],
            ),
          Run(c.tr('common.submit'), valid ? send : null, filled: true),
        ]),
      ),
    );
  }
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
    leading: const ShIcon(ShIconName.fileText),
    title: Text(file.filename),
    subtitle: Text(
      [
        file.mimeType,
        '\u2066${formatBytes(file.sizeBytes)}\u2069',
        if (file.status == FeedbackAttachmentStatus.rejected)
          c.tr('feedback.attachmentRejected')
        else if (!allowed)
          c.tr('feedback.attachmentUnavailable'),
      ].join(' · '),
      style: const TextStyle(fontFeatures: tabular),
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
