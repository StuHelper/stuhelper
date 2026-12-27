import '../../core/ui.dart';

Widget portal(BuildContext c) => const _Portal();

// Match Web's app/products.ts. A route, remote response or extension can
// select neither a different origin nor a path on the external service.
const _hosts = {'api': 'newapi.stuhelper.com', 'store': 'store.stuhelper.org'};
const _points = {
  'campus': ['reviews', 'resources', 'compare', 'schedule'],
  'api': ['protocols', 'tokens', 'usage', 'models', 'playground', 'wallet'],
  'store': ['gpt', 'codex', 'check', 'upgrade', 'progress', 'receipts'],
  'platform': ['identity', 'apps', 'scopes', 'consent'],
};

class _Portal extends StatefulWidget {
  const _Portal();
  @override
  State<_Portal> createState() => _PortalState();
}

class _PortalState extends State<_Portal> {
  String product = 'campus';

  @override
  Widget build(BuildContext c) {
    final host = _hosts[product];
    final name = switch (product) {
      'api' => 'StuHelper API',
      'store' => 'StuHelper Store',
      'platform' => c.tr('portal.platform.title'),
      _ => c.tr('portal.campus.name'),
    };
    return StackList([
      ShPillBar(
        {
          'campus': c.tr('nav.campus'),
          'api': 'API',
          'store': 'Store',
          'platform': c.tr('nav.platform'),
        },
        product,
        (key) => setState(() => product = key),
      ),
      ShCard(
        StackList([
          Text(name, style: Theme.of(c).textTheme.headlineSmall),
          Text(
            c.tr('portal.$product.tag'),
            style: TextStyle(color: c.accent, fontWeight: FontWeight.w700),
          ),
          Text(c.tr('portal.$product.lead')),
          if (host != null)
            Run(
              c.tr('portal.visit', {'host': host}),
              () => c.session.browser.open(Uri.https(host, '')),
              key: ValueKey(host),
              filled: true,
            )
          else if (product == 'campus')
            FilledButton(
              onPressed: () => c.visit('campus'),
              child: Text(c.tr('portal.campus.action')),
            )
          else if (c.enabled('developerApps'))
            FilledButton(
              onPressed: () => c.visit('developerApps'),
              child: Text(c.tr('portal.platform.action')),
            ),
        ]),
      ),
      for (final point in _points[product]!)
        Tile(
          c.tr('portal.$product.points.$point.title'),
          caption: c.tr('portal.$product.points.$point.text'),
        ),
    ]);
  }
}
