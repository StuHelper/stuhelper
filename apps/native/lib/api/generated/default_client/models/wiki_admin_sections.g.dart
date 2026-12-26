// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_admin_sections.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiAdminSections _$WikiAdminSectionsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return WikiAdminSections(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiSectionInfo.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiAdminSectionsToJson(WikiAdminSections instance) =>
    <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
