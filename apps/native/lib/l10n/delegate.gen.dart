// Generated from packages/i18n/locales/user. Do not edit.
import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import 'messages_zh_CN.gen.dart';
import 'messages_en_US.gen.dart';
import 'messages_fr_FR.gen.dart';
import 'messages_ru_RU.gen.dart';
import 'messages_ja_JP.gen.dart';
import 'messages_ko_KR.gen.dart';
import 'messages_es_ES.gen.dart';
import 'messages_ar_EG.gen.dart';

final dictionaries = <Locale, Map<String, String>>{
  const Locale('zh', 'CN'): messageszhCN,
  const Locale('en', 'US'): messagesenUS,
  const Locale('fr', 'FR'): messagesfrFR,
  const Locale('ru', 'RU'): messagesruRU,
  const Locale('ja', 'JP'): messagesjaJP,
  const Locale('ko', 'KR'): messageskoKR,
  const Locale('es', 'ES'): messagesesES,
  const Locale('ar', 'EG'): messagesarEG,
};

final nativeLanguageNames = <Locale, String>{
  const Locale('zh', 'CN'): "简体中文",
  const Locale('en', 'US'): "English",
  const Locale('fr', 'FR'): "Français",
  const Locale('ru', 'RU'): "Русский",
  const Locale('ja', 'JP'): "日本語",
  const Locale('ko', 'KR'): "한국어",
  const Locale('es', 'ES'): "Español",
  const Locale('ar', 'EG'): "العربية",
};

class StuHelperLocalizationsDelegate extends LocalizationsDelegate<Map<String, String>> {
  const StuHelperLocalizationsDelegate({this.extraBundles = const []});

  final List<Map<String, Map<String, String>>> extraBundles;

  // Retain at most one immutable locale map per language for the active
  // extension set. Delegates are recreated on shell rebuilds.
  static List<Map<String, Map<String, String>>> _bundles = const [];
  static final _messages = <Locale, Map<String, String>>{};

  @override
  bool isSupported(Locale locale) => dictionaries.containsKey(locale);

  @override
  Future<Map<String, String>> load(Locale locale) {
    final base = dictionaries[locale]!;
    if (extraBundles.isEmpty) return SynchronousFuture(base);
    if (!listEquals(_bundles, extraBundles)) {
      _messages.clear();
      _bundles = List.unmodifiable(extraBundles);
    }
    return SynchronousFuture(_messages.putIfAbsent(locale, () => _merge(locale, base)));
  }

  Map<String, String> _merge(Locale locale, Map<String, String> base) {
    final tag = locale.toLanguageTag();
    final merged = <String, String>{...base};
    for (final bundle in extraBundles) {
      final fallback = bundle['zh-CN'];
      if (fallback != null) {
        for (final entry in fallback.entries) {
          merged.putIfAbsent(entry.key, () => entry.value);
        }
      }
      final localized = bundle[tag];
      if (localized != null) {
        for (final entry in localized.entries) {
          if (!base.containsKey(entry.key)) {
            merged[entry.key] = entry.value;
          }
        }
      }
    }
    return Map.unmodifiable(merged);
  }

  @override
  bool shouldReload(StuHelperLocalizationsDelegate old) =>
      !listEquals(old.extraBundles, extraBundles);
}
