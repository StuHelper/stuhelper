import 'dart:async';

import 'package:xml/xml.dart';

import '../../core/ui.dart';

// The server publishes sanitized Markdown. Its only HTML void elements are br and hr.
TextSpan legalBody(String html) {
  final fragment = XmlDocumentFragment.parse(
    html.replaceAll('<br>', '<br/>').replaceAll('<hr>', '<hr/>'),
    entityMapping: const XmlDefaultEntityMapping.html5(),
  );
  if (fragment.innerText.trim().isEmpty) throw const FormatException();

  TextSpan span(XmlNode node, [int? number]) {
    if (node is! XmlElement) return TextSpan(text: node.value);
    final tag = node.name.local;
    final link = node.getAttribute('href');
    final style = switch (tag) {
      'h1' ||
      'h2' ||
      'h3' ||
      'h4' ||
      'h5' ||
      'h6' => const TextStyle(fontWeight: FontWeight.w600, fontSize: 19),
      'strong' || 'b' || 'th' => const TextStyle(fontWeight: FontWeight.bold),
      'i' || 'em' => const TextStyle(fontStyle: FontStyle.italic),
      's' || 'del' => const TextStyle(decoration: TextDecoration.lineThrough),
      'pre' || 'code' => const TextStyle(fontFamily: 'monospace'),
      'a' => const TextStyle(decoration: TextDecoration.underline),
      _ => null,
    };
    var index = 0;
    return TextSpan(
      style: style,
      children: [
        if (tag == 'li') TextSpan(text: number == null ? '• ' : '$number. '),
        for (final child in node.children)
          span(child, tag == 'ol' && child is XmlElement ? ++index : null),
        if (link != null && node.innerText != link) TextSpan(text: ' ($link)'),
        if ((tag == 'th' || tag == 'td') && node.nextElementSibling != null)
          const TextSpan(text: '  │  '),
        if (const {
          'p',
          'br',
          'hr',
          'li',
          'tr',
          'blockquote',
          'pre',
          'h1',
          'h2',
          'h3',
          'h4',
          'h5',
          'h6',
        }.contains(tag))
          const TextSpan(text: '\n'),
      ],
    );
  }

  return TextSpan(children: fragment.children.map(span).toList());
}

class LegalReading extends StatefulWidget {
  const LegalReading({
    this.readOnly = false,
    this.history = false,
    super.key,
    required this.slug,
    this.clock,
  });

  final bool readOnly, history;
  final String slug;
  final DateTime Function()? clock;

  @override
  State<LegalReading> createState() => _LegalReadingState();
}

class _LegalReadingState extends State<LegalReading> {
  final scroll = ScrollController(keepScrollOffset: false);
  late final session = context.session;
  late final locale = session.http.locale;
  late final epoch = session.sessionEpoch;
  late int accountGeneration;
  PublicLegalDocument? document;
  ({String version, String? digest})? pinned;
  List<PublicLegalVersionSummary>? versions;
  TextSpan? body;
  DateTime? deadline;
  final elapsed = Stopwatch()..start();
  int targetMicros = 0;
  Timer? timer;
  String? error, notice;
  bool history = false, started = false, visible = false;
  bool scrolled = false, sending = false, confirmed = false;
  int seconds = 0, generation = 0;

  bool get canRead => !history && pinned == null && !widget.readOnly;
  bool get active =>
      mounted &&
      visible &&
      session.foreground.value &&
      epoch == session.sessionEpoch &&
      locale == session.http.locale;
  bool current(int id) => active && generation == id;
  DateTime get now => widget.clock?.call() ?? DateTime.now();

  @override
  void initState() {
    super.initState();
    accountGeneration = session.accountGeneration;
    scroll.addListener(checkEnd);
    session.sensitive.addListener(invalidate);
    session.foreground.addListener(resume);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final enabled = TickerMode.valuesOf(context).enabled;
    if (enabled == visible) return;
    visible = enabled;
    if (!enabled) {
      reset();
      return;
    }
    if (!started) {
      final query = GoRouter.maybeOf(context) == null
          ? const <String, String>{}
          : GoRouterState.of(context).uri.queryParameters;
      if (query['version'] case final version?) {
        pinned = (version: version, digest: query['digest']);
      }
      history = pinned == null && (widget.history || query['tab'] == 'history');
      started = true;
      unawaited(load(checkStatus: query['tab'] == 'status'));
    } else {
      resume();
    }
  }

