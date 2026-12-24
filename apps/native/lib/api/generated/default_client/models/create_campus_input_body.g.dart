// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_campus_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateCampusInputBody _$CreateCampusInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['name', 'reason', 'short_name', 'slug', 'status'],
    requiredKeys: const ['name', 'slug'],
    disallowNullValues: const [
      'name',
      'reason',
      'short_name',
      'slug',
      'status',
    ],
  );
  return CreateCampusInputBody(
    name: json['name'] as String,
    reason: json['reason'] as String?,
    shortName: json['short_name'] as String?,
    slug: json['slug'] as String,
    status: CreateCampusInputBody._presentValue(json, 'status') == null
        ? CreateCampusInputBodyStatus.active
        : CreateCampusInputBody._read_status(
            CreateCampusInputBody._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateCampusInputBodyToJson(
  CreateCampusInputBody instance,
) => <String, dynamic>{
  'name': instance.name,
  'reason': ?instance.reason,
  'short_name': ?instance.shortName,
  'slug': instance.slug,
  'status': ?CreateCampusInputBody._write_status(instance.status),
};
