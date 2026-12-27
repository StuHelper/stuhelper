import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { read, root, tiers } from './i18n-diff.mjs'

// Keep directional controls in the rendered text and out of Dart source.
function dartLiteral(value, keys, indent) {
  return JSON.stringify(value, keys, indent)
    .replaceAll('$', '\\$')
    .replace(/\p{Bidi_Control}/gu, (char) => '\\u' + char.charCodeAt(0).toString(16).padStart(4, '0'))
}

function emit(path, source) {
  if (!process.argv.includes('--check')) return writeFileSync(path, source)
  if (readFileSync(path, 'utf8') !== source) throw new Error('Out of date: ' + path)
}

const dir = 'apps/native/lib/l10n'
mkdirSync(dir, { recursive: true })
const header = '// Generated from packages/i18n/locales/user. Do not edit.\n'
const nativeNames = read('packages/i18n/src/native-names.json')
const imports = [], locales = [], labels = []
for (const tag of tiers.user) {
  const folder = root + '/user/' + tag
  const name = 'messages' + tag.replace('-', '')
  const filename = 'messages_' + tag.replace('-', '_') + '.gen.dart'
  const dict = Object.assign({}, ...readdirSync(folder).sort().map(f => read(folder + '/' + f)))
  const values = dartLiteral(dict, Object.keys(dict).sort(), 2)
  emit(dir + '/' + filename, header + 'const ' + name + ' = <String, String>' + values + ';\n')
  imports.push("import '" + filename + "';")
  const locale = "  const Locale('" + tag.replace('-', "', '") + "'): "
  locales.push(locale + name + ',')
  labels.push(locale + dartLiteral(nativeNames[tag]) + ',')
}
emit(dir + '/delegate.gen.dart', header + `import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

${imports.join('\n')}

final dictionaries = <Locale, Map<String, String>>{
${locales.join('\n')}
};

final nativeLanguageNames = <Locale, String>{
${labels.join('\n')}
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
`)
