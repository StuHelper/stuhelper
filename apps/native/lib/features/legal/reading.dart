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
      'h6' => const TextStyle(fontWeight: FontWeight.bold, fontSize: 19),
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
        if (tag == 'th' || tag == 'td') const TextSpan(text: '  '),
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
  final bool readOnly;
  const LegalReading({
    this.readOnly = false,
    super.key,
    required this.slug,
    this.clock,
  });

  final String slug;
  final DateTime Function()? clock;

  @override
  State<LegalReading> createState() => _LegalReadingState();
}

class _LegalReadingState extends State<LegalReading> {
  final scroll = ScrollController(keepScrollOffset: false);
  late final session = context.session;
  late final locale = session.http.locale;
  PublicLegalDocument? document;
  TextSpan? body;
  DateTime? deadline;
  Timer? timer;
  String? error, notice;
  bool scrolled = false, sending = false;
  int seconds = 0;

  DateTime get now => widget.clock?.call() ?? DateTime.now();

  @override
  void initState() {
    super.initState();
    scroll.addListener(checkEnd);
    unawaited(load());
  }

  @override
  void dispose() {
    timer?.cancel();
    scroll.dispose();
    super.dispose();
  }

  void checkEnd() {
    if (mounted &&
        !scrolled &&
        document != null &&
        scroll.hasClients &&
        scroll.position.hasContentDimensions &&
        scroll.position.extentAfter <= 0) {
      setState(() => scrolled = true);
    }
  }

  int remaining() {
    final left = deadline!.difference(now);
    return left.isNegative
        ? 0
        : (left.inMicroseconds / Duration.microsecondsPerSecond).ceil();
  }

  Future<bool> start(PublicLegalDocument doc, {bool retry = false}) async {
    final status = await session.api.startLegalReading(
      slug: widget.slug,
      body: StartLegalReadingRequest(locale: locale),
    );
    if (!mounted) return false;
    if (status.slug != doc.slug ||
        status.version != doc.version ||
        status.digest != doc.digest) {
      return false;
    }
    final available = status.availableAt;
    if (available == null) throw const FormatException();
    final nextTry = now.add(const Duration(seconds: 1));
    deadline = retry && available.isBefore(nextTry) ? nextTry : available;
    seconds = remaining();
    if (seconds > 0) {
      timer = Timer.periodic(const Duration(seconds: 1), (tick) {
        setState(() => seconds = remaining());
        if (seconds == 0) tick.cancel();
      });
    }
    return true;
  }

  Future<void> load({bool conflict = false}) async {
    timer?.cancel();
    if (scroll.hasClients) scroll.jumpTo(0);
    setState(() {
      error = null;
      notice = conflict ? 'error.conflict' : null;
      document = null;
      deadline = null;
      scrolled = false;
    });
    try {
      if (!RegExp(r'^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$').hasMatch(widget.slug)) {
        throw const FormatException();
      }
      final doc = await session.api.getPublicLegalDocument(
        slug: widget.slug,
        locale: locale,
      );
      if (!mounted) return;
      if (doc.slug != widget.slug ||
          doc.status != PublicLegalDocumentStatus.published) {
        throw const FormatException();
      }
      final content = legalBody(doc.html);
      if (doc.requiresReading && !widget.readOnly && !await start(doc)) {
        if (!mounted) return;
        if (!conflict) {
          await load(conflict: true);
          return;
        }
        setState(() => error = 'error.conflict');
        return;
      }
      if (!mounted) return;
      setState(() {
        document = doc;
        body = content;
      });
      WidgetsBinding.instance.addPostFrameCallback((_) => checkEnd());
    } catch (e) {
      if (!mounted) return;
      if (statusOf(e) == 409 && !conflict) return load(conflict: true);
      setState(() => error = problemKey(e));
    }
  }

  Future<void> submit() async {
    final doc = document;
    if (doc == null ||
        sending ||
        !scrolled ||
        deadline == null ||
        remaining() > 0) {
      return;
    }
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
      if (!mounted) return;
      if (!status.confirmed) throw const FormatException();
      context.toast('legal.readingGate.confirmed');
      back();
    } catch (e) {
      if (!mounted) return;
      if (statusOf(e) == 409) {
        await load(conflict: true);
      } else if (statusOf(e) == 422) {
        // Resync the same attempt. A version change during the resync needs a fresh document.
        deadline = null;
        notice = 'legal.readingGate.description';
        try {
          if (!await start(doc, retry: true) && mounted) {
            await load(conflict: true);
          }
        } catch (failure) {
          if (!mounted) return;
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
      if (mounted) setState(() => sending = false);
    }
  }

  void back() {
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

  @override
  Widget build(BuildContext context) {
    if (error != null) {
      return Center(
        child: StackList([
          Text(context.tr(error!)),
          TextButton(onPressed: load, child: Text(context.tr('common.retry'))),
        ]),
      );
    }
    final doc = document;
    if (doc == null) return const Center(child: CircularProgressIndicator());
    return Padding(
      padding: const EdgeInsets.all(ShSharedTokens.spacePage),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(
            child: NotificationListener<ScrollMetricsNotification>(
              onNotification: (_) {
                checkEnd();
                return false;
              },
              child: SingleChildScrollView(
                controller: scroll,
                child: StackList([
                  Text(
                    doc.title,
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  Text(context.tr('consent.version', {'version': doc.version})),
                  Text(
                    context.tr('legal.effectiveDate', {
                      'date': doc.effectiveDate,
                    }),
                  ),
                  if (doc.fallback) Text(context.tr('legal.fallbackNotice')),
                  Text.rich(
                    body!,
                    style: Theme.of(context).textTheme.bodyLarge
                        ?.copyWith(height: 1.6),
                    textDirection: doc.locale == 'ar-EG'
                        ? TextDirection.rtl
                        : TextDirection.ltr,
                  ),
                ]),
              ),
            ),
          ),
          if (notice != null) Text(context.tr(notice!)),
          if (doc.requiresReading && !widget.readOnly) ...[
            if (!scrolled) Text(context.tr('legal.readingGate.scrollHint')),
            FilledButton(
              onPressed: sending || !scrolled || seconds > 0 || deadline == null
                  ? null
                  : submit,
              child: Text(
                seconds > 0
                    ? context.tr('legal.readingGate.waitSeconds', {
                        'seconds': seconds,
                      })
                    : context.tr('legal.readingGate.confirm'),
              ),
            ),
          ] else
            OutlinedButton(
              onPressed: back,
              child: Text(context.tr('common.back')),
            ),
        ],
      ),
    );
  }
}
