// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_created.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiCreated _$WikiCreatedFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['draft', 'page'],
    requiredKeys: const ['draft', 'page'],
    disallowNullValues: const ['draft', 'page'],
  );
  return WikiCreated(
    draft: WikiDraft.fromJson(json['draft'] as Map<String, dynamic>),
    page: WikiNewPage.fromJson(json['page'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$WikiCreatedToJson(WikiCreated instance) =>
    <String, dynamic>{
      'draft': instance.draft.toJson(),
      'page': instance.page.toJson(),
    };
