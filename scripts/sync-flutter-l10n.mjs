import { mkdirSync, readdirSync, writeFileSync } from 'node:fs'
import { read, root, tiers } from './i18n-diff.mjs'

const dir = 'apps/native/lib/l10n'
mkdirSync(dir, { recursive: true })
const header = '// Generated from packages/i18n/locales/user. Do not edit.\n'
const imports = [], locales = []
for (const tag of tiers.user) {
  const folder = root + '/user/' + tag
  const name = 'messages' + tag.replace('-', '')
  const filename = 'messages_' + tag.replace('-', '_') + '.gen.dart'
  const dict = Object.assign({}, ...readdirSync(folder).sort().map(f => read(folder + '/' + f)))
  const values = JSON.stringify(dict, Object.keys(dict).sort(), 2).replaceAll('$', '\\$')
  writeFileSync(dir + '/' + filename, header + 'const ' + name + ' = <String, String>' + values + ';\n')
  imports.push("import '" + filename + "';")
  locales.push("  const Locale('" + tag.replace('-', "', '") + "'): " + name + ',')
}
writeFileSync(dir + '/delegate.gen.dart', header + `import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

${imports.join('\n')}

final dictionaries = <Locale, Map<String, String>>{
${locales.join('\n')}
};

class StuHelperLocalizationsDelegate extends LocalizationsDelegate<Map<String, String>> {
  const StuHelperLocalizationsDelegate();

  @override
  bool isSupported(Locale locale) => dictionaries.containsKey(locale);

  @override
  Future<Map<String, String>> load(Locale locale) => SynchronousFuture(dictionaries[locale]!);

  @override
  bool shouldReload(StuHelperLocalizationsDelegate old) => false;
}
`)
