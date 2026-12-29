part of 'wiki.dart';

void _insert(TextEditingController control, String prefix, String suffix) {
  final text = control.text;
  final selection = control.selection;
  final start = selection.isValid ? selection.start : text.length;
  final end = selection.isValid ? selection.end : text.length;
  if (start > end || end > text.length) return;
  final replacement = prefix + text.substring(start, end) + suffix;
  control.value = TextEditingValue(
    text: text.replaceRange(start, end, replacement),
    selection: TextSelection(
      baseOffset: start + prefix.length,
      extentOffset: end + prefix.length,
    ),
  );
}

class _Markdown extends StatefulWidget {
  const _Markdown({
    super.key,
    required this.school,
    required this.control,
    required this.locked,
    required this.addImage,
    required this.changed,
  });
  final String school;
  final TextEditingController control;
  final bool locked;
  final VoidCallback addImage, changed;
  @override
  State<_Markdown> createState() => _MarkdownState();
}

class _MarkdownState extends State<_Markdown> {
  final focus = FocusNode();
  final tools = const [
    (
      'wiki.heading',
      Text('H', style: TextStyle(fontWeight: FontWeight.w500)),
      '## ',
      '',
    ),
    (
      'wiki.bold',
      Text('B', style: TextStyle(fontWeight: FontWeight.bold)),
      '**',
      '**',
    ),
    (
      'wiki.italic',
      Text('I', style: TextStyle(fontStyle: FontStyle.italic)),
      '*',
      '*',
    ),
    ('wiki.inline', ShIcon(ShIconName.codeXml), '`', '`'),
    (
      'wiki.block',
      Text('>_', style: TextStyle(fontFamily: 'monospace')),
      '\n```\n',
      '\n```\n',
    ),
    (
      'wiki.table',
      ShIcon(ShIconName.fileSpreadsheet),
      '\n| A | B |\n| --- | --- |\n|   |   |\n',
      '',
    ),
    ('wiki.link', ShIcon(ShIconName.link2), '[', '](https://)'),
    ('wiki.complete', ShIcon(ShIconName.fileText), '[[', ''),
  ];
  late final session = context.session;
  final pattern = RegExp(r'\[\[[^\[\]\n]{0,150}$');
  Timer? debounce;
  PreviewCancellation? pending;
  List<(String, String)> choices = const [];
  TextRange? range;

