// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'popular_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PopularResponse _$PopularResponseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'kind', 'school'],
    requiredKeys: const ['items', 'kind', 'school'],
    disallowNullValues: const ['items', 'kind', 'school'],
  );
  return PopularResponse(
    items: (json['items'] as List<dynamic>)
        .map((e) => PopularItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    kind: PopularResponse._read_kind(json['kind']),
    school: json['school'] as String,
  );
}

Map<String, dynamic> _$PopularResponseToJson(PopularResponse instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'kind': ?PopularResponse._write_kind(instance.kind),
      'school': instance.school,
    };
