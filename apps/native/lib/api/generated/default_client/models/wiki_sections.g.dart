// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_sections.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiSections _$WikiSectionsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return WikiSections(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiSectionCount.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiSectionsToJson(WikiSections instance) =>
    <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
