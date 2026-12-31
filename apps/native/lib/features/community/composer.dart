part of 'posts.dart';

Widget publish(BuildContext c) {
  final s = c.session, school = c.school, code = c.param('code');
  if (school.isEmpty || s.closing) return Text(c.tr('notFound.disabled'));
  return Load(
    () async {
      final p = code.isEmpty ? null : await _loadPost(c);
      if (!c.mounted ||
          code.isNotEmpty &&
              (p == null || !_editable(p) || p.school != school)) {
        return null;
      }
      final meta = await s.api.communityMeta(school: school);
      return (post: p, meta: meta);
    },
    (data, reload) {
      if (data == null || !data.meta.postsEnabled) {
        return Text(c.tr('community.unavailable'));
      }
      final p = data.post, meta = data.meta;
      final requested = p?.channel ?? c.param('channel');
      final requestedZone = p?.zone.value ?? c.param('zone');
      final zone = _coreChannels.containsKey(requestedZone)
          ? requestedZone
          : _coreChannels.keys
                    .where((z) => _channels(c, meta, z).containsKey(requested))
                    .firstOrNull ??
                'square';
      final options = _channels(c, meta, zone);
      final kind = p == null ? c.param('linked_kind') : p.linkedKind ?? '';
      final id = p == null ? c.param('linked_id') : p.linkedId ?? '';
      if ((requested.isNotEmpty && !options.containsKey(requested)) ||
          kind.isEmpty != id.isEmpty ||
          (p == null &&
              kind.isNotEmpty &&
              !_kinds(c, meta, zone).contains(kind))) {
        return Text(c.tr('community.unavailable'));
      }
      return _Composer(
        school: school,
        post: p,
        meta: meta,
        zone: zone,
        channel: requested.isEmpty ? options.keys.first : requested,
        link: (
          kind: kind,
          id: id,
          name: p?.linkedTitle ?? p?.linkedCard?.title ?? '',
        ),
        reload: reload,
        key: ValueKey((code, p?.revision)),
      );
    },
  );
}

class _Composer extends StatefulWidget {
  const _Composer({
    required this.school,
    required this.post,
    required this.meta,
    required this.zone,
    required this.channel,
    required this.link,
    required this.reload,
    super.key,
  });
  final String school, zone, channel;
  final CommunityPostObject? post;
  final CommunityMeta meta;
  final _Link link;
  final VoidCallback reload;
  @override
  State<_Composer> createState() => _ComposerState();
}

class _ComposerState extends State<_Composer> {
  final write = CommunityWrite();
  late final session = context.session;
  late final generation = session.sensitive.value;
  late CommunityPostObject? p = widget.post;
  late String title = p?.title ?? '',
      body = p?.body ?? '',
      tags = p?.tags.join(', ') ?? '',
      zone = widget.zone,
      channel = widget.channel,
      campus =
          schoolCampuses(context)
              .where((i) => i.slug == context.param('campus'))
              .firstOrNull
              ?.id ??
          '',
      location = p?.mutualAid?.location ?? '',
      time = p?.mutualAid?.timeHint ?? '',
      contact = p?.mutualAid?.contactHint ?? '';
  late bool anonymous = p?.anonymous ?? false;
  late _Link link = widget.link;
  late final files = {
    for (final image in p?.images ?? const <CommunityImage>[])
      image.mediaAssetId: image.mimeType,
  };
  bool dirty = false, sending = false, conflict = false;
  String? invalidFields;
  PreviewCancellation? upload;
  double progress = 0;
  bool get current =>
      mounted &&
      session.foreground.value &&
      generation == session.sensitive.value &&
      session.member &&
      !session.closing;
  @override
  void dispose() {
    upload?.cancel();
    super.dispose();
  }

  void changed(VoidCallback edit) => setState(() {
    dirty = true;
    invalidFields = null;
    edit();
  });

