import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:material_ui/material_ui.dart';

import 'tokens.gen.dart' show buildTheme;

export 'icons.gen.dart';
export 'tokens.gen.dart'
    show ShSharedTokens, ShLightTokens, ShDarkTokens, ShTokens, ShTokensContext;

final lightTheme = buildTheme(Brightness.light);
final darkTheme = buildTheme(Brightness.dark);

enum ShTile { blue, purple, orange, green, cyan, pink, indigo, red }

// CSS defines an angle in physical pixels. Fractional Flutter alignments
// alone would rotate the gradient when a card changes aspect ratio.
class _AngledGradient extends LinearGradient {
  const _AngledGradient(this.degrees, {required super.colors, super.stops});
  final double degrees;

  @override
  ui.Shader createShader(Rect rect, {TextDirection? textDirection}) {
    final radians = degrees * math.pi / 180;
    final direction = Offset(math.sin(radians), -math.cos(radians));
    final length =
        rect.width * direction.dx.abs() + rect.height * direction.dy.abs();
    final half = direction * (length / 2);
    return ui.Gradient.linear(
      rect.center - half,
      rect.center + half,
      colors,
      stops,
    );
  }
}

abstract final class ShGradients {
  static int hash(String value) =>
      value.runes.fold<int>(0, (h, r) => (h * 31 + r) & 0x7fffffff);

  static const LinearGradient banner = _AngledGradient(
    155,
    colors: [Color(0xff1b2448), Color(0xff243678), Color(0xff1d2238)],
    stops: [0, .52, 1],
  );
  static const LinearGradient hero = _AngledGradient(
    155,
    colors: [Color(0xff1b2448), Color(0xff243678), Color(0xff2d5bff)],
    stops: [0, .55, 1],
  );
  static LinearGradient _diagonal(int start, int end) =>
      _AngledGradient(145, colors: [Color(start), Color(end)]);
  static final profile = _diagonal(0xff5e9cff, 0xff2d5bff);
  static final tiles = {
    ShTile.blue: _diagonal(0xff4772ff, 0xff2d5bff),
    ShTile.purple: _diagonal(0xffc266ed, 0xffaf52de),
    ShTile.orange: _diagonal(0xffffac2e, 0xffff9500),
    ShTile.green: _diagonal(0xff46d668, 0xff28b84c),
    ShTile.cyan: _diagonal(0xff47bef2, 0xff259be0),
    ShTile.pink: _diagonal(0xffff4f73, 0xffff2d55),
    ShTile.indigo: _diagonal(0xff706ef0, 0xff5856d6),
    ShTile.red: _diagonal(0xffff4760, 0xffff2442),
  };
  static final _pdf = _diagonal(0xffff5e3a, 0xffff3b30);
  static final _slides = _diagonal(0xffff9f0a, 0xffff6a00);
  static final _archive = _diagonal(0xff5856d6, 0xff2d5bff);
  static final _document = _diagonal(0xff32ade6, 0xff2d5bff);
  static final _other = _diagonal(0xff34c759, 0xff0d9467);
  static LinearGradient file(String ext) => switch (ext) {
    'pdf' => _pdf,
    'ppt' || 'pptx' => _slides,
    'zip' || 'rar' || '7z' || 'tar' || 'gz' => _archive,
    'doc' || 'docx' || 'md' || 'txt' => _document,
    _ => _other,
  };
  static final _portraits = [
    for (final (a, b) in const [
      (0xff2d5bff, 0xff5b8cff),
      (0xff4f46e5, 0xff818cf8),
      (0xff0d9488, 0xff2dd4bf),
      (0xffea580c, 0xfffb923c),
      (0xffdb2777, 0xfff472b6),
      (0xff2563eb, 0xff38bdf8),
    ])
      LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [Color(a), Color(b)],
      ),
  ];
  static LinearGradient avatar(String seed) =>
      _portraits[hash(seed) % _portraits.length];
  static final _covers = [
    const _AngledGradient(
      145,
      colors: [Color(0xff2d5bff), Color(0xff5856d6), Color(0xff7a4de8)],
      stops: [0, .6, 1],
    ),
    const _AngledGradient(
      150,
      colors: [Color(0xffff9500), Color(0xffff5e3a), Color(0xffff2d55)],
      stops: [0, .58, 1],
    ),
    _diagonal(0xff0d9467, 0xff34c759),
    const _AngledGradient(155, colors: [Color(0xffaf52de), Color(0xff5856d6)]),
    _document,
    _diagonal(0xffff2d55, 0xffff6a00),
  ];
  static LinearGradient cover(String channel) =>
      _covers[switch (channel) {
        'course' => 0,
        'campus' => 1,
        'resource' => 2,
        'market' => 3,
        'team' => 4,
        'review' || 'errand' => 5,
        _ => hash(channel) % 6,
      }];
  static double coverHeight(String id) =>
      const [168.0, 132.0, 106.0][hash(id) % 3];
}
