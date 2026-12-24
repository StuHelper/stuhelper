// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_school_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateSchoolInputBody _$CreateSchoolInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'code',
      'description',
      'english_name',
      'name',
      'reason',
      'short_name',
      'slug',
      'status',
    ],
    requiredKeys: const ['name', 'slug'],
    disallowNullValues: const [
      'code',
      'description',
      'english_name',
      'name',
      'reason',
      'short_name',
      'slug',
      'status',
    ],
  );
  return CreateSchoolInputBody(
    code: json['code'] as String?,
    description: json['description'] as String?,
    englishName: json['english_name'] as String?,
    name: json['name'] as String,
    reason: json['reason'] as String?,
    shortName: json['short_name'] as String?,
    slug: json['slug'] as String,
    status: CreateSchoolInputBody._presentValue(json, 'status') == null
        ? CreateSchoolInputBodyStatus.active
        : CreateSchoolInputBody._read_status(
            CreateSchoolInputBody._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateSchoolInputBodyToJson(
  CreateSchoolInputBody instance,
) => <String, dynamic>{
  'code': ?instance.code,
  'description': ?instance.description,
  'english_name': ?instance.englishName,
  'name': instance.name,
  'reason': ?instance.reason,
  'short_name': ?instance.shortName,
  'slug': instance.slug,
  'status': ?CreateSchoolInputBody._write_status(instance.status),
};
