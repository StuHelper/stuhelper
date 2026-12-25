import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../main.dart';
import 'router.dart';

class StuHelperNativeMeEntry {
  const StuHelperNativeMeEntry({
    required this.routeName,
    required this.titleKey,
    this.capability,
  });

  final String routeName;
  final String titleKey;
  final String? capability;
}

class StuHelperNativeExtension {
  const StuHelperNativeExtension({
    required this.id,
    this.routes = const {},
    this.meEntries = const [],
    this.i18nBundles = const {},
  });

  final String id;
  final Map<String, AppRouteMeta> routes;
  final List<StuHelperNativeMeEntry> meEntries;
  final Map<String, Map<String, String>> i18nBundles;
}

Widget createStuHelperApp({
  List<StuHelperNativeExtension> extensions = const [],
}) => ProviderScope(child: StuHelperApp(extensions: extensions));
