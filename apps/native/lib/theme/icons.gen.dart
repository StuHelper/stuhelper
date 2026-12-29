// Generated from lucide-vue-next. Do not edit.
/*
ISC License

Copyright (c) for portions of Lucide are held by Cole Bemis 2013-2026 as part of Feather (MIT). All other copyright (c) for Lucide are held by Lucide Contributors 2026.

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

---

The MIT License (MIT) (for portions derived from Feather)

Copyright (c) 2013-2026 Cole Bemis

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
*/
import 'package:material_ui/material_ui.dart';

enum ShIconName {
  house,
  bookOpen,
  messagesSquare,
  userRound,
  plus(2.5),
  search(1.8),
  bell,
  chevronDown(1.9),
  chevronRight(1.8),
  chevronLeft(1.85),
  slidersHorizontal(1.8),
  graduationCap,
  sparkles,
  arrowLeftRight,
  layoutGrid,
  usersRound,
  mapPin,
  calendarDays,
  history(1.8),
  clock,
  shieldCheck(1.85),
  shield,
  wallet(1.85),
  idCard(1.85),
  badgeCheck(1.8),
  heart,
  messageCircle,
  bookmark,
  thumbsUp,
  thumbsDown,
  star,
  flame,
  feather(1.8),
  penLine(1.8),
  squarePen,
  cloudUpload(1.8),
  download,
  fileText,
  fileSpreadsheet,
  archive,
  folderOpen,
  settings,
  user,
  lock,
  eye,
  eyeOff,
  globe(1.8),
  languages,
  moon,
  sun,
  smartphone,
  link2(1.8),
  refreshCw,
  qrCode,
  image,
  circleQuestionMark,
  codeXml,
  keyRound,
  userX,
  logOut(1.85),
  x(1.85),
  check(2),
  ellipsis,
  inbox(1.65),
  circleAlert,
  clipboardCheck,
  menu(1.9);

  const ShIconName([this.strokeWidth = 1.75]);
  final double strokeWidth;
}

class ShIcon extends StatelessWidget {
  const ShIcon(this.name, {super.key, this.size = 20, this.color, this.filled = false, double? strokeWidth}) : _stroke = strokeWidth;
  final ShIconName name;
  final double size;
  final double? _stroke;
  double get strokeWidth => _stroke ?? name.strokeWidth;
  final Color? color;
  final bool filled;

  @override
  Widget build(BuildContext context) {
    final rtl = Directionality.of(context) == TextDirection.rtl;
    final glyph = rtl ? switch (name) {
      ShIconName.chevronLeft => ShIconName.chevronRight,
      ShIconName.chevronRight => ShIconName.chevronLeft,
      _ => name,
    } : name;
    return SizedBox.square(dimension: size, child: CustomPaint(
      painter: _IconPainter(glyph, color ?? IconTheme.of(context).color ??
          Theme.of(context).colorScheme.onSurface, filled, strokeWidth, rtl),
    ));
  }
}

class _IconPainter extends CustomPainter {
  const _IconPainter(this.name, this.color, this.filled, this.width, this.rtl);
  final ShIconName name;
  final Color color;
  final bool filled;
  final double width;
  final bool rtl;
  static final _paths = <(ShIconName,bool),Path>{};