  Future<void> add() async {
    if (upload != null || files.length >= 9 || !current || sending) return;
    final token = PreviewCancellation();
    setState(() {
      upload = token;
      progress = 0;
    });
    try {
      final file = await session.runSystemPicker(
        () => session.picker.pick(image: true),
        cancel: token.cancelToken,
      );
      if (!mounted || !current || file == null || !token.active) return;
      if (file.size <= 0 || file.size > 10 * 1024 * 1024) {
        context.toast('error.payload_too_large');
        return;
      }
      if (!RegExp(
        r'\.(png|jpe?g|gif|webp)$',
        caseSensitive: false,
      ).hasMatch(file.name)) {
        context.toast('error.unsupported_media_type');
        return;
      }
      final id = await session.http.upload(
        file,
        CreateUploadBodyPurpose.communityImage,
        schoolSlug: widget.school,
        cancellation: token,
        progress: (n) {
          if (current && token.active) setState(() => progress = n / file.size);
        },
      );
      if (current && token.active) changed(() => files[id] = file.name);
    } catch (_) {
      if (token.active) rethrow;
    } finally {
      if (mounted) setState(() => upload = null);
    }
  }

  Future<void> submit() async {
    if (!current ||
        upload != null ||
        sending ||
        !widget.meta.postsEnabled ||
        conflict) {
      return;
    }
    final aid = zone == 'mutual_aid';
    List<String>? parsedTags;
    try {
      parsedTags = parseTags(tags, max: 4, length: 64);
    } on FormatException {
      // Include the tag limit in the same field-level validation summary.
    }
    final invalid = [
      if (title.trim().isEmpty || title.runes.length > 120)
        context.tr('academic.editor.title'),
      if (body.trim().isEmpty || body.runes.length > 8000)
        context.tr('community.body'),
      if (anonymous && !widget.meta.allowAnonymous)
        context.tr('community.anonymous'),
      if (link.id.isEmpty != link.kind.isEmpty ||
          link.kind.isNotEmpty &&
              !_kinds(context, widget.meta, zone).contains(link.kind))
        context.tr('community.link'),
      if (!_channels(context, widget.meta, zone).containsKey(channel))
        context.tr('community.channel'),
      if (aid && location.runes.length > 200) context.tr('community.location'),
      if (aid && time.runes.length > 200) context.tr('community.time'),
      if (aid && contact.runes.length > 200) context.tr('community.contact'),
      if (parsedTags == null) context.tr('tags.hint', {'max': 4}),
    ];
    if (invalid.isNotEmpty) {
      setState(
        () => invalidFields = context.tr('academic.editor.missing', {
          'items': invalid.join(' · '),
        }),
      );
      return;
    }
    final fields = EditPost(
      expectedRevision: p?.revision ?? 0,
      title: title,
      body: body,
      anonymous: anonymous,
      tags: parsedTags!,
      linkedKind: link.kind,
      linkedId: link.id.isEmpty ? null : link.id,
      mediaAssetIds: files.keys.toList(),
      mutualAid: aid
          ? MutualAidInput(
              location: location,
              timeHint: time,
              contactHint: contact,
            )
          : null,
    );
    final api = session.api;
    setState(() => sending = true);
    try {
      await write.run([fields.toJson(), zone, channel, campus], (key) async {
        final result = p != null
            ? await api.editCommunityPost(
                shortCode: p!.shortCode,
                idempotencyKey: key,
                body: fields,
              )
            : await api.createCommunityPost(
                school: widget.school,
                idempotencyKey: key,
                body: NewPost(
                  zone: NewPostZone.fromJson(zone),
                  channel: channel,
                  title: title,
                  body: body,
                  anonymous: anonymous,
                  campusId: campus.isEmpty ? null : campus,
                  tags: fields.tags,
                  linkedKind: fields.linkedKind,
                  linkedId: fields.linkedId,
                  mediaAssetIds: fields.mediaAssetIds,
                  mutualAid: fields.mutualAid,
                ),
              );
        if (!mounted || !current) return;
        dirty = false;
        context.toast('resources.${result.state}');
        if (result.state == 'pending') {
          context.go(
            context.route('community', {'school': widget.school, 'mine': '1'}),
          );
        } else if (p == null) {
          context.pushReplacement(
            context.route('post', {
              'school': widget.school,
              'code': result.shortCode,
            }),
          );
        } else if (context.canPop()) {
          context.pop();
        } else {
          context.go(
            context.route('post', {
              'code': result.shortCode,
              'school': widget.school,
            }),
          );
        }
      });
    } catch (e) {
      if (mounted && statusOf(e) == 409 && p != null) {
        setState(() => conflict = true);
      }
      rethrow;
    } finally {
      if (mounted) setState(() => sending = false);
    }
  }

