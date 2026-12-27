import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'transport.dart';

// 1x1 transparent PNG
final _tinyPng = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=',
);

void main() {
  test('resolveBoundedDecodeDimension caps decode resolution', () {
    expect(
      resolveBoundedDecodeDimension(
        logicalExtent: 400,
        devicePixelRatio: 3.0,
        maxLongEdgePx: shMainstreamThumbnailLongEdgePx,
      ),
      shMainstreamThumbnailLongEdgePx,
    );
    expect(
      resolveBoundedDecodeDimension(
        logicalExtent: 100,
        devicePixelRatio: 2.0,
        maxLongEdgePx: shMainstreamInlineLongEdgePx,
      ),
      200,
    );
  });

  test(
    'configureStuHelperImageCache enforces mainstream and low-memory caps',
    () {
      TestWidgetsFlutterBinding.ensureInitialized();
      configureStuHelperImageCache(lowMemory: false);
      expect(
        PaintingBinding.instance.imageCache.maximumSize,
        shDefaultImageCacheMaxCount,
      );
      expect(
        PaintingBinding.instance.imageCache.maximumSizeBytes,
        shDefaultImageCacheMaxBytes,
      );

      configureStuHelperImageCache(lowMemory: true);
      expect(
        PaintingBinding.instance.imageCache.maximumSize,
        shLowMemoryImageCacheMaxCount,
      );
      expect(
        PaintingBinding.instance.imageCache.maximumSizeBytes,
        shLowMemoryImageCacheMaxBytes,
      );
    },
  );

  testWidgets('ShScopedImage Tier 0 (memoryOnly) bypasses shared ImageCache', (
    tester,
  ) async {
    PaintingBinding.instance.imageCache.clear();
    expect(PaintingBinding.instance.imageCache.currentSize, 0);

    await tester.pumpWidget(
      MaterialApp(
        home: ShScopedImage(
          bytes: _tinyPng,
          purpose: DeliveryPurpose.memoryOnly,
          width: 64,
          height: 64,
          maxLongEdge: shMainstreamThumbnailLongEdgePx,
          semanticLabel: 'tier0-test',
        ),
      ),
    );
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 50)),
    );
    await tester.pump();

    expect(find.byType(RawImage), findsOneWidget);
    expect(PaintingBinding.instance.imageCache.currentSize, 0);

    await tester.pumpWidget(const SizedBox.shrink());
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
  });

  testWidgets('evicts the outer ResizeImage key when a cacheable view exits', (
    tester,
  ) async {
    final cache = PaintingBinding.instance.imageCache;
    await tester.pumpWidget(
      MaterialApp(
        home: ShScopedImage(
          bytes: _tinyPng,
          purpose: DeliveryPurpose.publicCacheable,
          maxLongEdge: 64,
        ),
      ),
    );
    final provider = tester.widget<Image>(find.byType(Image)).image;
    expect(provider, isA<ResizeImage>());
    final key = await provider.obtainKey(ImageConfiguration.empty);
    expect(cache.containsKey(key), isTrue);
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pump();
    expect(cache.containsKey(key), isFalse);
  });

  testWidgets(
    'memory pressure invalidates pending direct decodes without logout',
    (tester) async {
      final session = controller(
        Transport((_) => throw StateError('unexpected request')),
      );
      final epoch = session.sessionEpoch;
      final generation = session.sensitive.value;
      await tester.pumpWidget(
        MaterialApp(
          home: AppScope(
            session: session,
            child: ShScopedImage(bytes: _tinyPng),
          ),
        ),
      );
      session.didHaveMemoryPressure();
      await tester.pump();
      expect(session.sessionEpoch, epoch);
      expect(session.sensitive.value, generation + 1);
      expect(find.byType(RawImage), findsNothing);
      expect(PaintingBinding.instance.imageCache.currentSize, 0);
    },
  );
}