  @override
  void dispose() {
    session.sensitive.removeListener(invalidate);
    session.foreground.removeListener(resume);
    timer?.cancel();
    scroll.dispose();
    super.dispose();
  }

  void reset() {
    generation++;
    timer?.cancel();
    document = null;
    body = null;
    versions = null;
    deadline = null;
    scrolled = confirmed = sending = false;
    seconds = 0;
    error = notice = null;
  }

  void invalidate() {
    if (accountGeneration == session.accountGeneration) return;
    accountGeneration = session.accountGeneration;
    setState(() {
      reset();
      error = 'error.forbidden';
    });
  }

  void resume() {
    if (active) {
      unawaited(load(checkStatus: true));
    } else {
      setState(reset);
    }
  }

  void checkEnd() {
    if (active &&
        canRead &&
        !confirmed &&
        !scrolled &&
        document != null &&
        scroll.hasClients &&
        scroll.position.hasContentDimensions &&
        scroll.position.extentAfter <= 0) {
      setState(() => scrolled = true);
    }
  }

  int remaining() {
    final left = widget.clock == null
        ? Duration(microseconds: targetMicros - elapsed.elapsedMicroseconds)
        : deadline!.difference(now);
    return left.isNegative
        ? 0
        : (left.inMicroseconds / Duration.microsecondsPerSecond).ceil();
  }

  bool matches(ReadingStatus status, PublicLegalDocument doc) =>
      status.slug == doc.slug &&
      status.version == doc.version &&
      status.digest == doc.digest;

  Future<bool> sync(
    PublicLegalDocument doc,
    int id, {
    bool checkStatus = false,
    bool retry = false,
  }) async {
    final clock = ResponseClock();
    final status = checkStatus
        ? await session.api.getLegalReadingStatus(
            extra: clock.extra,
            slug: widget.slug,
            locale: locale,
          )
        : await session.api.startLegalReading(
            extra: clock.extra,
            slug: widget.slug,
            body: StartLegalReadingRequest(locale: locale),
          );
    if (!current(id) || !matches(status, doc)) return false;
    timer?.cancel();
    deadline = null;
    confirmed = status.confirmed;
    if (confirmed) return true;
    final available = status.availableAt;
    if (available == null) {
      if (checkStatus) return sync(doc, id);
      throw const FormatException();
    }
    final currentTime = now;
    final remainingMicros = available
        .difference(clock.serverTime ?? currentTime)
        .inMicroseconds
        .clamp(
          retry ? Duration.microsecondsPerSecond : 0,
          (status.minReadSeconds + 1).clamp(1, 86400) *
              Duration.microsecondsPerSecond,
        );
    deadline = currentTime.add(Duration(microseconds: remainingMicros));
    targetMicros = elapsed.elapsedMicroseconds + remainingMicros;
    seconds = remaining();
    if (seconds > 0) {
      timer = Timer.periodic(const Duration(seconds: 1), (tick) {
        if (!current(id)) return tick.cancel();
        setState(() => seconds = remaining());
        if (seconds == 0) tick.cancel();
      });
    }
    return true;
  }