  @override
  void paint(Canvas canvas, Size size) {
    final path = _paths.putIfAbsent((name,filled), () => _path(name,filled));
    final paint = Paint()..color = color..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round..strokeWidth = width..isAntiAlias = true;
    canvas.save();
    canvas.scale(size.width / 24, size.height / 24);
    if (rtl && name == ShIconName.logOut) {
      canvas.translate(24, 0);
      canvas.scale(-1, 1);
    }
    if (filled) canvas.drawPath(path, paint);
    if (!filled || !const {ShIconName.userRound, ShIconName.house, ShIconName.bookOpen, ShIconName.messagesSquare}.contains(name)) {
      canvas.drawPath(path, paint..style = PaintingStyle.stroke);
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_IconPainter old) =>
      name != old.name || color != old.color || filled != old.filled || width != old.width || rtl != old.rtl;
}

Path _path(ShIconName name, bool filled) {
  if (filled) {
    final solid = switch (name) {
  ShIconName.userRound => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,8), width: 10, height: 10))
    ..moveTo(4,21)
    ..arcToPoint(const Offset(20,21), radius: const Radius.elliptical(8,8), rotation: 0, largeArc: false, clockwise: true)
    ..close(),
  ShIconName.house => Path()
    ..moveTo(3,10)
    ..arcToPoint(const Offset(3.709,8.472), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(10.709,2.472)
    ..arcToPoint(const Offset(13.291,2.472), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20.291,8.472)
    ..arcToPoint(const Offset(21,10), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(21,19)
    ..arcToPoint(const Offset(19,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(5,21)
    ..arcToPoint(const Offset(3,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(9,21)
    ..lineTo(9,13)
    ..arcToPoint(const Offset(10,12), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14,12)
    ..arcToPoint(const Offset(15,13), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(15,21)
    ..close(),
  ShIconName.bookOpen => Path()
    ..moveTo(11.2,21)
    ..quadraticBezierTo(10,18,7,18)
    ..lineTo(2,18)
    ..lineTo(2,3)
    ..lineTo(7,3)
    ..quadraticBezierTo(11.2,3,11.2,7)
    ..close()
    ..moveTo(12.8,21)
    ..quadraticBezierTo(14,18,17,18)
    ..lineTo(22,18)
    ..lineTo(22,3)
    ..lineTo(17,3)
    ..quadraticBezierTo(12.8,3,12.8,7)
    ..close(),
  ShIconName.messagesSquare => Path()
    ..moveTo(16,10)
    ..arcToPoint(const Offset(14,12), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(6.828,12)
    ..arcToPoint(const Offset(5.414,12.586), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(3.212,14.788)
    ..arcToPoint(const Offset(2,14.286), radius: const Radius.elliptical(0.71,0.71), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2,4)
    ..arcToPoint(const Offset(4,2), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14,2)
    ..arcToPoint(const Offset(16,4), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(20,9)
    ..arcToPoint(const Offset(22,11), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(22,21.286)
    ..arcToPoint(const Offset(20.788,21.788), radius: const Radius.elliptical(0.71,0.71), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(18.586,19.586)
    ..arcToPoint(const Offset(17.172,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(10,19)
    ..arcToPoint(const Offset(8,17), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8,16)
    ..lineTo(8,14)
    ..lineTo(14,14)
    ..arcToPoint(const Offset(18,10), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(18,9)
    ..close(),
      _ => null,
    };
    if (solid != null) return solid..fillType = PathFillType.evenOdd;
  }
  return switch (name) {
  ShIconName.house => Path()
    ..moveTo(15,21)
    ..lineTo(15,13)
    ..arcToPoint(const Offset(14,12), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(10,12)
    ..arcToPoint(const Offset(9,13), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(9,21)
    ..moveTo(3,10)
    ..arcToPoint(const Offset(3.709,8.472), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(10.709,2.472)
    ..arcToPoint(const Offset(13.291,2.472), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20.291,8.472)
    ..arcToPoint(const Offset(21,10), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(21,19)
    ..arcToPoint(const Offset(19,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(5,21)
    ..arcToPoint(const Offset(3,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close(),
  ShIconName.bookOpen => Path()
    ..moveTo(12,7)
    ..lineTo(12,21)
    ..moveTo(3,18)
    ..arcToPoint(const Offset(2,17), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2,4)
    ..arcToPoint(const Offset(3,3), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8,3)
    ..arcToPoint(const Offset(12,7), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(16,3), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(21,3)
    ..arcToPoint(const Offset(22,4), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(22,17)
    ..arcToPoint(const Offset(21,18), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(15,18)
    ..arcToPoint(const Offset(12,21), radius: const Radius.elliptical(3,3), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(9,18), radius: const Radius.elliptical(3,3), rotation: 0, largeArc: false, clockwise: false)
    ..close(),
  ShIconName.messagesSquare => Path()
    ..moveTo(16,10)
    ..arcToPoint(const Offset(14,12), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(6.828,12)
    ..arcToPoint(const Offset(5.414,12.586), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(3.212,14.788)
    ..arcToPoint(const Offset(2,14.286), radius: const Radius.elliptical(0.71,0.71), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2,4)
    ..arcToPoint(const Offset(4,2), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14,2)
    ..arcToPoint(const Offset(16,4), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(20,9)
    ..arcToPoint(const Offset(22,11), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(22,21.286)
    ..arcToPoint(const Offset(20.788,21.788), radius: const Radius.elliptical(0.71,0.71), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(18.586,19.586)
    ..arcToPoint(const Offset(17.172,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(10,19)
    ..arcToPoint(const Offset(8,17), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8,16),
  ShIconName.userRound => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,8), width: 10, height: 10))
    ..moveTo(20,21)
    ..arcToPoint(const Offset(4,21), radius: const Radius.elliptical(8,8), rotation: 0, largeArc: false, clockwise: false),
  ShIconName.plus => Path()
    ..moveTo(5,12)
    ..lineTo(19,12)
    ..moveTo(12,5)
    ..lineTo(12,19),
  ShIconName.search => Path()
    ..moveTo(21,21)
    ..lineTo(16.66,16.66)
    ..addOval(Rect.fromCenter(center: const Offset(11,11), width: 16, height: 16)),
  ShIconName.bell => Path()
    ..moveTo(10.268,21)
    ..arcToPoint(const Offset(13.732,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..moveTo(3.262,15.326)
    ..arcToPoint(const Offset(4,17), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,17)
    ..arcToPoint(const Offset(20.74,15.327), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..cubicTo(19.41,13.956,18,12.499,18,8)
    ..arcToPoint(const Offset(6,8), radius: const Radius.elliptical(6,6), rotation: 0, largeArc: false, clockwise: false)
    ..cubicTo(6,12.499,4.589,13.956,3.262,15.326),
  ShIconName.chevronDown => Path()
    ..moveTo(6,9)
    ..lineTo(12,15)
    ..lineTo(18,9),
  ShIconName.chevronRight => Path()
    ..moveTo(9,18)
    ..lineTo(15,12)
    ..lineTo(9,6),
  ShIconName.chevronLeft => Path()
    ..moveTo(15,18)
    ..lineTo(9,12)
    ..lineTo(15,6),
  ShIconName.slidersHorizontal => Path()
    ..moveTo(10,5)
    ..lineTo(3,5)
    ..moveTo(12,19)
    ..lineTo(3,19)
    ..moveTo(14,3)
    ..lineTo(14,7)
    ..moveTo(16,17)
    ..lineTo(16,21)
    ..moveTo(21,12)
    ..lineTo(12,12)
    ..moveTo(21,19)
    ..lineTo(16,19)
    ..moveTo(21,5)
    ..lineTo(14,5)
    ..moveTo(8,10)
    ..lineTo(8,14)
    ..moveTo(8,12)
    ..lineTo(3,12),
  ShIconName.graduationCap => Path()
    ..moveTo(21.42,10.922)
    ..arcToPoint(const Offset(21.401,9.084), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(12.83,5.18)
    ..arcToPoint(const Offset(11.17,5.18), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2.6,9.08)
    ..arcToPoint(const Offset(2.6,10.912), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(11.17,14.82)
    ..arcToPoint(const Offset(12.83,14.82), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..close()
    ..moveTo(22,10)
    ..lineTo(22,16)
    ..moveTo(6,12.5)
    ..lineTo(6,16)
    ..arcToPoint(const Offset(18,16), radius: const Radius.elliptical(6,3), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(18,12.5),
  ShIconName.sparkles => Path()
    ..moveTo(11.017,2.814)
    ..arcToPoint(const Offset(12.983,2.814), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14.034,8.372)
    ..arcToPoint(const Offset(15.628,9.966), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(21.186,11.017)
    ..arcToPoint(const Offset(21.186,12.983), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(15.628,14.034)
    ..arcToPoint(const Offset(14.034,15.628), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(12.983,21.186)
    ..arcToPoint(const Offset(11.017,21.186), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(9.966,15.628)
    ..arcToPoint(const Offset(8.372,14.034), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2.814,12.983)
    ..arcToPoint(const Offset(2.814,11.017), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8.372,9.966)
    ..arcToPoint(const Offset(9.966,8.372), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..close()
    ..moveTo(20,2)
    ..lineTo(20,6)
    ..moveTo(22,4)
    ..lineTo(18,4)
    ..addOval(Rect.fromCenter(center: const Offset(4,20), width: 4, height: 4)),
  ShIconName.arrowLeftRight => Path()
    ..moveTo(8,3)
    ..lineTo(4,7)
    ..lineTo(8,11)
    ..moveTo(4,7)
    ..lineTo(20,7)
    ..moveTo(16,21)
    ..lineTo(20,17)
    ..lineTo(16,13)
    ..moveTo(20,17)
    ..lineTo(4,17),
  ShIconName.layoutGrid => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,3,7,7), const Radius.elliptical(1,1)))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(14,3,7,7), const Radius.elliptical(1,1)))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(14,14,7,7), const Radius.elliptical(1,1)))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,14,7,7), const Radius.elliptical(1,1))),
  ShIconName.usersRound => Path()
    ..moveTo(18,21)
    ..arcToPoint(const Offset(2,21), radius: const Radius.elliptical(8,8), rotation: 0, largeArc: false, clockwise: false)
    ..addOval(Rect.fromCenter(center: const Offset(10,8), width: 10, height: 10))
    ..moveTo(22,20)
    ..cubicTo(22,16.63,20,13.5,18,12)
    ..arcToPoint(const Offset(17.55,3.7), radius: const Radius.elliptical(5,5), rotation: 0, largeArc: false, clockwise: false),
  ShIconName.mapPin => Path()
    ..moveTo(20,10)
    ..cubicTo(20,14.993,14.461,20.193,12.601,21.799)
    ..arcToPoint(const Offset(11.399,21.799), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(9.539,20.193,4,14.993,4,10)
    ..arcToPoint(const Offset(20,10), radius: const Radius.elliptical(8,8), rotation: 0, largeArc: false, clockwise: true)
    ..addOval(Rect.fromCenter(center: const Offset(12,10), width: 6, height: 6)),
  ShIconName.calendarDays => Path()
    ..moveTo(8,2)
    ..lineTo(8,6)
    ..moveTo(16,2)
    ..lineTo(16,6)
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,4,18,18), const Radius.elliptical(2,2)))
    ..moveTo(3,10)
    ..lineTo(21,10)
    ..moveTo(8,14)
    ..lineTo(8.01,14)
    ..moveTo(12,14)
    ..lineTo(12.01,14)
    ..moveTo(16,14)
    ..lineTo(16.01,14)
    ..moveTo(8,18)
    ..lineTo(8.01,18)
    ..moveTo(12,18)
    ..lineTo(12.01,18)
    ..moveTo(16,18)
    ..lineTo(16.01,18),
  ShIconName.history => Path()
    ..moveTo(3,12)
    ..arcToPoint(const Offset(12,3), radius: const Radius.elliptical(9,9), rotation: 0, largeArc: true, clockwise: false)
    ..arcToPoint(const Offset(5.26,5.74), radius: const Radius.elliptical(9.75,9.75), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(3,8)
    ..moveTo(3,3)
    ..lineTo(3,8)
    ..lineTo(8,8)
    ..moveTo(12,7)
    ..lineTo(12,12)
    ..lineTo(16,14),
  ShIconName.clock => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 20, height: 20))
    ..moveTo(12,6)
    ..lineTo(12,12)
    ..lineTo(16,14),
  ShIconName.shieldCheck => Path()
    ..moveTo(20,13)
    ..cubicTo(20,18,16.5,20.5,12.34,21.95)
    ..arcToPoint(const Offset(11.67,21.94), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(7.5,20.5,4,18,4,13)
    ..lineTo(4,6)
    ..arcToPoint(const Offset(5,5), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(7,5,9.5,3.8,11.24,2.28)
    ..arcToPoint(const Offset(12.76,2.28), radius: const Radius.elliptical(1.17,1.17), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(14.51,3.81,17,5,19,5)
    ..arcToPoint(const Offset(20,6), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(9,12)
    ..lineTo(11,14)
    ..lineTo(15,10),
  ShIconName.shield => Path()
    ..moveTo(20,13)
    ..cubicTo(20,18,16.5,20.5,12.34,21.95)
    ..arcToPoint(const Offset(11.67,21.94), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(7.5,20.5,4,18,4,13)
    ..lineTo(4,6)
    ..arcToPoint(const Offset(5,5), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(7,5,9.5,3.8,11.24,2.28)
    ..arcToPoint(const Offset(12.76,2.28), radius: const Radius.elliptical(1.17,1.17), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(14.51,3.81,17,5,19,5)
    ..arcToPoint(const Offset(20,6), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..close(),
  ShIconName.wallet => Path()
    ..moveTo(19,7)
    ..lineTo(19,4)
    ..arcToPoint(const Offset(18,3), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(5,3)
    ..arcToPoint(const Offset(5,7), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,7)
    ..arcToPoint(const Offset(21,8), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(21,12)
    ..lineTo(18,12)
    ..arcToPoint(const Offset(18,16), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(21,16)
    ..arcToPoint(const Offset(22,15), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(22,13)
    ..arcToPoint(const Offset(21,12), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..moveTo(3,5)
    ..lineTo(3,19)
    ..arcToPoint(const Offset(5,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,21)
    ..arcToPoint(const Offset(21,20), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(21,16),
  ShIconName.idCard => Path()
    ..moveTo(16,10)
    ..lineTo(18,10)
    ..moveTo(16,14)
    ..lineTo(18,14)
    ..moveTo(6.17,15)
    ..arcToPoint(const Offset(11.83,15), radius: const Radius.elliptical(3,3), rotation: 0, largeArc: false, clockwise: true)
    ..addOval(Rect.fromCenter(center: const Offset(9,11), width: 4, height: 4))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(2,5,20,14), const Radius.elliptical(2,2))),
  ShIconName.badgeCheck => Path()
    ..moveTo(3.85,8.62)
    ..arcToPoint(const Offset(8.63,3.85), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(15.37,3.85), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(20.15,8.63), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(20.15,15.37), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(15.38,20.15), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(8.63,20.15), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(3.85,15.38), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(3.85,8.62), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(9,12)
    ..lineTo(11,14)
    ..lineTo(15,10),
  ShIconName.heart => Path()
    ..moveTo(2,9.5)
    ..arcToPoint(const Offset(11.591,5.824), radius: const Radius.elliptical(5.5,5.5), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(12.409,5.824), radius: const Radius.elliptical(0.56,0.56), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(22,9.5), radius: const Radius.elliptical(5.49,5.49), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(22,11.79,20.5,13.5,19,15)
    ..lineTo(13.508,20.313)
    ..arcToPoint(const Offset(10.508,20.332), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(5,15)
    ..cubicTo(3.5,13.5,2,11.8,2,9.5),
  ShIconName.messageCircle => Path()
    ..moveTo(2.992,16.342)
    ..arcToPoint(const Offset(3.086,17.509), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2.021,20.799)
    ..arcToPoint(const Offset(3.257,21.967), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6.67,20.969)
    ..arcToPoint(const Offset(7.769,21.061), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(2.992,16.342), radius: const Radius.elliptical(10,10), rotation: 0, largeArc: true, clockwise: false),
  ShIconName.bookmark => Path()
    ..moveTo(17,3)
    ..arcToPoint(const Offset(19,5), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(19,20)
    ..arcToPoint(const Offset(17.504,20.868), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(12.992,18.29)
    ..arcToPoint(const Offset(11.008,18.29), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6.496,20.868)
    ..arcToPoint(const Offset(5,20), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(5,5)
    ..arcToPoint(const Offset(7,3), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close(),
  ShIconName.thumbsUp => Path()
    ..moveTo(15,5.88)
    ..lineTo(14,10)
    ..lineTo(19.83,10)
    ..arcToPoint(const Offset(21.75,12.56), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(19.42,20.56)
    ..arcToPoint(const Offset(17.5,22), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4,22)
    ..arcToPoint(const Offset(2,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2,12)
    ..arcToPoint(const Offset(4,10), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(6.76,10)
    ..arcToPoint(const Offset(8.55,8.89), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(12,2)
    ..arcToPoint(const Offset(15,5.88), radius: const Radius.elliptical(3.13,3.13), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(7,10)
    ..lineTo(7,22),
  ShIconName.thumbsDown => Path()
    ..moveTo(9,18.12)
    ..lineTo(10,14)
    ..lineTo(4.17,14)
    ..arcToPoint(const Offset(2.25,11.44), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4.58,3.44)
    ..arcToPoint(const Offset(6.5,2), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,2)
    ..arcToPoint(const Offset(22,4), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(22,12)
    ..arcToPoint(const Offset(20,14), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(17.24,14)
    ..arcToPoint(const Offset(15.45,15.11), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(12,22)
    ..arcToPoint(const Offset(9,18.12), radius: const Radius.elliptical(3.13,3.13), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(17,14)
    ..lineTo(17,2),
  ShIconName.star => Path()
    ..moveTo(11.525,2.295)
    ..arcToPoint(const Offset(12.475,2.295), radius: const Radius.elliptical(0.53,0.53), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14.785,6.974)
    ..arcToPoint(const Offset(16.38,8.134), radius: const Radius.elliptical(2.123,2.123), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(21.546,8.89)
    ..arcToPoint(const Offset(21.84,9.794), radius: const Radius.elliptical(0.53,0.53), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(18.104,13.432)
    ..arcToPoint(const Offset(17.493,15.31), radius: const Radius.elliptical(2.123,2.123), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(18.375,20.45)
    ..arcToPoint(const Offset(17.604,21.01), radius: const Radius.elliptical(0.53,0.53), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(12.986,18.582)
    ..arcToPoint(const Offset(11.013,18.582), radius: const Radius.elliptical(2.122,2.122), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6.396,21.01)
    ..arcToPoint(const Offset(5.626,20.45), radius: const Radius.elliptical(0.53,0.53), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(6.507,15.311)
    ..arcToPoint(const Offset(5.896,13.432), radius: const Radius.elliptical(2.122,2.122), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2.16,9.795)
    ..arcToPoint(const Offset(2.454,8.889), radius: const Radius.elliptical(0.53,0.53), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(7.619,8.134)
    ..arcToPoint(const Offset(9.216,6.974), radius: const Radius.elliptical(2.122,2.122), rotation: 0, largeArc: false, clockwise: false)
    ..close(),
  ShIconName.flame => Path()
    ..moveTo(12,3)
    ..quadraticBezierTo(13,7,16,9.5)
    ..quadraticBezierTo(19,12,19,15)
    ..arcToPoint(const Offset(5,15), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(6,12), radius: const Radius.elliptical(5,5), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(11,12), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..cubicTo(11,10,9.5,9,9.5,7)
    ..quadraticBezierTo(9.5,5,12,3),
  ShIconName.feather => Path()
    ..moveTo(12.67,19)
    ..arcToPoint(const Offset(14.086,18.412), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20.24,12.24)
    ..arcToPoint(const Offset(11.75,3.75), radius: const Radius.elliptical(6,6), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(5.586,9.914)
    ..arcToPoint(const Offset(5,11.328), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(5,18)
    ..arcToPoint(const Offset(6,19), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..close()
    ..moveTo(16,8)
    ..lineTo(2,22)
    ..moveTo(17.5,15)
    ..lineTo(9,15),
  ShIconName.penLine => Path()
    ..moveTo(13,21)
    ..lineTo(21,21)
    ..moveTo(21.174,6.812)
    ..arcToPoint(const Offset(17.188,2.825), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(3.842,16.174)
    ..arcToPoint(const Offset(3.342,17.004), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2.021,21.356)
    ..arcToPoint(const Offset(2.644,21.978), radius: const Radius.elliptical(0.5,0.5), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6.997,20.658)
    ..arcToPoint(const Offset(7.827,20.161), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..close(),
  ShIconName.squarePen => Path()
    ..moveTo(12,3)
    ..lineTo(5,3)
    ..arcToPoint(const Offset(3,5), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(3,19)
    ..arcToPoint(const Offset(5,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(19,21)
    ..arcToPoint(const Offset(21,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(21,12)
    ..moveTo(18.375,2.625)
    ..arcToPoint(const Offset(21.375,5.625), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(12.362,14.639)
    ..arcToPoint(const Offset(11.509,15.144), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8.636,15.984)
    ..arcToPoint(const Offset(8.016,15.364), radius: const Radius.elliptical(0.5,0.5), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8.856,12.491)
    ..arcToPoint(const Offset(9.362,11.639), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close(),
  ShIconName.cloudUpload => Path()
    ..moveTo(12,13)
    ..lineTo(12,21)
    ..moveTo(4,14.899)
    ..arcToPoint(const Offset(15.71,8), radius: const Radius.elliptical(7,7), rotation: 0, largeArc: true, clockwise: true)
    ..lineTo(17.5,8)
    ..arcToPoint(const Offset(20,16.242), radius: const Radius.elliptical(4.5,4.5), rotation: 0, largeArc: false, clockwise: true)
    ..moveTo(8,17)
    ..lineTo(12,13)
    ..lineTo(16,17),
  ShIconName.download => Path()
    ..moveTo(12,15)
    ..lineTo(12,3)
    ..moveTo(21,15)
    ..lineTo(21,19)
    ..arcToPoint(const Offset(19,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(5,21)
    ..arcToPoint(const Offset(3,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(3,15)
    ..moveTo(7,10)
    ..lineTo(12,15)
    ..lineTo(17,10),
  ShIconName.fileText => Path()
    ..moveTo(6,22)
    ..arcToPoint(const Offset(4,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4,4)
    ..arcToPoint(const Offset(6,2), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14,2)
    ..arcToPoint(const Offset(15.704,2.706), radius: const Radius.elliptical(2.4,2.4), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(19.292,6.294)
    ..arcToPoint(const Offset(20,8), radius: const Radius.elliptical(2.4,2.4), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,20)
    ..arcToPoint(const Offset(18,22), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(14,2)
    ..lineTo(14,7)
    ..arcToPoint(const Offset(15,8), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,8)
    ..moveTo(10,9)
    ..lineTo(8,9)
    ..moveTo(16,13)
    ..lineTo(8,13)
    ..moveTo(16,17)
    ..lineTo(8,17),
  ShIconName.fileSpreadsheet => Path()
    ..moveTo(6,22)
    ..arcToPoint(const Offset(4,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4,4)
    ..arcToPoint(const Offset(6,2), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(14,2)
    ..arcToPoint(const Offset(15.704,2.706), radius: const Radius.elliptical(2.4,2.4), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(19.292,6.294)
    ..arcToPoint(const Offset(20,8), radius: const Radius.elliptical(2.4,2.4), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,20)
    ..arcToPoint(const Offset(18,22), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..close()
    ..moveTo(14,2)
    ..lineTo(14,7)
    ..arcToPoint(const Offset(15,8), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,8)
    ..moveTo(8,13)
    ..lineTo(10,13)
    ..moveTo(14,13)
    ..lineTo(16,13)
    ..moveTo(8,17)
    ..lineTo(10,17)
    ..moveTo(14,17)
    ..lineTo(16,17),
  ShIconName.archive => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(2,3,20,5), const Radius.elliptical(1,1)))
    ..moveTo(4,8)
    ..lineTo(4,19)
    ..arcToPoint(const Offset(6,21), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(18,21)
    ..arcToPoint(const Offset(20,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,8)
    ..moveTo(10,12)
    ..lineTo(14,12),
  ShIconName.folderOpen => Path()
    ..moveTo(6,14)
    ..lineTo(7.5,11.1)
    ..arcToPoint(const Offset(9.24,10), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,10)
    ..arcToPoint(const Offset(21.94,12.5), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20.4,18.5)
    ..arcToPoint(const Offset(18.45,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4,20)
    ..arcToPoint(const Offset(2,18), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(2,5)
    ..arcToPoint(const Offset(4,3), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(7.9,3)
    ..arcToPoint(const Offset(9.59,3.9), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(10.4,5.1)
    ..arcToPoint(const Offset(12.07,6), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(18,6)
    ..arcToPoint(const Offset(20,8), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,10),
  ShIconName.settings => Path()
    ..moveTo(9.671,4.136)
    ..arcToPoint(const Offset(14.33,4.136), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(17.649,6.051), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(19.979,10.084), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(19.979,13.915), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(17.649,17.948), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(14.33,19.863), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(9.671,19.863), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(6.351,17.948), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(4.021,13.915), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(4.021,10.084), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(6.35,6.051), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(9.669,4.136), radius: const Radius.elliptical(2.34,2.34), rotation: 0, largeArc: false, clockwise: false)
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 6, height: 6)),
  ShIconName.user => Path()
    ..moveTo(19,21)
    ..lineTo(19,19)
    ..arcToPoint(const Offset(15,15), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(9,15)
    ..arcToPoint(const Offset(5,19), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(5,21)
    ..addOval(Rect.fromCenter(center: const Offset(12,7), width: 8, height: 8)),
  ShIconName.lock => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,11,18,11), const Radius.elliptical(2,2)))
    ..moveTo(7,11)
    ..lineTo(7,7)
    ..arcToPoint(const Offset(17,7), radius: const Radius.elliptical(5,5), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(17,11),
  ShIconName.eye => Path()
    ..moveTo(2.062,12.348)
    ..arcToPoint(const Offset(2.062,11.652), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(21.938,11.652), radius: const Radius.elliptical(10.75,10.75), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(21.938,12.348), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(2.062,12.348), radius: const Radius.elliptical(10.75,10.75), rotation: 0, largeArc: false, clockwise: true)
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 6, height: 6)),
  ShIconName.eyeOff => Path()
    ..moveTo(10.733,5.076)
    ..arcToPoint(const Offset(21.938,11.651), radius: const Radius.elliptical(10.744,10.744), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(21.938,12.347), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(20.494,14.837), radius: const Radius.elliptical(10.747,10.747), rotation: 0, largeArc: false, clockwise: true)
    ..moveTo(14.084,14.158)
    ..arcToPoint(const Offset(9.842,9.916), radius: const Radius.elliptical(3,3), rotation: 0, largeArc: false, clockwise: true)
    ..moveTo(17.479,17.499)
    ..arcToPoint(const Offset(2.062,12.348), radius: const Radius.elliptical(10.75,10.75), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(2.062,11.652), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(6.508,6.509), radius: const Radius.elliptical(10.75,10.75), rotation: 0, largeArc: false, clockwise: true)
    ..moveTo(2,2)
    ..lineTo(22,22),
  ShIconName.globe => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 20, height: 20))
    ..moveTo(12,2)
    ..arcToPoint(const Offset(12,22), radius: const Radius.elliptical(14.5,14.5), rotation: 0, largeArc: false, clockwise: false)
    ..arcToPoint(const Offset(12,2), radius: const Radius.elliptical(14.5,14.5), rotation: 0, largeArc: false, clockwise: false)
    ..moveTo(2,12)
    ..lineTo(22,12),
  ShIconName.languages => Path()
    ..moveTo(5,8)
    ..lineTo(11,14)
    ..moveTo(4,14)
    ..lineTo(10,8)
    ..lineTo(12,5)
    ..moveTo(2,5)
    ..lineTo(14,5)
    ..moveTo(7,2)
    ..lineTo(8,2)
    ..moveTo(22,22)
    ..lineTo(17,12)
    ..lineTo(12,22)
    ..moveTo(14,18)
    ..lineTo(20,18),
  ShIconName.moon => Path()
    ..moveTo(20.985,12.486)
    ..arcToPoint(const Offset(11.512,3.014), radius: const Radius.elliptical(9,9), rotation: 0, largeArc: true, clockwise: true)
    ..cubicTo(11.917,2.992,12.129,3.474,11.914,3.817)
    ..arcToPoint(const Offset(20.182,12.085), radius: const Radius.elliptical(6,6), rotation: 0, largeArc: false, clockwise: false)
    ..cubicTo(20.526,11.87,21.007,12.081,20.985,12.486),
  ShIconName.sun => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 8, height: 8))
    ..moveTo(12,2)
    ..lineTo(12,4)
    ..moveTo(12,20)
    ..lineTo(12,22)
    ..moveTo(4.93,4.93)
    ..lineTo(6.34,6.34)
    ..moveTo(17.66,17.66)
    ..lineTo(19.07,19.07)
    ..moveTo(2,12)
    ..lineTo(4,12)
    ..moveTo(20,12)
    ..lineTo(22,12)
    ..moveTo(6.34,17.66)
    ..lineTo(4.93,19.07)
    ..moveTo(19.07,4.93)
    ..lineTo(17.66,6.34),
  ShIconName.smartphone => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(5,2,14,20), const Radius.elliptical(2,2)))
    ..moveTo(12,18)
    ..lineTo(12.01,18),
  ShIconName.link2 => Path()
    ..moveTo(9,17)
    ..lineTo(7,17)
    ..arcToPoint(const Offset(7,7), radius: const Radius.elliptical(5,5), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(9,7)
    ..moveTo(15,7)
    ..lineTo(17,7)
    ..arcToPoint(const Offset(17,17), radius: const Radius.elliptical(5,5), rotation: 0, largeArc: true, clockwise: true)
    ..lineTo(15,17)
    ..moveTo(8,12)
    ..lineTo(16,12),
  ShIconName.refreshCw => Path()
    ..moveTo(3,12)
    ..arcToPoint(const Offset(12,3), radius: const Radius.elliptical(9,9), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(18.74,5.74), radius: const Radius.elliptical(9.75,9.75), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(21,8)
    ..moveTo(21,3)
    ..lineTo(21,8)
    ..lineTo(16,8)
    ..moveTo(21,12)
    ..arcToPoint(const Offset(12,21), radius: const Radius.elliptical(9,9), rotation: 0, largeArc: false, clockwise: true)
    ..arcToPoint(const Offset(5.26,18.26), radius: const Radius.elliptical(9.75,9.75), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(3,16)
    ..moveTo(8,16)
    ..lineTo(3,16)
    ..lineTo(3,21),
  ShIconName.qrCode => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,3,5,5), const Radius.elliptical(1,1)))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(16,3,5,5), const Radius.elliptical(1,1)))
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,16,5,5), const Radius.elliptical(1,1)))
    ..moveTo(21,16)
    ..lineTo(18,16)
    ..arcToPoint(const Offset(16,18), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(16,21)
    ..moveTo(21,21)
    ..lineTo(21,21.01)
    ..moveTo(12,7)
    ..lineTo(12,10)
    ..arcToPoint(const Offset(10,12), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(7,12)
    ..moveTo(3,12)
    ..lineTo(3.01,12)
    ..moveTo(12,3)
    ..lineTo(12.01,3)
    ..moveTo(12,16)
    ..lineTo(12,16.01)
    ..moveTo(16,12)
    ..lineTo(17,12)
    ..moveTo(21,12)
    ..lineTo(21,12.01)
    ..moveTo(12,21)
    ..lineTo(12,20),
  ShIconName.image => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(3,3,18,18), const Radius.elliptical(2,2)))
    ..addOval(Rect.fromCenter(center: const Offset(9,9), width: 4, height: 4))
    ..moveTo(21,15)
    ..lineTo(17.914,11.914)
    ..arcToPoint(const Offset(15.086,11.914), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6,21),
  ShIconName.circleQuestionMark => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 20, height: 20))
    ..moveTo(9.09,9)
    ..arcToPoint(const Offset(14.92,10), radius: const Radius.elliptical(3,3), rotation: 0, largeArc: false, clockwise: true)
    ..cubicTo(14.92,12,11.92,13,11.92,13)
    ..moveTo(12,17)
    ..lineTo(12.01,17),
  ShIconName.codeXml => Path()
    ..moveTo(18,16)
    ..lineTo(22,12)
    ..lineTo(18,8)
    ..moveTo(6,8)
    ..lineTo(2,12)
    ..lineTo(6,16)
    ..moveTo(14.5,4)
    ..lineTo(9.5,20),
  ShIconName.keyRound => Path()
    ..moveTo(2.586,17.414)
    ..arcToPoint(const Offset(2,18.828), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2,21)
    ..arcToPoint(const Offset(3,22), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6,22)
    ..arcToPoint(const Offset(7,21), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(7,20)
    ..arcToPoint(const Offset(8,19), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(9,19)
    ..arcToPoint(const Offset(10,18), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(10,17)
    ..arcToPoint(const Offset(11,16), radius: const Radius.elliptical(1,1), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(11.172,16)
    ..arcToPoint(const Offset(12.586,15.414), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(13.4,14.6)
    ..arcToPoint(const Offset(9.4,10.6), radius: const Radius.elliptical(6.5,6.5), rotation: 0, largeArc: true, clockwise: false)
    ..close()
    ..addOval(Rect.fromCenter(center: const Offset(16.5,7.5), width: 1, height: 1)),
  ShIconName.userX => Path()
    ..moveTo(16,21)
    ..lineTo(16,19)
    ..arcToPoint(const Offset(12,15), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(6,15)
    ..arcToPoint(const Offset(2,19), radius: const Radius.elliptical(4,4), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(2,21)
    ..addOval(Rect.fromCenter(center: const Offset(9,7), width: 8, height: 8))
    ..moveTo(17,8)
    ..lineTo(22,13)
    ..moveTo(22,8)
    ..lineTo(17,13),
  ShIconName.logOut => Path()
    ..moveTo(16,17)
    ..lineTo(21,12)
    ..lineTo(16,7)
    ..moveTo(21,12)
    ..lineTo(9,12)
    ..moveTo(9,21)
    ..lineTo(5,21)
    ..arcToPoint(const Offset(3,19), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(3,5)
    ..arcToPoint(const Offset(5,3), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(9,3),
  ShIconName.x => Path()
    ..moveTo(18,6)
    ..lineTo(6,18)
    ..moveTo(6,6)
    ..lineTo(18,18),
  ShIconName.check => Path()
    ..moveTo(20,6)
    ..lineTo(9,17)
    ..lineTo(4,12),
  ShIconName.ellipsis => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 2, height: 2))
    ..addOval(Rect.fromCenter(center: const Offset(19,12), width: 2, height: 2))
    ..addOval(Rect.fromCenter(center: const Offset(5,12), width: 2, height: 2)),
  ShIconName.inbox => Path()
    ..moveTo(22,12)
    ..lineTo(16,12)
    ..lineTo(14,15)
    ..lineTo(10,15)
    ..lineTo(8,12)
    ..lineTo(2,12)
    ..moveTo(5.45,5.11)
    ..lineTo(2,12)
    ..lineTo(2,18)
    ..arcToPoint(const Offset(4,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(20,20)
    ..arcToPoint(const Offset(22,18), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(22,12)
    ..lineTo(18.55,5.11)
    ..arcToPoint(const Offset(16.76,4), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..lineTo(7.24,4)
    ..arcToPoint(const Offset(5.45,5.11), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: false)
    ..close(),
  ShIconName.circleAlert => Path()
    ..addOval(Rect.fromCenter(center: const Offset(12,12), width: 20, height: 20))
    ..moveTo(12,8)
    ..lineTo(12,12)
    ..moveTo(12,16)
    ..lineTo(12.01,16),
  ShIconName.clipboardCheck => Path()
    ..addRRect(RRect.fromRectAndRadius(const Rect.fromLTWH(8,2,8,4), const Radius.elliptical(1,1)))
    ..moveTo(16,4)
    ..lineTo(18,4)
    ..arcToPoint(const Offset(20,6), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(20,20)
    ..arcToPoint(const Offset(18,22), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(6,22)
    ..arcToPoint(const Offset(4,20), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(4,6)
    ..arcToPoint(const Offset(6,4), radius: const Radius.elliptical(2,2), rotation: 0, largeArc: false, clockwise: true)
    ..lineTo(8,4)
    ..moveTo(9,14)
    ..lineTo(11,16)
    ..lineTo(15,12),
  ShIconName.menu => Path()
    ..moveTo(4,5)
    ..lineTo(20,5)
    ..moveTo(4,12)
    ..lineTo(20,12)
    ..moveTo(4,19)
    ..lineTo(20,19),
  };
}
