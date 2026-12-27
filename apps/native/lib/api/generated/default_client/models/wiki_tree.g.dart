// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_tree.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiTree _$WikiTreeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['pages', 'sections'],
    requiredKeys: const ['pages', 'sections'],
    disallowNullValues: const ['pages', 'sections'],
  );
  return WikiTree(
    pages: (json['pages'] as List<dynamic>)
        .map((e) => WikiEntry.fromJson(e as Map<String, dynamic>))
        .toList(),
    sections: (json['sections'] as List<dynamic>)
        .map((e) => WikiSectionCount.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiTreeToJson(WikiTree instance) => <String, dynamic>{
  'pages': instance.pages.map((e) => e.toJson()).toList(),
  'sections': instance.sections.map((e) => e.toJson()).toList(),
};
