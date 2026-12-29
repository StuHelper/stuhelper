import 'dart:math' as math;

import 'package:flutter/foundation.dart' show listEquals;

import '../../core/ui.dart';
import 'rating_display.dart';

typedef RadarSeries = ({String label, Map<String, num> values});

/// The adjacent bars or table provide the same information to screen readers.
/// Keep axis order fixed, and lay out the labels with the ambient text direction.
class RatingRadar extends StatelessWidget {
  const RatingRadar(this.series, {super.key});
  final List<RadarSeries> series;

  @override
  Widget build(BuildContext c) {
    if (series.isEmpty) return const SizedBox.shrink();
    final colors = c.dark
        ? const [
            ShDarkTokens.accent,
            ShDarkTokens.success,
            ShDarkTokens.warning,
            ShDarkTokens.cPurple,
          ]
        : const [
            ShLightTokens.accent,
            ShLightTokens.success,
            ShLightTokens.warning,
            ShLightTokens.cPurple,
          ];
    Widget axis(int i) => Text(
      c.tr('academic.dimensions.${ratingDimensions[i]}'),
      textAlign: TextAlign.center,
      style: TextStyle(color: c.secondary, fontSize: ShSharedTokens.textSm),
    );
    return ExcludeSemantics(
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 400),
          child: Column(
            children: [
              axis(0),
              Row(
                textDirection: TextDirection.ltr,
                children: [
                  Expanded(flex: 2, child: axis(4)),
                  Expanded(
                    flex: 5,
                    child: AspectRatio(
                      aspectRatio: 1.1,
                      child: CustomPaint(
                        painter: _RadarPainter(
                          series,
                          colors,
                          c.dark
                              ? ShDarkTokens.separator
                              : ShLightTokens.separator,
                        ),
                      ),
                    ),
                  ),
                  Expanded(flex: 2, child: axis(1)),
                ],
              ),
              Row(
                textDirection: TextDirection.ltr,
                children: [
                  Expanded(child: axis(3)),
                  Expanded(child: axis(2)),
                ],
              ),
              if (series.first.label.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: ShSharedTokens.spaceItem),
                  child: Wrap(
                    alignment: WrapAlignment.center,
                    spacing: ShSharedTokens.spaceSection,
                    children: [
                      for (final (index, entry) in series.indexed)
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 10,
                              height: 10,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                color: colors[index % colors.length],
                              ),
                            ),
                            const SizedBox(width: 4),
                            Flexible(child: Text(entry.label)),
                          ],
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _RadarPainter extends CustomPainter {
  _RadarPainter(List<RadarSeries> series, this.colors, this.grid)
    : scores = [
        for (final row in series)
          for (final axis in ratingDimensions) _score(row.values[axis]),
      ];

  static num _score(num? value) =>
      value != null && value.isFinite ? value.clamp(0.0, 5.0) : 0.0;

  final List<num> scores;
  final List<Color> colors;
  final Color grid;

  @override
  void paint(Canvas canvas, Size size) {
    final radius = math.max(0.0, size.width / 2 - 3);
    final center = Offset(size.width / 2, radius + 3);
    Offset point(int i, num score) {
      final angle = math.pi * (i * 2 / 5 - 0.5);
      return center +
          Offset(math.cos(angle), math.sin(angle)) * (radius * score / 5);
    }

    Path polygon(num Function(int) score) =>
        Path()
          ..addPolygon([for (var i = 0; i < 5; i++) point(i, score(i))], true);

    final stroke = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1
      ..color = grid;
    for (var i = 0; i < 5; i++) {
      canvas.drawPath(polygon((_) => i + 1), stroke);
      canvas.drawPath(Path()..addPolygon([center, point(i, 5)], false), stroke);
    }
    final axes = ratingDimensions.length;
    for (var index = 0; index < scores.length ~/ axes; index++) {
      final path = polygon((i) => scores[index * axes + i]);
      final color = colors[index % colors.length];
      canvas.drawPath(path, Paint()..color = color.withValues(alpha: 0.15));
      canvas.drawPath(
        path,
        stroke
          ..color = color
          ..strokeWidth = 2,
      );
    }
  }

  @override
  bool shouldRepaint(_RadarPainter old) =>
      old.grid != grid ||
      !listEquals(old.colors, colors) ||
      !listEquals(old.scores, scores);
}
