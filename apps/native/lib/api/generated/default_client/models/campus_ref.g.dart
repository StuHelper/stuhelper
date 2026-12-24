// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'campus_ref.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CampusRef _$CampusRefFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id', 'name', 'slug'],
    requiredKeys: const ['id', 'name', 'slug'],
    disallowNullValues: const ['id', 'name', 'slug'],
  );
  return CampusRef(
    id: json['id'] as String,
    name: json['name'] as String,
    slug: json['slug'] as String,
  );
}

Map<String, dynamic> _$CampusRefToJson(CampusRef instance) => <String, dynamic>{
  'id': instance.id,
  'name': instance.name,
  'slug': instance.slug,
};