  @override
  void didUpdateWidget(_Markdown oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.locked && !oldWidget.locked) {
      debounce?.cancel();
      pending?.cancel();
      choices = const [];
      range = null;
    }
  }

  @override
  void dispose() {
    debounce?.cancel();
    pending?.cancel();
    focus.dispose();
    super.dispose();
  }

  void change() {
    widget.changed();
    debounce?.cancel();
    pending?.cancel();
    setState(() {
      choices = const [];
      range = null;
    });
    final text = widget.control.value;
    if (!text.selection.isValid || !text.selection.isCollapsed) return;
    final end = text.selection.start, start = (end - 152).clamp(0, end);
    final match = pattern.firstMatch(text.text.substring(start, end));
    if (match == null) return;
    final query = match.group(0)!.substring(2).trim();
    final op = pending = PreviewCancellation();
    final scope = session.captureRead(widget.school, 'wiki-complete', end);
    debounce = Timer(const Duration(milliseconds: 250), () async {
      if (!mounted || !session.accepts(scope) || !op.active) return;
      try {
        final api = session.api;
        final items = query.isEmpty
            ? (await api.listSchoolWikiRecent(
                school: widget.school,
                limit: 12,
                cancelToken: op.cancelToken,
              )).items.map((p) => (p.title, p.shortCode))
            : (await api.searchSchoolWiki(
                school: widget.school,
                q: query,
                limit: 12,
                cancelToken: op.cancelToken,
              )).items.map((p) => (p.title, p.shortCode));
        if (!mounted ||
            !op.active ||
            !session.accepts(scope) ||
            widget.control.text != text.text) {
          return;
        }
        setState(() {
          choices = items
              .where((row) => wikiCode.hasMatch(row.$2))
              .take(12)
              .toList();
          range = TextRange(start: match.start + start, end: end);
        });
      } catch (_) {
        // Completion is optional. A denied response clears the editor scope.
      }
    });
  }

  void complete(String title, String code) {
    if (widget.locked || range == null) return;
    final value = widget.control.value;
    final escaped = title.replaceAllMapped(
      RegExp(r'[\\\[\]]'),
      (m) => '\\${m[0]}',
    );
    final link = '[$escaped](wiki://$code)';
    widget.control.value = TextEditingValue(
      text: value.text.replaceRange(range!.start, range!.end, link),
      selection: TextSelection.collapsed(offset: range!.start + link.length),
    );
    change();
    focus.requestFocus();
  }

  @override
  Widget build(BuildContext context) {
    final c = context;
    return StackList([
      Wrap(
        children: [
          for (final (key, icon, start, end) in tools)
            IconButton(
              icon: icon,
              tooltip: c.tr(key),
              onPressed: widget.locked
                  ? null
                  : () {
                      _insert(widget.control, start, end);
                      change();
                      focus.requestFocus();
                    },
            ),
          IconButton(
            icon: const ShIcon(ShIconName.image),
            tooltip: c.tr('wiki.image'),
            onPressed: widget.locked ? null : widget.addImage,
          ),
        ],
      ),
      Text(c.tr('wiki.imageLimit'), style: Theme.of(c).textTheme.bodySmall),
      TextField(
        key: const ValueKey('wiki.markdown'),
        controller: widget.control,
        focusNode: focus,
        readOnly: widget.locked,
        minLines: 7,
        maxLines: 16,
        keyboardType: TextInputType.multiline,
        enableSuggestions: false,
        autocorrect: false,
        style: const TextStyle(fontFamily: 'monospace'),
        decoration: const InputDecoration(
          floatingLabelBehavior: FloatingLabelBehavior.auto,
          labelText: 'Markdown',
          border: OutlineInputBorder(),
        ),
        onChanged: (_) => change(),
      ),
      if (choices.isNotEmpty && !widget.locked)
        ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: choices.length < 3 ? choices.length * 88.0 : 240,
          ),
          child: ListView.builder(
            primary: false,
            itemCount: choices.length,
            itemBuilder: (_, i) => ListTile(
              title: Text(choices[i].$1),
              subtitle: Text(choices[i].$2),
              onTap: () => complete(choices[i].$1, choices[i].$2),
            ),
          ),
        ),
      Text(c.tr('wiki.complete'), style: Theme.of(c).textTheme.bodySmall),
    ]);
  }
}

class _Preview extends StatefulWidget {
  const _Preview(
    this.school,
    this.code,
    this.markdown,
    this.base,
    this.draft,
    this.uploads, {
    required this.leaveMessage,
    super.key,
  });
  final String school, code, markdown, base;
  final String? draft;
  final String? leaveMessage;
  final Map<String, Uint8List> uploads;
  @override
  State<_Preview> createState() => _PreviewState();
}

class _PreviewState extends State<_Preview> {
  late final session = context.session;
  late final scope = session.captureRead(
    widget.school,
    widget.code,
    widget.draft ?? widget.base,
  );
  final request = PreviewCancellation();
  Timer? timer;
  bool ready = false;

  @override
  void initState() {
    super.initState();
    timer = Timer(const Duration(milliseconds: 450), () {
      if (mounted && session.accepts(scope)) setState(() => ready = true);
    });
  }

  @override
  void dispose() {
    timer?.cancel();
    request.cancel();
    super.dispose();
  }

  Future<WikiContent> load() async {
    final preview = await session.api.previewSchoolWikiMarkdown(
      extra: NoStoreReceipt().extra,
      school: widget.school,
      cancelToken: request.cancelToken,
      body: PreviewInputBody(
        markdown: widget.markdown,
        shortCode: widget.code.isEmpty ? null : widget.code,
      ),
    );
    final index = await session.scopedRead(
      scope,
      () => indexWiki(wikiMetadata(preview.nodes)),
      () => mounted && request.active,
    );
    return WikiContent(
      index: index,
      nodes: preview.nodes,
      toc: preview.toc,
      resolvedLinks: preview.resolvedLinks,
      images: WikiImages.preview(
        widget.school,
        widget.code,
        widget.base,
        widget.draft,
        preview.images,
        widget.uploads,
        scope,
      ),
    );
  }

  @override
  Widget build(BuildContext context) => ready
      ? Load.sliver(
          load,
          (document, _) =>
              WikiViewport(document, leaveMessage: widget.leaveMessage),
        )
      : box(const SizedBox.shrink());
}