  Future<void> load({bool conflict = false, bool checkStatus = false}) async {
    if (!active) return;
    setState(() {
      reset();
      notice = conflict ? 'error.conflict' : null;
    });
    final id = generation;
    final version = pinned;
    try {
      if (!RegExp(r'^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$').hasMatch(widget.slug)) {
        throw const FormatException();
      }
      if (history) {
        final rows =
            await session.api.listPublicLegalVersions(slug: widget.slug) ??
            const [];
        if (!current(id)) return;
        if (rows.any(
          (v) => !legalVersionPattern.hasMatch(v.version) || v.digest.isEmpty,
        )) {
          throw const FormatException();
        }
        setState(() => versions = rows);
        return;
      }
      if (version != null &&
          (!legalVersionPattern.hasMatch(version.version) ||
              version.digest != null &&
                  !digestPattern.hasMatch(version.digest!))) {
        throw const FormatException();
      }
      final doc = version != null
          ? await session.api.getPublicLegalVersion(
              slug: widget.slug,
              version: version.version,
              locale: locale,
            )
          : await session.api.getPublicLegalDocument(
              slug: widget.slug,
              locale: locale,
            );
      if (!current(id)) return;
      if (doc.slug != widget.slug ||
          doc.digest.isEmpty ||
          !legalVersionPattern.hasMatch(doc.version) ||
          (version != null
              ? doc.version != version.version ||
                    version.digest != null && doc.digest != version.digest
              : doc.status != PublicLegalDocumentStatus.published)) {
        throw const FormatException();
      }
      final content = legalBody(doc.html);
      if (doc.requiresReading &&
          canRead &&
          !await sync(doc, id, checkStatus: checkStatus)) {
        if (!current(id)) return;
        if (!conflict) {
          await load(conflict: true);
          return;
        }
        setState(() => error = 'error.conflict');
        return;
      }
      if (!current(id)) return;
      setState(() {
        document = doc;
        body = content;
      });
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (current(id)) checkEnd();
      });
    } catch (e) {
      if (!current(id)) return;
      if (statusOf(e) == 409 && !conflict && canRead) {
        return load(conflict: true);
      }
      setState(() => error = problemKey(e));
    }
  }

  Future<void> submit() async {
    final doc = document;
    if (!active ||
        !canRead ||
        doc == null ||
        !doc.requiresReading ||
        confirmed ||
        sending ||
        !scrolled ||
        deadline == null ||
        remaining() > 0) {
      return;
    }
    final id = generation;
    setState(() => sending = true);
    try {
      final status = await session.api.confirmLegalReading(
        slug: doc.slug,
        body: ConfirmLegalReadingRequest(
          version: doc.version,
          digest: doc.digest,
          locale: locale,
          scrolledToEnd: scrolled,
        ),
      );
      if (!mounted || !current(id)) return;
      if (!matches(status, doc)) {
        await load(conflict: true);
        return;
      }
      if (!status.confirmed) throw const FormatException();
      confirmed = true;
      context.toast('legal.readingGate.confirmed');
      back();
    } catch (e) {
      if (!current(id)) return;
      if (statusOf(e) == 409) {
        await load(conflict: true);
      } else if (statusOf(e) == 422) {
        deadline = null;
        notice = 'legal.readingGate.description';
        try {
          if (!await sync(doc, id, retry: true) && current(id)) {
            await load(conflict: true);
          }
        } catch (failure) {
          if (!current(id)) return;
          if (statusOf(failure) == 409) {
            await load(conflict: true);
          } else {
            setState(() => error = problemKey(failure));
          }
        }
      } else {
        notice = problemKey(e);
      }
    } finally {
      if (current(id)) setState(() => sending = false);
    }
  }

  void showHistory() {
    history = true;
    pinned = null;
    unawaited(load());
  }

  void showVersion(PublicLegalVersionSummary? value) {
    history = false;
    pinned = value == null
        ? null
        : (version: value.version, digest: value.digest);
    unawaited(load(checkStatus: value == null));
  }

  void back() {
    if (pinned != null) return showHistory();
    if (history) return showVersion(null);
    if (context.canPop()) {
      context.pop();
    } else {
      context.go(
        context.route(
          session.user?.consentRequired == true ? 'consent' : 'campus',
        ),
      );
    }
  }

  Widget list(BuildContext c, List<PublicLegalVersionSummary> rows) => Column(
    children: [
      Text(c.tr('legal.historyTitle'), style: Theme.of(c).textTheme.titleLarge),
      if (rows.isEmpty)
        ShEmptyState(c.tr('legal.noVersions'))
      else
        Expanded(
          child: ListView.builder(
            itemCount: rows.length,
            itemBuilder: (_, i) {
              final v = rows[i];
              return Tile(
                v.version,
                caption: [
                  c.tr('legal.status.${v.status.value}'),
                  if (v.effectiveDate.isNotEmpty)
                    c.tr('legal.effectiveDate', {'date': v.effectiveDate}),
                  if (v.publishedAt case final stamp?) c.date(stamp),
                  v.digest.substring(0, v.digest.length.clamp(0, 16)),
                ].join('\n'),
                onTap: () => showVersion(v),
              );
            },
          ),
        ),
    ],
  );

  Widget article(BuildContext c, PublicLegalDocument doc) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Expanded(
        child: NotificationListener<ScrollMetricsNotification>(
          onNotification: (_) {
            checkEnd();
            return false;
          },
          child: SingleChildScrollView(
            key: ValueKey(generation),
            controller: scroll,
            child: StackList([
              Text(doc.title, style: Theme.of(c).textTheme.headlineSmall),
              Wrap(
                spacing: 12,
                children: [
                  Text(c.tr('legal.status.${doc.status.value}')),
                  Text(c.tr('consent.version', {'version': doc.version})),
                  if (doc.effectiveDate.isNotEmpty)
                    Text(
                      c.tr('legal.effectiveDate', {'date': doc.effectiveDate}),
                    ),
                  if (doc.publishedAt case final stamp?) Text(c.date(stamp)),
                ],
              ),
              if (doc.fallback) Text(c.tr('legal.fallbackNotice')),
              Text.rich(
                body!,
                style: Theme.of(c).textTheme.bodyLarge?.copyWith(height: 1.6),
                textDirection: doc.locale == 'ar-EG'
                    ? TextDirection.rtl
                    : TextDirection.ltr,
              ),
              Text(
                c.tr('legal.digest'),
                style: Theme.of(c).textTheme.labelMedium,
              ),
              Text(doc.digest, textDirection: TextDirection.ltr),
            ]),
          ),
        ),
      ),
      if (notice != null) Text(c.tr(notice!)),
      if (confirmed) Text(c.tr('legal.readingGate.confirmed')),
      if (doc.requiresReading && canRead && !confirmed) ...[
        if (!scrolled) Text(c.tr('legal.readingGate.scrollHint')),
        FilledButton(
          onPressed: sending || !scrolled || seconds > 0 || deadline == null
              ? null
              : submit,
          child: Text(
            seconds > 0
                ? c.tr('legal.readingGate.waitSeconds', {'seconds': seconds})
                : c.tr('legal.readingGate.confirm'),
          ),
        ),
      ] else
        OutlinedButton(onPressed: back, child: Text(c.tr('common.back'))),
    ],
  );

  @override
  Widget build(BuildContext c) {
    if (!active) return const SizedBox.shrink();
    final doc = document;
    final rows = versions;
    return PopScope(
      canPop: !history && pinned == null,
      onPopInvokedWithResult: (popped, _) {
        if (!popped && (history || pinned != null)) back();
      },
      child: Padding(
        padding: const EdgeInsets.all(ShSharedTokens.spacePage),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Wrap(
              spacing: 8,
              children: [
                if (history || pinned != null)
                  TextButton(
                    onPressed: () => showVersion(null),
                    child: Text(c.tr('legal.backToCurrent')),
                  ),
                if (!history)
                  TextButton(
                    onPressed: sending ? null : showHistory,
                    child: Text(c.tr('legal.viewVersions')),
                  ),
                if (canRead && doc?.requiresReading == true)
                  TextButton(
                    onPressed: sending ? null : () => load(checkStatus: true),
                    child: Text(c.tr('common.refresh')),
                  ),
              ],
            ),
            Expanded(
              child: error != null
                  ? Center(
                      child: StackList([
                        Text(c.tr(error!)),
                        TextButton(
                          onPressed: load,
                          child: Text(c.tr('common.retry')),
                        ),
                      ]),
                    )
                  : rows != null
                  ? list(c, rows)
                  : doc != null
                  ? article(c, doc)
                  : const Center(child: CircularProgressIndicator()),
            ),
          ],
        ),
      ),
    );
  }
}
