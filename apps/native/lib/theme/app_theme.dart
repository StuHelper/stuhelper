import 'package:material_ui/material_ui.dart';

import 'tokens.gen.dart' show buildTheme;

export 'tokens.gen.dart' show ShSharedTokens, ShLightTokens, ShDarkTokens;

final lightTheme = buildTheme(Brightness.light);
final darkTheme = buildTheme(Brightness.dark);