  Future<void> close() async {
    if (sending ||
        ((dirty || upload != null) &&
            !await confirm(context, 'common.leaveUnsaved')) ||
        !mounted) {
      return;
    }
    if (context.canPop()) {
      context.pop();
    } else {
      context.go(context.route('community', {'school': widget.school}));
    }
  }

  @override
  Widget build(BuildContext c) {
    final campuses = schoolCampuses(c);
    return PopScope(
      canPop: !dirty && upload == null && !sending,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) close();
      },
      child: AbsorbPointer(
        absorbing: sending,
        child: StackList([
          if (widget.meta.moderationMode == CommunityMetaModerationMode.pending)
            Text(c.tr('community.pendingHint')),
          Input(
            c.tr('academic.editor.title'),
            (v) => changed(() => title = v),
            initial: title,
            key: const ValueKey('title'),
          ),
          Input(
            c.tr('community.body'),
            (v) => changed(() => body = v),
            initial: body,
            multiline: true,
            key: const ValueKey('body'),
          ),
          if (p == null) ...[
            Choice(
              c.tr('community.zone'),
              zone,
              {for (final z in _coreChannels.keys) z: c.tr('community.$z')},
              (v) => changed(() {
                zone = v;
                channel = _channels(c, widget.meta, v).keys.first;
                if (!_kinds(c, widget.meta, v).contains(link.kind)) {
                  link = _none;
                }
              }),
            ),
            Choice(
              c.tr('community.channel'),
              channel,
              _channels(c, widget.meta, zone),
              (v) => changed(() => channel = v),
            ),
            if (campuses.isNotEmpty)
              Choice(c.tr('catalog.campus'), campus, {
                '': c.tr('common.notSpecified'),
                for (final item in campuses) item.id: item.name,
              }, (v) => changed(() => campus = v)),
          ],
          if (zone == 'mutual_aid') ...[
            Input(
              c.tr('community.location'),
              (v) => changed(() => location = v),
              initial: location,
            ),
            Input(
              c.tr('community.time'),
              (v) => changed(() => time = v),
              initial: time,
            ),
            Input(
              c.tr('community.contact'),
              (v) => changed(() => contact = v),
              initial: contact,
            ),
          ],
          Input(
            '${c.tr('resources.tags')} · 4',
            (v) => changed(() => tags = v),
            initial: tags,
            multiline: true,
            key: const ValueKey('post-tags'),
          ),
          _LinkedTarget(
            widget.school,
            widget.meta,
            zone,
            link,
            (v) => changed(() => link = v),
          ),
          if (widget.meta.allowAnonymous || anonymous)
            SwitchListTile(
              value: anonymous,
              onChanged: (v) => changed(() => anonymous = v),
              title: Text(c.tr('community.anonymous')),
            ),
          for (final file in files.entries)
            ListTile(
              title: Text(file.value),
              trailing: IconButton(
                tooltip: c.tr('common.remove'),
                onPressed: upload != null
                    ? null
                    : () => changed(() => files.remove(file.key)),
                icon: const ShIcon(ShIconName.x),
              ),
            ),
          if (upload != null) ...[
            LinearProgressIndicator(value: progress),
            TextButton(
              onPressed: upload!.cancel,
              child: Text(c.tr('common.cancel')),
            ),
          ],
          Run(
            '${c.tr('community.image')} · \u2066${files.length} / 9\u2069',
            upload == null && files.length < 9 ? add : null,
          ),
          if (conflict) ...[
            Text(
              c.tr('error.conflict'),
              style: TextStyle(color: c.tokens.danger),
            ),
            Run(c.tr('common.refresh'), () async {
              if (await confirm(c, 'common.leaveUnsaved') && mounted) {
                widget.reload();
              }
            }),
          ] else ...[
            if (invalidFields == null)
              ShDraftStatus(dirty: dirty, busy: sending || upload != null),
            if (invalidFields != null)
              Text(invalidFields!, style: TextStyle(color: c.tokens.danger)),
            Run(
              c.tr('common.submit'),
              upload == null && !sending ? submit : null,
              filled: true,
            ),
          ],
          TextButton(onPressed: close, child: Text(c.tr('common.cancel'))),
        ]),
      ),
    );
  }
}
